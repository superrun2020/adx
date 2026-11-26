package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestMonthlyBillingUsesDateEffectiveRulesAndSeparatesSiteOwners(t *testing.T) {
	a := testApp(t)
	for _, query := range []string{
		"INSERT INTO channels(id,name,email,internal_only) VALUES(1,'First','first@example.test',0),(2,'Second','second@example.test',0),(3,'Internal','internal@example.test',1)",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent) VALUES(1,'gam','GAM',85)",
		"INSERT INTO upstream_share_versions(upstream_account_id,share_percent,effective_from,created_by) VALUES(1,85,'1900-01-01','test'),(1,80,'2026-10-02','test')",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,70,'1900-01-01','test'),(2,90,'1900-01-01','test')",
		"INSERT INTO gam_domain_channel_assignments(root_domain,channel_id,effective_from,created_by) VALUES('example.test',1,'2026-10-01','test'),('example.test',2,'2026-10-02','test')",
		"INSERT INTO channel_domain_share_rules(upstream_account_id,channel_id,domain,share_percent,effective_from,created_by) VALUES(1,2,'news.example.test',60,'2026-10-02','test')",
	} {
		if _, err := a.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	facts := []monthlyRevenueFact{
		{date: "2026-10-01", domain: "news.example.test", revenue: decimal.NewFromInt(100)},
		{date: "2026-10-02", domain: "news.example.test", revenue: decimal.NewFromInt(100)},
		{date: "2026-10-02", domain: "", revenue: decimal.NewFromInt(5)},
	}
	ctx := context.Background()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	total, lines, err := monthlyBillAllocations(ctx, tx, facts, "123456", "gam", map[string]int64{"2026-10-01": 3, "2026-10-02": 3})
	if err != nil {
		t.Fatal(err)
	}
	bill := monthlyBill{Month: "2026-10", NetworkCode: "123456", GAMAccountID: 1, Currency: "IDR", FXDate: "2026-10-30", FXRate: decimal.NewFromInt(18000)}
	populateMonthlyBill(&bill, total, lines)
	bill.convertTotals()
	if bill.GrossUSD.String() != "205" || bill.UpstreamUSD.String() != "169" || len(bill.Links) != 2 ||
		bill.Links[0].PayoutUSD.String() != "59.5" || bill.Links[1].PayoutUSD.String() != "48" || bill.Links[1].Payout.String() != "864000" {
		t.Fatalf("unexpected bill: %+v", bill)
	}
	id, err := insertMonthlyBill(ctx, tx, bill, "test")
	if err != nil || id == 0 {
		t.Fatalf("insert: %d %v", id, err)
	}
	if err = insertMonthlyBillLinks(ctx, tx, id, bill.Links); err != nil {
		t.Fatal(err)
	}
	if id, err = insertMonthlyBill(ctx, tx, bill, "test"); err != nil || id != 0 {
		t.Fatalf("duplicate: %d %v", id, err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rows, _, err := a.channelBillPayouts(ctx, 2, "2026-10")
	if err != nil || len(rows) != 1 || rows[0].PayoutUSD.String() != "48" || rows[0].FXDate != "2026-10-30" {
		t.Fatalf("publisher bill: %+v %v", rows, err)
	}
}

func TestMonthlyFXSelectsLatestAvailableQuoteAtMonthEnd(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("providers") != "ECB" || r.URL.Query().Get("to") != "2026-10-31" {
			t.Errorf("unexpected exchange-rate query: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`[
			{"date":"2026-10-30","base":"USD","quote":"IDR","rate":18148},
			{"date":"2026-10-29","base":"USD","quote":"IDR","rate":18143},
			{"date":"2026-11-01","base":"USD","quote":"IDR","rate":19000}]`))
	}))
	defer server.Close()
	end, _ := time.Parse(time.DateOnly, "2026-10-31")
	quote, err := fetchMonthlyFX(context.Background(), server.URL, end)
	if err != nil || quote.Date != "2026-10-30" || quote.Rate.String() != "18148" {
		t.Fatalf("got %+v, %v", quote, err)
	}
}

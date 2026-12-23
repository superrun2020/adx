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
		{date: "2026-10-01", domain: "first.example.test", revenue: decimal.NewFromInt(100)},
		{date: "2026-10-02", domain: "news.example.test", revenue: decimal.NewFromInt(100)},
		{date: "2026-10-02", domain: "", revenue: decimal.NewFromInt(5)},
	}
	ctx := context.Background()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	owners := billingOwners{account: 1, locked: true, explicit: map[string]int64{"news.example.test": 2}}
	total, lines, err := monthlyBillAllocations(ctx, tx, facts, "gam", owners)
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
	var payout, fxDate string
	err = a.db.QueryRowContext(ctx, "SELECT l.payout_usd,b.fx_date FROM adx_monthly_bill_links l JOIN adx_monthly_bills b ON b.id=l.bill_id WHERE l.channel_id=2").Scan(&payout, &fxDate)
	if err != nil || payout != "48" || fxDate != "2026-10-30" {
		t.Fatalf("stored payout=%s fx date=%s error=%v", payout, fxDate, err)
	}
}

func TestPendingDomainTransferKeepsIssuedBill(t *testing.T) {
	a := testApp(t)
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := a.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("INSERT INTO channels(id,name,email) VALUES(1,'A','a@test'),(2,'B','b@test')")
	run("INSERT INTO soap_accounts(name,network_code,credential_ciphertext,created_by,status,rest_channel_id,channel_locked_to_account) VALUES('test','123456','fixture','test','active',1,1)")
	run("INSERT INTO adx_monthly_bills(id,bill_month,gam_account_id,network_code,gam_account_name,settlement_account,currency,settlement_date,fx_rate,gross,upstream,upstream_percent,updated_by) VALUES(1,'2026-11',1,'123456','test','test','USD','2026-11-30','1','100','100','100','gam-monthly-billing')")
	facts := []monthlyRevenueFact{{date: "2026-11-01", domain: "news.example.org", revenue: decimal.NewFromInt(100)}}
	raw, err := encodeBillSnapshot(facts)
	if err != nil {
		t.Fatal(err)
	}
	run("INSERT INTO adx_bill_source_snapshots VALUES(1,'test','',?)", raw)
	check := func(want int) {
		t.Helper()
		if err := a.refreshBillMonth(context.Background(), "2026-11"); err != nil {
			t.Fatal(err)
		}
		var id, count int
		var amount string
		if err := a.db.QueryRow("SELECT COUNT(*),MAX(channel_id),MAX(payout_usd) FROM adx_monthly_bill_links").Scan(&count, &id, &amount); err != nil || count != 1 || want != id || amount != "100" {
			t.Fatalf("count=%d owner=%d amount=%s err=%v", count, id, amount, err)
		}
	}
	check(1)
	run("INSERT INTO gam_domain_channel_assignments(root_domain,channel_id,effective_from,created_by) VALUES('example.org',2,'2026-11-01','test')")
	check(2)
	run("INSERT INTO adx_channel_monthly_bills(channel_id,bill_month,status,payout_currency,payout_amount) VALUES(2,'2026-11','paid','USD','100')")
	run("DELETE FROM gam_domain_channel_assignments WHERE root_domain='example.org'")
	check(2)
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

package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJournalRecoveryThresholdDisappearanceAndClose(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	exec := func(q string) {
		t.Helper()
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO channels(id,name,email,share_percent) VALUES(1,'One','one@example.test',80)")
	exec("INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,80,'1900-01-01','test'),(1,50,'2026-12-01','test')")
	exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'GAM','123','test','test','active')")
	exec("INSERT INTO upstream_accounts(id,account_key,name,share_percent,soap_account_id) VALUES(1,'acct','Account',85,1)")
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-24','news.example.test','news.example.test','acct','banner',100,'gam-rest:123:today')")
	pull := func(run int64) {
		t.Helper()
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		date := "2026-12-02"
		if run == 1 {
			date = "2026-11-25"
		}
		if err = recordRevenuePull(ctx, tx, revenuePull{origin: "gam", file: "gam-rest:123:today", account: "acct", run: run, start: "2026-11-24", end: "2026-11-24", date: date}); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	check := func(sql string, want float64) {
		t.Helper()
		var got float64
		if err := a.db.QueryRow(sql).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: %v got %v want %v", sql, err, got, want)
		}
	}
	report := func(current, rollback float64) {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/reports?start=2026-11-24&end=2026-11-24&dimensions=url&summary=1", nil)
		w := httptest.NewRecorder()
		a.reports(w, req.WithContext(context.WithValue(ctx, userKey{}, user{Role: "admin"})))
		var body struct{ Summary map[string]any }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Summary == nil || numberValue(body.Summary["revenue"]) != current || numberValue(body.Summary["rollbackRevenue"]) != rollback {
			t.Fatal(w.Body.String())
		}
	}
	pull(1)
	exec("UPDATE revenue_facts SET revenue=95")
	pull(2)
	check("SELECT COUNT(*) FROM revenue_rollback_alerts", 0)
	exec("UPDATE revenue_facts SET revenue=80")
	pull(3)
	check("SELECT COUNT(*) FROM revenue_rollback_alerts", 1)
	check("SELECT ROUND(channel_settlement,2) FROM revenue_daily_current", 54.4)
	report(80, 20)
	exec("DELETE FROM revenue_facts")
	pull(4)
	report(0, 100)
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-24','news.example.test','news.example.test','acct','banner',90,'gam-rest:123:today')")
	pull(5)
	report(90, 10)
	exec("INSERT INTO revenue_period_locks(original_month,locked_by) VALUES('2026-11','test')")
	exec("UPDATE revenue_facts SET revenue=70")
	pull(6)
	check("SELECT first_raw_revenue FROM revenue_daily_current", 100)
	check("SELECT raw_revenue FROM revenue_daily_current", 90)
	check("SELECT observed_revenue FROM revenue_daily_current", 70)
	check("SELECT COUNT(*) FROM revenue_raw_snapshots", 6)
	report(90, 10)
}

func TestAdjustmentPreservesOriginalCurrencyAndCannotRepeat(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Alpha','alpha@example.test',80)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'GAM','123','test','test','active')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent,soap_account_id) VALUES(1,'acct','Account',85,1)",
		"INSERT INTO revenue_period_locks(original_month,locked_by) VALUES('2026-10','test')",
		"INSERT INTO adx_monthly_bills(id,bill_month,gam_account_id,network_code,gam_account_name,settlement_account,currency,settlement_date,fx_rate,fx_date,gross,upstream,upstream_percent,revision,updated_by) VALUES(1,'2026-10',1,'123','GAM','GAM','IDR','2026-10-31','10000','2026-10-30','1000000','850000','85',1,'test'),(2,'2026-11',1,'123','GAM','GAM','IDR','2026-11-30','11000','2026-11-30','1100000','935000','85',1,'test')",
		"INSERT INTO adx_monthly_bill_links(bill_id,domain,channel_id,channel_name,share_percent,gross,upstream,payout,payout_usd) VALUES(1,'a.test',1,'Alpha','80','1000000','850000','680000','68'),(2,'a.test',1,'Alpha','80','1100000','935000','748000','68')",
		"INSERT INTO adx_payment_statements(network_code,bill_month,currency,gross,early_deduction,monthly_deduction) VALUES('123','2026-11','IDR','1100000','11000','110000')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []int{200, 409} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/admin/billing/reconciliation?month=2026-10", strings.NewReader(`{"action":"adjust","billId":1,"channelId":1,"domain":"a.test","applyMonth":"2026-11","adjustmentType":"日常清洗","rawDiff":"-10","remark":"confirmed","referenceNo":"a-1"}`))
		a.reconciliation(w, req.WithContext(context.WithValue(req.Context(), userKey{}, user{Role: "admin", Email: "admin@example.test"})))
		if w.Code != want {
			t.Fatalf("expected %d got %d %s", want, w.Code, w.Body.String())
		}
	}
	rows, err := monthWorkflows(context.Background(), a.db, "2026-11")
	if err != nil || len(rows) != 1 || rows[0].Amount == nil || rows[0].Amount.Currency != "IDR" || rows[0].Amount.Value.String() != "598400" || rows[0].AmountUSD.String() != "54.4" {
		t.Fatalf("unexpected settlement %+v %v", rows, err)
	}
}

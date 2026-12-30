package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestReportAndMonitorUseSamePublisherDay(t *testing.T) {
	a := testApp(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := a.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','t@example.test',50)")
	exec("INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,50,'1900-01-01','test')")
	exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_network_timezone) VALUES(1,'GAM','123','test','test','active','Asia/Singapore')")
	exec("INSERT INTO upstream_accounts(id,account_key,name,share_percent,soap_account_id) VALUES(1,'acct','Account',100,1)")
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-30','x.test','x.test','acct','banner',30,'gam-rest:123:test')")
	pull := func(id int64, date string, amount int) {
		t.Helper()
		exec("UPDATE revenue_facts SET revenue=? WHERE domain='x.test'", amount)
		tx, err := a.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err = recordRevenuePull(context.Background(), tx, revenuePull{origin: "gam", account: "acct", file: "test", run: id, start: "2026-11-30", end: "2026-11-30", date: date}); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	read := func(mode string) map[string]any {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/reports?start=2026-11-30&end=2026-11-30&summary=1&dimensions=url&source=rest", nil)
		w := httptest.NewRecorder()
		u := user{Role: "admin"}
		if mode == "channel" {
			u = user{Role: "channel", ChannelID: sql.NullInt64{Int64: 1, Valid: true}}
		}
		if mode == "monitor" {
			a.revenueSnapshotComparison(w, r)
		} else {
			a.reports(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
		}
		var v struct{ Summary map[string]any }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Summary == nil {
			t.Fatal(mode, w.Body.String())
		}
		return v.Summary
	}
	check := func(first, rollback, net any, current float64) {
		t.Helper()
		for _, mode := range []string{"report", "monitor"} {
			row := read(mode)
			if row["firstRevenue"] != first || row["rollbackRevenue"] != rollback || row["diffAmount"] != net || row["revenue"] != current {
				t.Fatal(mode, row)
			}
		}
	}
	pull(1, "2026-11-30", 0)
	check(nil, nil, nil, 0)
	pull(2, "2026-12-01", 120)
	pull(3, "2026-12-01", 100)
	check(100.0, nil, nil, 100)
	pull(4, "2026-12-03", 80)
	check(100.0, 20.0, -20.0, 80)
	if row := read("channel"); row["firstRevenue"] != 100.0 || row["rollbackRevenue"] != 20.0 {
		t.Fatal(row)
	}
	exec("DELETE FROM revenue_facts WHERE domain='x.test'")
	pull(8, "2026-12-04", 0)
	check(100.0, 100.0, -100.0, 0)
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-30','x.test','x.test','acct','banner',110,'gam-rest:123:test')")
	pull(5, "2026-12-07", 110)
	check(100.0, 0.0, 10.0, 110)
	for day, want := range map[string]any{"3": 80.0, "7": 110.0, "15": nil} {
		r := httptest.NewRequest("GET", "/api/reports?start=2026-11-30&end=2026-11-30&dimensions=url&baselineDay="+day, nil)
		w := httptest.NewRecorder()
		a.reports(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user{Role: "admin"})))
		var v struct{ Items []map[string]any }
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Items) != 1 || v.Items[0]["firstRevenue"] != want {
			t.Fatal(day, w.Body.String())
		}
	}
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-30','y.test','y.test','acct','banner',10,'gam-rest:123:test')")
	pull(6, "2026-12-08", 90)
	check(100.0, 10.0, -10.0, 100)
	// The missing T+1 contribution is neither a recovery nor a rollback.
	if row := read("report"); row["uncomparedAmount"] != 10.0 || row["recoveryRevenue"] != 0.0 {
		t.Fatal(row)
	}
	for _, path := range []string{"/api/reports?start=2026-11-30&end=2026-11-30&dimensions=url&sortBy=recoveryRevenue&sortDir=desc", "/api/reports?start=2026-11-30&end=2026-11-30&dimensions=url&sortBy=diffAmount&sortDir=asc"} {
		req := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		a.reports(w, req.WithContext(context.WithValue(req.Context(), userKey{}, user{Role: "admin"})))
		var report struct{ Items []map[string]any }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || len(report.Items) != 2 || report.Items[0]["firstBatchMin"] != 3.0 || report.Items[0]["currentDayMax"] != 8.0 || report.Items[0]["baselineOrigins"] != "gam" {
			t.Fatal(w.Body.String())
		}
	}
	billRead := func(extra string) map[string]any {
		req := httptest.NewRequest("GET", "/api/admin/billing/reconciliation?month=2026-11"+extra, nil)
		w := httptest.NewRecorder()
		a.reconciliation(w, req)
		var body map[string]any
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return body
	}
	acct := billRead("")["accounts"].([]any)[0].(map[string]any)
	if acct["firstDayMin"] != 0.0 || acct["firstDayMax"] != 8.0 || acct["baselineOnly"] != 1.0 || acct["first"] != 10.0 || acct["current"] != 100.0 {
		t.Fatal(acct)
	}
	tx, err := a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	b := monthlyBill{GAMAccountID: 1, Month: "2026-11", Links: []billLink{{Domain: "x.test", ChannelID: 1}}}
	err = readBillLedger(context.Background(), tx, &b)
	tx.Rollback()
	if err != nil || b.Links[0].Ledger == nil || b.Links[0].Ledger.BaselineOrigins != "gam" {
		t.Fatal(err, b.Links)
	}
	exec("INSERT INTO revenue_period_locks(original_month,locked_by) VALUES('2026-11','test')")
	pull(7, "2026-12-09", 50)
	check(100.0, 10.0, -10.0, 100)
	detail := billRead("&snapshotNetwork=123&domain=x.test&channelId=1&page=1")
	snap := detail["items"].([]any)[0].(map[string]any)
	if snap["day1"] != 100.0 || snap["day3"] != 80.0 || snap["day7"] != 110.0 || snap["day15"] != nil || snap["changeFromDay1"] != -10.0 || snap["observedAmount"] != 50.0 {
		t.Fatal("wrong day, missing checkpoint or frozen amount", snap)
	}
	if filtered := billRead("&snapshotNetwork=123&statDate=2026-11-29&page=1"); filtered["total"] != 0.0 {
		t.Fatal(filtered)
	}
	if detail["total"] != 1.0 || snap["batchId"] != 1.0 || snap["currentAmount"] != 90.0 || snap["firstDay"] != 0.0 || snap["currentDay"] != 8.0 || snap["pulledAt"] == nil {
		t.Fatal(detail)
	}
}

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
		r := httptest.NewRequest("GET", "/api/reports?start=2026-11-30&end=2026-11-30&summary=1&dimensions=url&source=rest&currentLinks=1", nil)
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
	if row := read("channel"); row["firstRevenue"] != 50.0 || row["rollbackRevenue"] != 10.0 {
		t.Fatal(row)
	}
	exec("DELETE FROM revenue_facts WHERE domain='x.test'")
	pull(8, "2026-12-04", 0)
	check(100.0, 100.0, -100.0, 0)
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-30','x.test','x.test','acct','banner',110,'gam-rest:123:test')")
	pull(5, "2026-12-07", 110)
	check(100.0, 0.0, 10.0, 110)
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-30','y.test','y.test','acct','banner',10,'gam-rest:123:test')")
	pull(6, "2026-12-08", 90)
	check(100.0, 10.0, -10.0, 100)
	exec("INSERT INTO revenue_period_locks(original_month,locked_by) VALUES('2026-11','test')")
	pull(7, "2026-12-09", 50)
	check(100.0, 10.0, -10.0, 100)
}

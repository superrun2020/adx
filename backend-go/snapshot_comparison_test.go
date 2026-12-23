package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestRevenueSnapshotComparison(t *testing.T) {
	a := testApp(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := a.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO channels(id,name,email,share_percent) VALUES(1,'One','one@example.test',80)")
	exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'GAM','123','test','test','active')")
	exec("INSERT INTO upstream_accounts(id,account_key,name,soap_account_id) VALUES(1,'acct','GAM',1)")
	exec("INSERT INTO revenue_period_locks(original_month,locked_by) VALUES('2026-11','admin')")
	add := func(id int, date, origin, account string, channel int, amount float64) {
		t.Helper()
		exec("INSERT INTO revenue_pull_batches(id,origin,run_id,pull_date,source_file,pulled_at) VALUES(?,?,?,?,?,?)", id, origin, id, date[:10], "test", date)
		exec("INSERT INTO revenue_raw_snapshots(id,pull_batch_id,pull_date,stat_date,site_domain,account_id,channel_id,source_kind,raw_revenue,upstream_payable,channel_settlement,requests,matched_requests,impressions,clicks) VALUES(?,?,?,'2026-11-30','news.example.test',?,?,'G',?,0,0,1,1,1,1)", id, id, date[:10], account, channel, amount)
	}
	add(1, "2026-11-30 12:00:00", "gam", "acct", 1, 80)
	add(2, "2026-11-30 23:00:00", "gam", "acct", 1, 90)
	add(3, "2026-12-01 23:00:00", "gam", "acct", 1, 100)
	add(4, "2026-12-01 10:00:00", "gam", "acct", 1, 120)
	add(5, "2026-12-03 08:00:00", "gam", "acct", 1, 0)
	add(6, "2026-12-07 00:00:00", "gam", "acct", 1, 105)
	add(7, "2026-12-08 00:00:00", "baseline", "acct", 1, 999)
	add(8, "2026-12-03 08:00:00", "history", "other", 1, 65)
	add(9, "2026-12-07 00:00:00", "gam", "other", 1, 62.125)
	add(10, "2026-12-01 00:00:00", "gam", "acct", 2, 99)
	add(11, "2026-12-04 00:00:00", "gam", "acct", 2, 50)
	add(12, "2026-12-30 00:00:00", "gam", "acct", 1, 101)
	exec("INSERT INTO revenue_daily_keys(" + dailyKey + ",first_id,latest_id,observed_id) VALUES('2026-11-30','news.example.test','acct',1,'G',1,3,6),('2026-11-30','news.example.test','other',1,'G',8,8,9),('2026-11-30','news.example.test','acct',2,'G',11,11,11)")
	get := func(query string, code int) []map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		a.revenueSnapshotComparison(w, httptest.NewRequest("GET", "/api/admin/regression/snapshots?start=2026-11-30&"+query, nil))
		var data struct {
			Items []map[string]any
			Total int
		}
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &data) != nil || data.Total != len(data.Items) {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return data.Items
	}
	const end = "end=2026-12-01"
	rows := get(end+"&accountId=1&domain=NEWS&channelId=1&dropsOnly=1", 200)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	row := rows[0]
	for k, v := range map[string]float64{"day0": 90, "day1": 100, "day3": 0, "day7": 105, "day30": 101, "latest": 101, "lastChange": -4, "netChange": 1, "drops": 2, "isClosed": 1} {
		if row[k] != v {
			t.Errorf("%s expected %v, got %v", k, v, row)
		}
	}
	rows = get(end+"&sortBy=latest&sortDir=asc", 200)
	if len(rows) != 3 || rows[0]["day1"] != nil || rows[0]["lastChange"] != nil || rows[1]["netChange"] != nil || rows[1]["lastChange"] != -2.875 {
		t.Fatal(rows)
	}
	rows = get(end+"&keyId=1", 200)
	if len(rows) != 5 || rows[2]["changeAmount"] != float64(-100) || rows[4]["changeAmount"] != nil {
		t.Fatal(rows)
	}
	if rows = get(end+"&domain=missing", 200); len(rows) > 0 {
		t.Fatal(rows)
	}
	get("end=2027-12-01", 400)
	get(end+"&sortBy=invalid&sortDir=desc", 400)
	get(end+"&accountId=0", 400)
	var id int
	if err := a.db.QueryRow("SELECT latest_id FROM revenue_daily_keys WHERE first_id=1").Scan(&id); err != nil || id != 3 {
		t.Fatal("closed period changed", err)
	}
}

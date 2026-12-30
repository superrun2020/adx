package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChannelReportIncomeBasisAndNoFakeZero(t *testing.T) {
	a := testApp(t)
	for _, s := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'One','a@test.invalid',80),(2,'Two','b@test.invalid',30)",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent) VALUES(1,'acct','Account',85)",
		`INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,impressions,requests,matched_requests,source_file) VALUES
 (1,'2026-11-01','a.test','a.test','acct','banner',100,1000,2000,1600,'gam-rest:111:day'),
 (2,'2026-11-01','b.test','b.test','acct','other',999,1000,2000,1600,'gam-rest:222:day'),
 (1,'2026-11-01','c.test','c.test','acct','empty',0,0,0,0,'gam-rest:111:day')`,
	} {
		if _, err := a.db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	read := func(extra string, export bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/reports?start=2026-11-01&end=2026-11-01&source=rest&summary=1&"+extra, nil)
		w := httptest.NewRecorder()
		u := user{Role: "channel", ChannelID: sql.NullInt64{Valid: true, Int64: 1}}
		a.serveReports(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)), export)
		return w
	}
	for _, dims := range []string{"url", "adUnit"} {
		w := read("dimensions="+dims+"&sortBy=ecpm&sortDir=asc", false)
		var data struct {
			Items   []map[string]any
			Summary map[string]any
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Items) < 2 {
			t.Fatal(w.Body.String())
		}
		var first, empty map[string]any
		for _, item := range data.Items {
			if (dims == "url" && item["url"] == "a.test") || (dims == "adUnit" && item["adUnit"] == "banner") { first = item }
			if (dims == "url" && item["url"] == "c.test") || (dims == "adUnit" && item["adUnit"] == "empty") { empty = item }
		}
		if first == nil || empty == nil { t.Fatal(data) }
		if first["incomeBasis"] != "raw" || first["dataSource"] != "gam" || first["matchRate"] != 80.0 || first["revenue"] != 100.0 || first["ecpm"] != 100.0 || data.Summary["revenue"] != 100.0 || first["adjustedEcpm"] != 100.0 || first["allocationStatus"] != "estimated" {
			t.Fatal(data)
		}
		if empty["ecpm"] != nil || empty["matchRate"] != nil || empty["allocationStatus"] != "no_impressions" {
			t.Fatal(empty)
		}
		for _, forbidden := range []string{"grossRevenue", "upstreamRevenue", "grossProfit", "upstreamSharePercent", "channelSharePercent", "b.test", "adjustedRevenue"} {
			if strings.Contains(w.Body.String(), forbidden) {
				t.Fatal(w.Body.String())
			}
		}
	}
	for _, q := range []string{"channelId=2", "minGrossProfit=3", "sortBy=upstreamRevenue&sortDir=desc"} {
		if w := read("dimensions=url&"+q, false); w.Code != 403 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	csv := read("dimensions=url&basis=1&metrics=revenue,ecpm,matchRate,grossProfit,upstreamRevenue&minEcpm=0", true).Body.String()
	if !strings.Contains(csv, `"a.test","100","100","80","gam","raw"`) || strings.Contains(csv, "c.test") || strings.Contains(csv, "grossProfit") || strings.Contains(csv, "upstreamRevenue") {
		t.Fatal(csv)
	}
}

func TestReportSnapshotUsesStoredShare(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','t@test.invalid',80)",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent) VALUES(1,'acct','Account',85)",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,impressions,source_file) VALUES(1,'2026-11-01','a.test','a.test','acct','banner',100,1000,'gam-rest:123:test')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	pull := func(id int64, day string) {
		tx, err := a.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err = recordRevenuePull(context.Background(), tx, revenuePull{origin: "gam", account: "acct", run: id, date: day, start: "2026-11-01", end: "2026-11-01"}); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	pull(1, "2026-11-02")
	if _, err := a.db.Exec("UPDATE revenue_facts SET revenue=80,ad_unit='second'"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("INSERT INTO channel_share_rules(channel_id,scope_type,scope_value,share_percent,effective_from,created_by) VALUES(1,'ad_unit','second',50,'1900-01-01','test')"); err != nil {
		t.Fatal(err)
	}
	pull(2, "2026-11-04")
	r := httptest.NewRequest("GET", "/api/reports?start=2026-11-01&end=2026-11-01&dimensions=url&summary=1", nil)
	u := user{Role: "channel", ChannelID: sql.NullInt64{Valid: true, Int64: 1}}
	w := httptest.NewRecorder()
	a.reports(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
	var body struct{ Summary map[string]any }
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Summary["firstRevenue"] != 100.0 || body.Summary["revenue"] != 80.0 || body.Summary["rollbackRevenue"] != 20.0 {
		t.Fatal(w.Body.String())
	}
}

func TestBillSourceExactMonthAndUnassigned(t *testing.T) {
	a := testApp(t)
	for _, s := range []string{
		`INSERT INTO adx_monthly_bills(id,bill_month,gam_account_id,network_code,gam_account_name,settlement_account,currency,settlement_date,fx_rate,gross,upstream,upstream_percent,updated_by)
 VALUES(1,'2026-11',1,'141','one','one','IDR','2026-11-30','15000','1500000','1275000','85','test')`,
		`INSERT INTO adx_bill_source_snapshots VALUES(1,'acct','stamp','[{"Domain":"same.test","Date":"2026-11-01","USD":"1.234567"},{"Domain":"same.test","Date":"2026-11-02","USD":"0.000001"},{"Domain":"unassigned.test","Date":"2026-11-02","USD":"2"}]')`,
	} {
		if _, err := a.db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	read := func(id, month string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/admin/billing/"+id+"/source?month="+month, nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		a.monthlySource(w, r)
		return w
	}
	w := read("1", "2026-11")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"totalUsd":"3.234568"`) || !strings.Contains(w.Body.String(), `"revenue":"1.234568"`) || !strings.Contains(w.Body.String(), "unassigned.test") {
		t.Fatal(w.Body.String())
	}
	if read("1", "2026-10").Code != 404 || read("2", "2026-11").Code != 404 || read("1", "bad").Code != 400 {
		t.Fatal("incorrect source scope")
	}
}

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestNewLinksBeforeAndAfterDelivery(t *testing.T) {
	a := testApp(t)
	exec := func(s string) {
		t.Helper()
		if _, err := a.db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO channels(id,name,email,share_percent) VALUES(1,'One','one@example.test',80),(2,'Two','two@example.test',70)")
	exec("INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(2,70,'1900-01-01','test')")
	exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'New','123456','x','test','active')")
	exec("INSERT INTO upstream_accounts(id,account_key,name,share_percent,soap_account_id) VALUES(1,'new-key','New',85,1)")
	exec("INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,finished_at) VALUES(1,'2026-12-17','2026-12-18','success','2026-12-18 01:12:34'),(1,'2026-12-15','2026-12-15','success','2026-12-18 01:13:00')")
	exec("INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('123456','new.example.test',2,1,'test'),('234567','new.example.test',NULL,1,'test')")
	exec("INSERT INTO adx_gam_report_domains(network_code,domain) VALUES('123456','new.example.test'),('123456','other.example.test')")
	get := func(handler http.HandlerFunc, q string, channel int64) map[string]any {
		t.Helper()
		u := user{ID: 1, Role: "admin"}
		if channel > 0 {
			u = user{ID: 2, Role: "channel", ChannelID: sql.NullInt64{Int64: channel, Valid: true}}
		}
		r := httptest.NewRequest("GET", "/?start=2026-12-18&end=2026-12-18&source=rest&summary=1&domain=new.example.test&"+q, nil)
		w := httptest.NewRecorder()
		handler(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
		var out map[string]any
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Body.String())
		}
		return out
	}
	options := get(a.reportFilterOptions, "", 0)
	if len(array(options["links"])) != 3 || object(array(options["accounts"])[0])["syncedAt"] != "2026-12-18 01:12:34" {
		t.Fatal(options)
	}
	if empty := get(a.reports, "dimensions=url", 0); empty["total"] != float64(0) || empty["summary"] != nil {
		t.Fatal(empty)
	}
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,requests,matched_requests,impressions,revenue,source_file) VALUES(1,'2026-12-18','new.example.test','new.example.test','new-key','banner','11',10,6,5,0.002,'gam-rest:123456:x'),(1,'2026-12-18','new.example.test','new.example.test','old-key','banner','22',7,0,0,0,'gam-rest:234567:x')")
	q := "dimensions=url,channel,account,adUnit,adUnitId&pageSize=1"
	r := get(a.reports, q, 0)
	if r["total"] != float64(2) || intMap(object(r["summary"]), "requests") != 17 || object(array(r["items"])[0])["channel"] != "Two" {
		t.Fatal(r)
	}
	if old := get(a.reports, q+"&page=2", 0); object(array(old["items"])[0])["channel"] != "待分配" {
		t.Fatal(old)
	}
	if wrong := get(a.reports, q+"&channelId=1", 0); wrong["total"] != float64(0) {
		t.Fatal(wrong)
	}
	if own := get(a.reports, q+"&channelId=2", 0); intMap(object(own["summary"]), "requests") != 10 {
		t.Fatal(own)
	}
	if own := get(a.reports, "dimensions=url", 2); object(own["summary"])["revenue"] != 0.00119 {
		t.Fatal(own)
	}
	if other := get(a.reports, "dimensions=url", 1); other["total"] != float64(0) {
		t.Fatal(other)
	}
	exec("UPDATE revenue_facts SET revenue=0.0000006")
	if small := get(a.reports, q, 0); object(small["summary"])["revenue"] != 0.000001 {
		t.Fatal(small)
	}
	if dailyDollars(0.003857) != "$0.003857" {
		t.Fatal("tiny revenue was rounded to zero")
	}
	exec("INSERT INTO ad_unit_domains(ad_unit,domain,created_by) VALUES('banner','mapped.example.test','test')")
	source, args := groupedReportSource(url.Values{"domain": {"mapped.example.test"}}, nil, "2026-12-18", "2026-12-18")
	got, err := firstMap(a.db, "SELECT SUM(requests) requests FROM "+source, args...)
	if err != nil || intMap(got, "requests") != 17 {
		t.Fatal(got, err)
	}
}

func TestSyncReplacesFilteredReport(t *testing.T) {
	a := testApp(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d, _ := reportDefinition("2026-12-17", "2026-12-18")
		id := "11"
		switch r.Method {
		case "GET":
			d["filters"] = []any{map[string]any{"field": "SITE"}}
		case "POST":
			var payload map[string]any
			if json.NewDecoder(r.Body).Decode(&payload) != nil || object(payload["reportDefinition"])["filters"] != nil || payload["visibility"] != "HIDDEN" {
				t.Error(payload)
			}
			id = "12"
		default:
			t.Errorf("modified original report: %s", r.Method)
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "networks/123456/reports/" + id, "reportDefinition": d})
	}))
	defer server.Close()
	a.gamClient = server.Client()
	a.gamAPIBase = server.URL + "/v1/"
	got, err := a.setRestReportRange(context.Background(), "123456", "test", "networks/123456/reports/11", "2026-12-17", "2026-12-18")
	if err != nil || got["name"] != "networks/123456/reports/12" {
		t.Fatal(got, err)
	}
}

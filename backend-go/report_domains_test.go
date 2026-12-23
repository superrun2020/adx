package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestDefaultHiddenOnlyInUnitDetail(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO channels(id,name,email,share_percent) VALUES(1,'One','one@test.invalid',100)"); err != nil {
		t.Fatal(err)
	}
	for _, unit := range []string{"Default", "domain-banner1", "domain-ANC", "default-banner"} {
		if _, err := a.db.Exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,requests,source_file) VALUES(1,'2026-11-30','example.com','example.com','acct',?,1,'gam-rest:123:test')", unit); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		query    string
		count    int
		requests float64
	}{
		{"dimensions=url,adUnit", 3, 1}, {"dimensions=url", 1, 4}, {"dimensions=url&adUnit=Default", 0, 0},
		{"dimensions=url&drill=" + url.QueryEscape(`{"adUnit":"Default"}`), 0, 0},
	} {
		req := httptest.NewRequest("GET", "/api/reports?start=2026-11-30&end=2026-11-30&"+c.query, nil)
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, user{ID: 1, Role: "admin"}))
		res := httptest.NewRecorder()
		a.reports(res, req)
		var body struct {
			Total int
			Items []struct {
				AdUnit   string
				Requests float64
			}
		}
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || res.Code != 200 || body.Total != c.count || len(body.Items) != c.count {
			t.Fatalf("%s: %s", c.query, res.Body.String())
		}
		for _, r := range body.Items {
			if r.AdUnit == "Default" || r.Requests != c.requests {
				t.Fatalf("%s: %+v", c.query, r)
			}
		}
	}
}

func TestReportMultipleDomains(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','channel@example.test',100)"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,100,'1900-01-01','test')"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		domain  string
		revenue int
	}{
		{"alpha.example.test", 10}, {"beta.example.test", 20}, {"other.test", 30},
	} {
		_, err := a.db.Exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,requests,impressions,revenue,source_file) VALUES(1,'2026-11-10',?,?,'acct','unit','42',10,10,?,'gam-rest:test')", "https://"+item.domain, item.domain, item.revenue)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := func(domain, mode string, pageTwo, export bool) (int, map[string]any, string) {
		values := url.Values{"start": {"2026-11-10"}, "end": {"2026-11-10"}, "dimensions": {"url"}, "domain": {domain}, "domainMatch": {mode}}
		if pageTwo {
			values.Set("pageSize", "1")
			values.Set("page", "2")
		}
		path := "/api/reports"
		if export {
			path += "/export"
		}
		req := httptest.NewRequest(http.MethodGet, path+"?"+values.Encode(), nil)
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, user{ID: 1, Role: "admin"}))
		response := httptest.NewRecorder()
		if export {
			a.reportsExport(response, req)
			return response.Code, nil, response.Body.String()
		}
		a.reports(response, req)
		var body map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return response.Code, body, ""
	}
	for _, item := range []struct {
		domain, mode string
		want         int
	}{
		{"alpha.example.test", "exact", 1},
		{"alpha.example.test, beta.example.test", "exact", 2},
		{"alpha.example.test;ALPHA.EXAMPLE.TEST；beta.example.test", "exact", 2},
		{"alpha.example\nbeta.example", "contains", 2},
		{"example.test", "contains", 2},
	} {
		status, body, _ := request(item.domain, item.mode, false, false)
		if status != 200 || int(body["total"].(float64)) != item.want {
			t.Fatalf("domain=%q mode=%s: status=%d body=%v", item.domain, item.mode, status, body)
		}
	}
	status, body, _ := request("alpha.example.test,beta.example.test", "exact", true, false)
	if status != 200 || int(body["total"].(float64)) != 2 || len(body["items"].([]any)) != 1 {
		t.Fatalf("pagination: status=%d body=%v", status, body)
	}
	status, _, csv := request("alpha.example.test,beta.example.test", "exact", false, true)
	if status != 200 || !strings.Contains(csv, "alpha.example.test") || !strings.Contains(csv, "beta.example.test") || strings.Contains(csv, "other.test") {
		t.Fatalf("CSV: status=%d body=%s", status, csv)
	}
	for _, domain := range []string{strings.Repeat("x", 254), strings.Join(func() []string {
		items := make([]string, 21)
		for i := range items {
			items[i] = "site" + strconv.Itoa(i) + ".test"
		}
		return items
	}(), ",")} {
		status, _, _ := request(domain, "exact", false, false)
		if status != 400 {
			t.Fatalf("invalid domain %q status=%d", domain, status)
		}
	}
}

func TestReportIncludesRollbackPerDomainAndSummary(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','channel@example.test',100)",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,100,'1900-01-01','test')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_upstream_account_id) VALUES(1,'GAM','123','test','test','active',1)",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent,soap_account_id) VALUES(1,'acct','Account',100,1)",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-11-24','news.example.test','news.example.test','acct','banner',80,'gam-rest:123:today')",
		"INSERT INTO revenue_pull_batches(id,origin,run_id,pull_date,source_file) VALUES(1,'gam',1,'2026-11-25','test')",
		"INSERT INTO revenue_raw_snapshots(id,pull_batch_id,pull_date,stat_date,site_domain,account_id,channel_id,source_kind,raw_revenue,upstream_payable,channel_settlement,requests,matched_requests,impressions,clicks) VALUES(1,1,'2026-11-25','2026-11-24','news.example.test','acct',1,'G',100,100,100,0,0,0,0)",
		"INSERT INTO revenue_pull_batches(id,origin,run_id,pull_date,source_file) VALUES(2,'gam',2,'2026-11-27','test')",
		"INSERT INTO revenue_raw_snapshots(id,pull_batch_id,pull_date,stat_date,site_domain,account_id,channel_id,source_kind,raw_revenue,upstream_payable,channel_settlement,requests,matched_requests,impressions,clicks) VALUES(2,2,'2026-11-27','2026-11-24','news.example.test','acct',1,'G',80,80,80,0,0,0,0)",
		"INSERT INTO revenue_daily_keys VALUES('2026-11-24','news.example.test','acct',1,'G',1,2,2)",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/api/reports?start=2026-11-24&end=2026-11-24&dimensions=url&summary=1", nil)
	request = request.WithContext(context.WithValue(request.Context(), userKey{}, user{ID: 1, Role: "admin"}))
	response := httptest.NewRecorder()
	a.reports(response, request)
	var body struct {
		Summary map[string]any
		Items   []map[string]any
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil {
		t.Fatalf("rollback report returned %d: %s", response.Code, response.Body.String())
	}
	if len(body.Items) != 1 || numberValue(body.Items[0]["rollbackRevenue"]) != 20 || numberValue(body.Items[0]["postRollbackRevenue"]) != 80 {
		t.Fatalf("unexpected per-domain rollback values: %+v", body.Items)
	}
	if numberValue(body.Summary["rollbackRevenue"]) != 20 || numberValue(body.Summary["postRollbackRevenue"]) != 80 {
		t.Fatalf("unexpected summary rollback values: %+v", body.Summary)
	}
}

func TestChannelReportCanGroupByAdUnitWithoutExposingID(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','channel@example.test',80)",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,80,'1900-01-01','test')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent) VALUES(1,'acct','Account',85)",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,requests,matched_requests,impressions,clicks,revenue,source_file) VALUES(1,'2026-11-24','news.example.test','news.example.test','acct','banner1','private-id',100,80,70,5,10,'gam-rest:123:today')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/api/reports?start=2026-11-24&end=2026-11-24&dimensions=adUnit&page=1&pageSize=50&source=rest", nil)
	request = request.WithContext(context.WithValue(request.Context(), userKey{}, user{ID: 2, Role: "channel", ChannelID: sql.NullInt64{Int64: 1, Valid: true}}))
	response := httptest.NewRecorder()
	a.reports(response, request)
	var body map[string]any
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil {
		t.Fatalf("channel ad unit report returned %d: %s", response.Code, response.Body.String())
	}
	rows := body["items"].([]any)
	if len(rows) != 1 {
		t.Fatalf("unexpected channel ad unit rows: %s", response.Body.String())
	}
	row := rows[0].(map[string]any)
	if row["adUnit"] != "banner1" || row["adUnitId"] != nil || row["channelRevenue"] != 6.8 {
		t.Fatalf("channel received incorrect or excessive ad unit data: %+v", row)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/reports?start=2026-11-24&end=2026-11-24&dimensions=adUnitId&page=1&pageSize=50&source=rest", nil)
	request = request.WithContext(context.WithValue(request.Context(), userKey{}, user{ID: 2, Role: "channel", ChannelID: sql.NullInt64{Int64: 1, Valid: true}}))
	response = httptest.NewRecorder()
	a.reports(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("unexpected status for restricted ID: %d", response.Code)
	}
}

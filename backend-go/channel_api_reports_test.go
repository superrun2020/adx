package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUnifiedUpstreamSettlementPreservesEarlierRates(t *testing.T) {
	a := testApp(t)
	today := upstreamShareDate()
	day, _ := time.Parse(time.DateOnly, today)
	yesterday := day.AddDate(0, 0, -1).Format(time.DateOnly)
	tomorrow := day.AddDate(0, 0, 1).Format(time.DateOnly)
	for _, s := range []string{
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent) VALUES(1,'first','First',85),(2,'second','Second',75)",
		"INSERT INTO upstream_share_versions(upstream_account_id,share_percent,effective_from,created_by) VALUES(1,85,'1900-01-01','test')",
	} {
		if _, err := a.db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	admin := user{Role: "admin", Email: "test@example.test"}
	request := func(method, payload string, handler http.HandlerFunc, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/admin/upstream-share", strings.NewReader(payload))
		res := httptest.NewRecorder()
		handler(res, req.WithContext(context.WithValue(req.Context(), userKey{}, admin)))
		if res.Code != status {
			t.Fatalf("got %d: %s", res.Code, res.Body.String())
		}
		return res.Body.String()
	}
	request("PUT", fmt.Sprintf(`{"sharePercent":90,"effectiveFrom":%q}`, yesterday), a.updateUpstreamShare, 400)
	request("PUT", fmt.Sprintf(`{"sharePercent":90,"effectiveFrom":%q}`, today), a.updateUpstreamShare, 200)
	request("PUT", fmt.Sprintf(`{"sharePercent":95,"effectiveFrom":%q}`, tomorrow), a.updateUpstreamShare, 200)
	if body := request("GET", "", a.upstreamShare, 200); !strings.Contains(body, `"sharePercent":90`) {
		t.Fatal(body)
	}
	request("POST", `{"accountKey":"third","name":"Third"}`, a.createUpstreamAccount, 201)
	for _, item := range []struct {
		reportDate, account string
		want                float64
	}{
		{yesterday, "first", 85}, {yesterday, "second", 75},
		{today, "first", 90}, {today, "second", 90}, {today, "third", 90},
		{tomorrow, "first", 95}, {tomorrow, "second", 95}, {tomorrow, "third", 95},
	} {
		var share float64
		query := "SELECT " + upstreamShareSQL("rf") + " FROM (SELECT ? report_date,? account) rf"
		if err := a.db.QueryRow(query, item.reportDate, item.account).Scan(&share); err != nil || share != item.want {
			t.Fatalf("%s %s: got %.2f, want %.2f (%v)", item.account, item.reportDate, share, item.want, err)
		}
	}
}

func TestChannelShareChangeAppliesFromEffectiveDay(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'GAM','123','test','test','active')",
		"INSERT INTO channels(id,name,email,share_percent,api_secret_hash) VALUES(1,'One','one@test.invalid',80,'" + sha256Hex("share-test-key") + "')",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,80,'1900-01-01','test')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent,soap_account_id) VALUES(1,'acc','Account',85,1)",
		"INSERT INTO link_metadata(network_code,domain,channel_id,updated_by) VALUES('123','one.example.test',1,'test'),('123','two.example.test',1,'test')",
		"INSERT INTO channel_domain_share_rules(id,upstream_account_id,channel_id,domain,share_percent,effective_from,created_by) VALUES(1,1,1,'one.example.test',70,'2026-11-01','test')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	for _, date := range []string{"2026-11-25", "2026-11-26", "2026-11-27"} {
		for _, domain := range []string{"one.example.test", "two.example.test"} {
			if _, err := a.db.Exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,requests,matched_requests,impressions,clicks,revenue,source_file) VALUES(1,?,?,?,'acc',1000,750,600,12,100,'gam-rest:123:test')", date, domain, domain); err != nil {
				t.Fatal(err)
			}
		}
	}
	admin := user{Role: "admin", Email: "test@example.test"}
	base := httptest.NewRequest("PUT", "/api/admin/channels/1", strings.NewReader(`{"name":"One","sharePercent":60,"effectiveFrom":"2026-11-26"}`))
	base.SetPathValue("id", "1")
	response := httptest.NewRecorder()
	a.updateChannel(response, base.WithContext(context.WithValue(base.Context(), userKey{}, admin)))
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	override := httptest.NewRequest("PUT", "/api/admin/domain-share-rules/1", strings.NewReader(`{"upstreamAccountId":1,"channelId":1,"domain":"one.example.test","sharePercent":90,"effectiveFrom":"2026-11-26"}`))
	override.SetPathValue("id", "1")
	response = httptest.NewRecorder()
	a.updateDomainShareRule(response, override.WithContext(context.WithValue(override.Context(), userKey{}, admin)))
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	req := httptest.NewRequest("GET", "/api/public/channel/reports?start_date=2026-11-25&end_date=2026-11-27&sort_by=date&sort_order=asc", nil)
	req.Header.Set("Authorization", "Bearer share-test-key")
	response = httptest.NewRecorder()
	a.routes().ServeHTTP(response, req)
	var got struct {
		Data []struct {
			Revenue  float64
			Requests int64
		}
		Summary struct{ Revenue float64 }
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &got) != nil || len(got.Data) != 6 {
		t.Fatal(response.Body.String())
	}
	for index, want := range []float64{59.5, 68, 76.5, 51, 76.5, 51} {
		if got.Data[index].Revenue != want || got.Data[index].Requests != 1000 {
			t.Fatal(response.Body.String())
		}
	}
	if got.Summary.Revenue != 382.5 {
		t.Fatal(response.Body.String())
	}
}

func TestChannelAPIDimensionsSettlementAndOwnership(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent,api_secret_hash) VALUES(1,'One','one@test.invalid',90,'" + sha256Hex("key-one") + "'),(2,'Two','two@test.invalid',90,'" + sha256Hex("key-two") + "')",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,90,'1900-01-01','test'),(2,90,'1900-01-01','test')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'GAM','123','test','test','active')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent,soap_account_id) VALUES(1,'acc','Account',85,1)",
		"INSERT INTO link_metadata(network_code,domain,channel_id,updated_by) VALUES('123','news.example.test',1,'test'),('123','moved.example.test',2,'test')",
		"INSERT INTO revenue_facts(channel_id,report_date,hour,url,domain,account,ad_unit,ad_unit_id,country,requests,matched_requests,impressions,clicks,revenue,source_file) VALUES(1,'2026-11-24',1,'news.example.test','news.example.test','acc','banner1','100','US',1000,500,400,20,100,'gam-rest:123:report'),(1,'2026-11-24',2,'news.example.test','news.example.test','acc','banner2','200','CA',1000,900,600,30,50,'gam-rest:123:report'),(1,'2026-11-24',2,'moved.example.test','moved.example.test','acc','private-unit','999','US',9999,9999,9999,999,999,'gam-rest:123:report')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path, key string, status int) map[string]any {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "adxpub.geekforest.ai"
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s status %d %s", path, w.Code, w.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	dates := "?start_date=2026-11-24&end_date=2026-11-24"
	report := get("/api/public/channel/reports"+dates, "key-one", 200)
	data := report["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("leaked reassigned site: %+v", data)
	}
	row := data[0].(map[string]any)
	if row["revenue"] != 114.75 || row["match_rate"] != 70.0 || row["click_rate"] != 5.0 {
		t.Fatalf("incorrect settlement or weighted rates: %+v", row)
	}
	for _, preset := range []struct{ path, dimensions string }{
		{"by-domain", "url"}, {"by-date", "date"}, {"by-hour", "date,hour"},
		{"by-account", "account"}, {"by-country", "country"}, {"by-ad-unit", "ad_unit"},
	} {
		path := "/api/public/channel/reports/" + preset.path
		filter := "&domains=example.test&include_subdomains=true&source=rest"
		got := get(path+dates+filter, "key-one", 200)
		want := get("/api/public/channel/reports"+dates+filter+"&dimensions="+preset.dimensions, "key-one", 200)
		if !reflect.DeepEqual(got["data"], want["data"]) || !reflect.DeepEqual(got["summary"], want["summary"]) {
			t.Fatalf("%s differs from the grouped report: %+v", path, got)
		}
		if got["summary"].(map[string]any)["revenue"] != 114.75 {
			t.Fatalf("%s returned incorrect settlement or scope: %+v", path, got)
		}
		get(path+dates+"&channel_id=2", "key-one", 403)
		get(path+dates, "", 401)
	}
	byUnit := get("/api/public/channel/reports"+dates+"&dimensions=ad_unit", "key-one", 200)
	unitRows := byUnit["data"].([]any)
	if len(unitRows) != 2 {
		t.Fatalf("ad unit report returned unexpected rows: %+v", byUnit)
	}
	for _, item := range unitRows {
		row := item.(map[string]any)
		if row["ad_unit"] == nil || row["ad_unit_id"] != nil {
			t.Fatalf("ad unit report exposed an ID or omitted the unit name: %+v", row)
		}
	}
	detail := get("/api/public/channel/reports"+dates+"&dimensions=date,hour,domain,country,account,ad_unit,ad_unit_id,channel,advertiser,bd&country=US&metrics=revenue,requests&sort_by=requests&sort_order=asc", "key-one", 200)
	rows := detail["data"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["ad_unit_id"] != "100" {
		t.Fatalf("incorrect dimension filter: %+v", rows)
	}
	sourceReport := get("/api/public/channel/reports"+dates+"&dimensions=date,network_code,data_source,raw_url&network_code=123&data_source=gam_rest", "key-one", 200)
	sourceRows := sourceReport["data"].([]any)
	if len(sourceRows) != 1 || sourceRows[0].(map[string]any)["network_code"] != "123" || sourceRows[0].(map[string]any)["data_source"] != "gam_rest" {
		t.Fatalf("incorrect network or source dimensions: %+v", sourceRows)
	}
	paged := get("/api/public/channel/reports"+dates+"&dimensions=ad_unit&page_size=1&sort_by=revenue", "key-one", 200)
	if paged["meta"].(map[string]any)["total"] != 2.0 || paged["meta"].(map[string]any)["has_more"] != true {
		t.Fatal(paged)
	}
	filtered := get("/api/public/channel/reports"+dates+"&dimensions=ad_unit&min_revenue=50", "key-one", 200)
	if filtered["summary"].(map[string]any)["revenue"] != 76.5 {
		t.Fatal(filtered)
	}
	summary := get("/api/public/channel/summary"+dates+"&domains=example.test&include_subdomains=true", "key-one", 200)
	if summary["summary"].(map[string]any)["revenue"] != 114.75 {
		t.Fatal(summary)
	}
	if _, err := a.db.Exec("INSERT INTO link_metadata(network_code,domain,channel_id,updated_by) VALUES('123','extra.example.test',1,'test')"); err != nil {
		t.Fatal(err)
	}
	assigned := get("/api/public/channel/domains"+dates+"&domains=news.example.test", "key-one", 200)
	if assigned["meta"].(map[string]any)["total"] != 1.0 {
		t.Fatalf("domain filter included unrelated assigned site: %+v", assigned)
	}
	get("/api/public/channel/reports"+dates, "key-one", 200)
	cachedRequest := httptest.NewRequest("GET", "/api/public/channel/reports"+dates, nil)
	cachedRequest.Header.Set("Authorization", "Bearer key-one")
	cachedResponse := httptest.NewRecorder()
	a.routes().ServeHTTP(cachedResponse, cachedRequest)
	if cachedResponse.Header().Get("Server-Timing") != "app-cache;desc=hit;dur=0" {
		t.Fatalf("identical query missed cache: %s", cachedResponse.Header().Get("Server-Timing"))
	}
	if _, err := a.db.Exec("UPDATE link_metadata SET channel_id=1 WHERE domain='moved.example.test'"); err != nil {
		t.Fatal(err)
	}
	afterAssignment := get("/api/public/channel/reports"+dates, "key-one", 200)
	if len(afterAssignment["data"].([]any)) != 2 {
		t.Fatalf("ownership change served stale cache: %+v", afterAssignment)
	}
	if _, err := a.db.Exec("UPDATE link_metadata SET channel_id=2 WHERE domain='moved.example.test'"); err != nil {
		t.Fatal(err)
	}
	a.invalidateReportCache()
	var concurrent sync.WaitGroup
	results := make(chan error, 20)
	for i := 0; i < 20; i++ {
		concurrent.Add(1)
		go func() {
			defer concurrent.Done()
			request := httptest.NewRequest("GET", "/api/public/channel/reports"+dates, nil)
			request.Header.Set("Authorization", "Bearer key-one")
			response := httptest.NewRecorder()
			a.routes().ServeHTTP(response, request)
			if response.Code != 200 {
				results <- fmt.Errorf("concurrent request returned %d: %s", response.Code, response.Body.String())
				return
			}
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body["code"] != float64(0) {
				results <- fmt.Errorf("concurrent response invalid: %v", err)
			}
		}()
	}
	concurrent.Wait()
	close(results)
	for err := range results {
		t.Fatal(err)
	}
	legacy := get("/api/public/channel/revenue"+dates, "key-one", 200)
	if legacy["meta"].(map[string]any)["mode"] != "detail" || len(legacy["data"].([]any)) != 2 {
		t.Fatal(legacy)
	}
	get("/api/public/channel/reports"+dates+"&channel_id=2", "key-one", 403)
	get("/api/public/channel/reports"+dates+"&dimensions=made_up", "key-one", 400)
	get("/api/public/channel/reports"+dates+"&metrics=gross_profit", "key-one", 400)
	get("/api/public/channel/reports"+dates+"&sort_by=revenue%3BDROP", "key-one", 400)
	get("/api/public/channel/reports?start_date=2026-11-25&end_date=2026-11-24", "key-one", 400)
	get("/api/public/channel/reports"+dates+"&hour=24", "key-one", 400)
	get("/api/public/channel/reports"+dates, "wrong", 401)
	get("/api/public/channel/reports"+dates, "", 401)
	for _, path := range []string{"/api/public/channel/domains", "/api/public/channel/summary"} {
		get(path+dates, "key-one", 200)
	}
}

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestChannelAdUnitOptionsAndFilteredExport(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(81,'Own','own@unit.test',90),(82,'Other','other@unit.test',80)",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(81,90,'1900-01-01','test')",
		"INSERT INTO users(id,email,name,password_hash,role,channel_id,status) VALUES(181,'viewer@unit.test','Own','fixture','channel',81,'active')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by,rest_channel_id) VALUES(1,'One','111','test','active','test',81),(2,'Two','222','test','active','test',81)",
		"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('111','news.own.test',81,1,'test'),('111','shop.own.test',81,1,'test'),('111','pending.own.test',NULL,1,'test'),('111','moved.own.test',82,1,'test')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct{ domain, unit, source string }{
		{"news.own.test", "news-banner", "gam-rest:111:test"}, {"news.own.test", "news-anchor", "gam-rest:111:test"},
		{"news.own.test", "Default", "gam-rest:111:test"}, {"shop.own.test", "shop-banner", "gam-rest:111:test"},
		{"pending.own.test", "pending-banner", "gam-rest:111:test"}, {"moved.own.test", "other-banner", "gam-rest:111:test"},
		{"news.own.test", "wrong-network", "gam-rest:222:test"},
	} {
		if _, err := a.db.Exec("INSERT INTO revenue_facts(channel_id,report_date,domain,account,ad_unit,revenue,requests,source_file) VALUES(81,'2026-12-01',?,'acct',?,10,100,?)", row.domain, row.unit, row.source); err != nil {
			t.Fatal(err)
		}
	}
	u := user{Role: "channel", ChannelID: sql.NullInt64{Int64: 81, Valid: true}}
	check := func(query string, preview bool, want []string) {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/channel/reports/ad-units?start=2026-12-01&end=2026-12-02&"+query, nil)
		r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
		w := httptest.NewRecorder()
		if preview {
			r.SetPathValue("id", "181")
			r.SetPathValue("path", "api/channel/reports/ad-units")
			a.channelPreview(w, r)
		} else {
			a.channelReportAdUnits(w, r)
		}
		var result struct{ Items []struct{ AdUnit string } }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 {
			t.Fatalf("%d %s %v", w.Code, w.Body.String(), err)
		}
		names := []string{}
		for _, row := range result.Items {
			names = append(names, row.AdUnit)
		}
		if !reflect.DeepEqual(names, want) {
			t.Fatalf("units %v want %v", names, want)
		}
	}
	check("", false, []string{"news-anchor", "news-banner", "shop-banner"})
	check("domain="+url.QueryEscape("https://news.own.test/")+"&domainMatch=exact", true, []string{"news-anchor", "news-banner"})
	check("domain=pending&domainMatch=contains", false, []string{})
	for _, export := range []bool{false, true} {
		r := httptest.NewRequest("GET", "/api/reports?start=2026-12-01&end=2026-12-02&dimensions=url,adUnit&adUnit=news-banner&metrics=requests,revenue", nil)
		r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
		w := httptest.NewRecorder()
		if export {
			a.reportsExport(w, r)
		} else {
			a.reports(w, r)
		}
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, "news-banner") || strings.Contains(body, "news-anchor") || strings.Contains(body, "wrong-network") {
			t.Fatalf("filtered report export=%v %d %s", export, w.Code, body)
		}
	}
}

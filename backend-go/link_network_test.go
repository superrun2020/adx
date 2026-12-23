package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestObservedNetworkIsNotAnotherRegistration(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	exec := func(q string) {
		t.Helper()
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO channels(id,name,email) VALUES(1,'One','one@example.test')")
	exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by) VALUES(1,'Old','123456','x','active','test'),(2,'New','234567','x','active','test')")
	exec("INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('234567','new.example.test',1,1,'admin'),('123456','both.example.test',1,1,'admin'),('234567','both.example.test',1,1,'admin')")
	for i := 0; i < 2; i++ {
		tx, err := a.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err = storeGamDomains(ctx, tx, "123456", []string{"new.example.test", "other.example.test", "both.example.test"}); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	old, err := a.observedElsewhere(ctx, "123456")
	if err != nil || len(old) != 1 || !old["new.example.test"] {
		t.Fatal(old, err)
	}
	req := httptest.NewRequest("GET", "/?includeLinks=1", nil)
	w := httptest.NewRecorder()
	if err = a.sendSiteDomains(w, req, "123456", []string{"new.example.test"}); err != nil || strings.Contains(w.Body.String(), "new.example.test") || !strings.Contains(w.Body.String(), "other.example.test") {
		t.Fatal(w.Body.String(), err)
	}
	w = httptest.NewRecorder()
	a.reportFilterOptions(w, req)
	if w.Code != 200 || strings.Count(w.Body.String(), "new.example.test") != 1 || strings.Count(w.Body.String(), "both.example.test") != 2 {
		t.Fatal(w.Body.String())
	}
	exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,requests,source_file) VALUES(1,'2026-12-17','new.example.test','new.example.test','old','banner',73,'gam-rest:123456:x'),(1,'2026-12-17','new.example.test','new.example.test','new','banner',9,'gam-rest:234567:x')")
	check := func(mode string, n int64) {
		t.Helper()
		r := httptest.NewRequest("GET", "/?start=2026-12-17&end=2026-12-17&dimensions=url,account&summary=1"+mode, nil)
		rec := httptest.NewRecorder()
		a.reports(rec, r.WithContext(context.WithValue(ctx, userKey{}, user{ID: 1, Role: "admin"})))
		var out map[string]any
		if json.Unmarshal(rec.Body.Bytes(), &out) != nil || intMap(object(out["summary"]), "requests") != n {
			t.Fatal(rec.Body.String())
		}
	}
	check("&currentLinks=1", 9)
	check("", 82)
	_, items, err := a.currentBillingLinks(ctx, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC))
	if err != nil || len(items) != 4 {
		t.Fatal(items, err)
	}
	domains, err := a.billDomains("123456", "2026-12")
	if err != nil || len(domains) != 2 {
		t.Fatal(domains, err)
	}
	exec("UPDATE revenue_facts SET revenue=1 WHERE account='old'")
	check("&currentLinks=1", 82)
	if _, err = a.syncGamSiteRows(ctx, map[string]any{"network_code": "123456"}, []any{map[string]any{"name": "networks/123456/sites/11", "url": "new.example.test"}}); err != nil {
		t.Fatal(err)
	}
	if old, err = a.observedElsewhere(ctx, "123456"); err != nil || len(old) != 0 {
		t.Fatal(old, err)
	}
}

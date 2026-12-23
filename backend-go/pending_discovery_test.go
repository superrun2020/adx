package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPendingDiscoveryAndConditionalAssignment(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(9,'Test channel','test@example.test',90)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by) VALUES(3,'One','123456','cipher','active','test')",
		"INSERT INTO gam_domain_channel_assignments(root_domain,channel_id,effective_from,created_by) VALUES('example.test',9,'2020-01-01','test')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	discover := func() {
		t.Helper()
		tx, err := a.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err = storeGamDomains(context.Background(), tx, "123456", []string{"example.test", "news.example.test", "site.pages.dev"}); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	discover()
	if !a.exists("SELECT 1 FROM link_metadata WHERE channel_assigned=1 AND channel_id IS NULL AND domain='news.example.test'") || a.exists("SELECT 1 FROM link_metadata WHERE domain IN ('example.test','site.pages.dev')") {
		t.Fatal("unexpected pending catalog")
	}
	rules, err := a.gamDomainChannelAssignments("2026-12-04", 3)
	if err != nil || channelForGamDomainDate(rules, "2026-12-04", "news.example.test", 9) != 0 {
		t.Fatal("inherited channel while pending", err)
	}
	assign := func(want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"gamAccountId":3,"domain":"news.example.test","pendingOnly":true}`))
		r.SetPathValue("id", "9")
		r = r.WithContext(context.WithValue(r.Context(), userKey{}, user{Role: "admin", Email: "test"}))
		w := httptest.NewRecorder()
		if err := a.assignChannelLink(w, r); err != nil || w.Code != want {
			t.Fatalf("assignment: %d %v %s", w.Code, err, w.Body.String())
		}
	}
	assign(200)
	discover()
	assign(409)
	if !a.exists("SELECT 1 FROM link_metadata WHERE channel_id=9 AND channel_start_date IS NOT NULL AND domain='news.example.test'") {
		t.Fatal("assigned link lost")
	}
}

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCatalogCacheCoalescesRefreshAndDoesNotCacheErrors(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by) VALUES(1,'GAM','123456','cipher','active','test')"); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	handler := a.cachedCatalog(func(w http.ResponseWriter, r *http.Request) error {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		writeJSON(w, 200, map[string]any{"ok": true, "items": []string{"example.com"}})
		return nil
	})
	get := func(query string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/api/admin/gam-accounts/1/sites"+query, nil)
		r.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		if err := handler(w, r); err != nil {
			t.Error(err)
		}
		return w
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); get("") }()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("duplicate work: %d", calls.Load())
	}
	if w := get(""); w.Header().Get("Server-Timing") != "catalog-cache;desc=\"hit\";dur=0" {
		t.Fatal("cache miss")
	}
	get("?refresh=1")
	if calls.Load() != 2 {
		t.Fatal("manual refresh must fetch")
	}
	if _, err := a.db.Exec("UPDATE soap_accounts SET credential_ciphertext='new-cipher' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	get("")
	if calls.Load() != 3 {
		t.Fatal("credential changes must bypass old cache")
	}
	var failures int
	bad := a.cachedCatalog(func(w http.ResponseWriter, r *http.Request) error {
		failures++
		writeError(w, 502, "upstream_failed")
		return nil
	})
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("GET", "/api/admin/gam-accounts/1/sites?pageToken=bad", nil)
		r.SetPathValue("id", "1")
		if err := bad(httptest.NewRecorder(), r); err != nil {
			t.Fatal(err)
		}
	}
	if failures != 2 {
		t.Fatal("errors were cached")
	}
}

func TestWarmedSitesAreScopedAndInvalidated(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by) VALUES(1,'GAM','123456','cipher','active','test')"); err != nil {
		t.Fatal(err)
	}
	acct, _ := a.gamAccount(1)
	a.warmSitesPage(acct, "", map[string]any{"ok": true}, time.Now())
	n := 0
	h := a.cachedCatalog(func(w http.ResponseWriter, r *http.Request) error {
		n++
		writeJSON(w, 200, map[string]any{"ok": true})
		return nil
	})
	for _, id := range []int64{10, 1} {
		a.invalidateSites(id)
		r := httptest.NewRequest("GET", "/api/admin/gam-accounts/1/sites", nil)
		r.SetPathValue("id", "1")
		if err := h(httptest.NewRecorder(), r); err != nil {
			t.Fatal(err)
		}
		if (id == 10 && n != 0) || (id == 1 && n != 1) {
			t.Fatal(id, n)
		}
	}
}
func TestSiteDomainPickerOnlyIncludesSelectedNetwork(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO link_metadata(network_code,domain,updated_by) VALUES('123456','new.site.com','private'),('999999','other.site.com','hidden')"); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/?includeLinks=1", nil)
	w := httptest.NewRecorder()
	if err := a.sendSiteDomains(w, r, "123456", []string{"old.site.com"}); err != nil {
		t.Fatal(err)
	}
	var d struct {
		Items []string `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil || len(d.Items) != 2 || d.Items[1] != "new.site.com" {
		t.Fatal(w.Body.String(), err)
	}
}

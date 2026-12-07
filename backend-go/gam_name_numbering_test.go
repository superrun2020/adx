package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGamStrictUniqueNamesAndFailedRetry(t *testing.T) {
	a := testApp(t)
	_, err := a.db.Exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by) VALUES(1,'Test','123456','stub','active','test')")
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec("INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,1,datetime('now','+1 day'))", sha256Hex("test-session"))
	if err != nil {
		t.Fatal(err)
	}
	a.gamTokens[1] = &gamTokenEntry{cipher: "stub", token: "test-token", expires: time.Now().Add(time.Hour)}
	var mu sync.Mutex
	units := []map[string]any{{"name": "networks/123456/adUnits/10", "displayName": "Anchor", "adUnitCode": "anchor", "status": "ACTIVE"}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/v1/networks/123456":
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "networks/123456", "effectiveRootAdUnit": "networks/123456/adUnits/9"})
		case "/v1/networks/123456/sites/1":
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "networks/123456/sites/1", "url": "example.test"})
		case "/v1/networks/123456/adUnits":
			if r.Method == http.MethodPost {
				var unit map[string]any
				_ = json.NewDecoder(r.Body).Decode(&unit)
				for _, old := range units {
					if strings.EqualFold(fieldString(old, "displayName"), fieldString(unit, "displayName")) || strings.EqualFold(fieldString(old, "adUnitCode"), fieldString(unit, "adUnitCode")) {
						w.WriteHeader(400)
						_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Field is not unique. Please choose a unique value."}})
						return
					}
				}
				unit["name"] = "networks/123456/adUnits/" + strconv.Itoa(11+len(units))
				units = append(units, unit)
				_ = json.NewEncoder(w).Encode(unit)
				return
			}
			filter := r.URL.Query().Get("filter")
			field := "adUnitCode"
			if strings.HasPrefix(filter, "displayName") {
				field = "displayName"
			}
			var value string
			_ = json.Unmarshal([]byte(strings.SplitN(filter, " = ", 2)[1]), &value)
			items := []any{}
			for _, unit := range units {
				if strings.EqualFold(fieldString(unit, field), value) {
					items = append(items, unit)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"adUnits": items})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	a.gamClient, a.gamAPIBase = server.Client(), server.URL+"/v1/"
	_, err = a.db.Exec(`INSERT INTO gam_ad_unit_creations(gam_account_id,network_code,site_name,site_url,domain,parent_ad_unit,display_name,ad_unit_code,sizes_json,status,publish_error,created_by) VALUES(1,'123456','networks/123456/sites/1','example.test','news.example.test','networks/123456/adUnits/9','Anchor','anchor_2','["320x50"]','failed','gam_http_400: Field is not unique','test')`)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/admin/gam-ad-units/1/retry", nil)
	r.Header.Set("Authorization", "Bearer test-session")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("retry: %d %s", w.Code, w.Body.String())
	}
	if !a.exists("SELECT id FROM gam_ad_unit_creations WHERE id=1 AND status='created' AND display_name='Anchor(2)' AND ad_unit_code='anchor_2'") {
		t.Fatal("retry did not recover failed row")
	}
	input := map[string]any{"gamAccountId": 1, "siteName": "networks/123456/sites/1", "domain": "news.example.test", "name": "Anchor", "code": "anchor", "sizes": []any{"320x50"}}
	item, err := a.createGamDirect(r, input, "test", "", "test-token", "networks/123456/adUnits/9")
	if err != nil || item["displayName"] != "Anchor(3)" || item["adUnitCode"] != "anchor_3" {
		t.Fatalf("third create: %v %v", item, err)
	}
	if len(units) != 3 {
		t.Fatalf("unexpected remote count: %d", len(units))
	}
}

func TestNumberedGamNamesKeepDomain(t *testing.T) {
	for _, name := range []string{"home_anchor_bottom_01_news.example.com(2)", "home_anchor_bottom_01_news.example.com(10)", "home_anchor_bottom_01_news.example.com_3"} {
		if domainFromAdUnit(name) != "news.example.com" {
			t.Fatalf("lost domain for %s", name)
		}
	}
}

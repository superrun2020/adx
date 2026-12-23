package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewGamAccountSetupPersistsPagedDataAndPreservesManualPause(t *testing.T) {
	for _, mode := range []string{"with_delivery", "empty_network", "retry_failed_preview"} {
		t.Run(mode, func(t *testing.T) {
			empty, failReport := mode == "empty_network", mode == "retry_failed_preview"
			a := testApp(t)
			for _, q := range []string{
				"INSERT INTO upstream_accounts(id,account_key,name,share_percent,status) VALUES(1,'old','Existing',85,'active')",
				"INSERT INTO upstream_share_versions(upstream_account_id,share_percent,effective_from,created_by) VALUES(1,85,'1900-01-01','test'),(1,80,'2099-01-01','test')",
				"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,enabled,created_by) VALUES(7,'New','123456','cipher','untested',1,'test')",
			} {
				if _, err := a.db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			a.gamTokens[7] = &gamTokenEntry{cipher: "cipher", token: "token", expires: time.Now().Add(time.Hour)}
			var report map[string]any
			creates, sitePages, reportPages := 0, 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var value any
				switch r.URL.Path {
				case "/v1/networks/123456":
					value = map[string]any{"name": "networks/123456", "timeZone": "Asia/Singapore"}
				case "/v1/networks/123456/sites":
					sitePages++
					if r.URL.Query().Get("pageToken") == "" {
						value = map[string]any{"sites": []any{map[string]any{"name": "networks/123456/sites/1", "url": "new.example.com", "approvalStatus": "DRAFT"}}, "nextPageToken": "two"}
					} else {
						value = map[string]any{"sites": []any{map[string]any{"name": "networks/123456/sites/2", "url": "review.example.com", "approvalStatus": "DISAPPROVED"}}}
					}
				case "/v1/networks/123456/reports":
					creates++
					if err := json.NewDecoder(r.Body).Decode(&report); err != nil {
						t.Fatal(err)
					}
					report["name"] = "networks/123456/reports/11"
					value = report
				case "/v1/networks/123456/reports/11":
					if r.Method == "PATCH" {
						var p map[string]any
						json.NewDecoder(r.Body).Decode(&p)
						object(report["reportDefinition"])["dateRange"] = object(p["reportDefinition"])["dateRange"]
					}
					value = report
				case "/v1/networks/123456/reports/11:run":
					value = map[string]any{"name": "networks/123456/operations/reports/runs/1", "done": true, "response": map[string]any{"reportResult": "networks/123456/reports/11/results/22"}}
				case "/v1/networks/123456/reports/11/results/22:fetchRows":
					if failReport {
						w.WriteHeader(403)
						json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "temporary report permission failure"}})
						return
					}
					reportPages++
					fixed := object(object(object(report["reportDefinition"])["dateRange"])["fixed"])
					value = map[string]any{"dateRanges": []any{fixed}, "rows": []any{}}
					if !empty {
						day, _ := localGamDate("Asia/Singapore", 0)
						domain := "new.example.com"
						if r.URL.Query().Get("pageToken") != "" {
							domain = "second.new.example.com"
						} else {
							object(value)["nextPageToken"] = "two"
						}
						object(value)["rows"] = []any{map[string]any{"dimensionValues": []any{map[string]any{"stringValue": strings.ReplaceAll(day, "-", "")}, map[string]any{"intValue": "12"}, map[string]any{"stringValue": domain}, map[string]any{"stringValue": "US"}, map[string]any{"stringValue": "Banner"}, map[string]any{"stringValue": "42"}}, "metricValueGroups": []any{map[string]any{"primaryValues": []any{map[string]any{"intValue": "10"}, map[string]any{"intValue": "9"}, map[string]any{"intValue": "8"}, map[string]any{"intValue": "1"}, map[string]any{"doubleValue": 1.25}}}}}}
					}
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					w.WriteHeader(404)
					return
				}
				json.NewEncoder(w).Encode(value)
			}))
			defer srv.Close()
			a.gamClient, a.gamAPIBase = srv.Client(), srv.URL+"/v1/"
			req := httptest.NewRequest("POST", "/api/admin/gam-accounts/7/test", nil)
			req.SetPathValue("id", "7")
			req = req.WithContext(context.WithValue(req.Context(), userKey{}, user{ID: 1, Email: "admin@test", Role: "admin"}))
			w := httptest.NewRecorder()
			if err := a.testGamAccount(w, req); err != nil {
				t.Fatal(err)
			}
			if failReport {
				var failed map[string]any
				json.Unmarshal(w.Body.Bytes(), &failed)
				acct, _ := a.gamAccount(7)
				if object(failed["syncSetup"])["status"] != "failed" || intMap(acct, "rest_sync_enabled") != 0 || a.exists("SELECT 1 FROM revenue_facts") {
					t.Fatal("failed preview activated sync", w.Body.String())
				}
				failReport = false
				w = httptest.NewRecorder()
				if err := a.testGamAccount(w, req); err != nil {
					t.Fatal(err)
				}
				// Only the successful retry contributes persisted report pages.
				sitePages -= 2
			}
			var result map[string]any
			json.Unmarshal(w.Body.Bytes(), &result)
			if object(result["syncSetup"])["status"] != "ready" {
				t.Fatal(w.Body.String())
			}
			account, _ := a.gamAccount(7)
			if intMap(account, "rest_sync_enabled") != 1 || intMap(account, "rest_money_divisor") != 1 || creates != 1 || sitePages != 2 {
				t.Fatal(account, creates, sitePages)
			}
			for _, d := range []string{"new.example.com", "review.example.com"} {
				if !a.exists("SELECT 1 FROM link_metadata WHERE network_code='123456' AND domain=? AND channel_id IS NULL AND channel_assigned=1", d) {
					t.Fatal("site missing or assigned", d)
				}
			}
			if !a.exists("SELECT 1 FROM upstream_share_versions WHERE upstream_account_id=? AND effective_from='2099-01-01' AND share_percent=80", intMap(account, "rest_upstream_account_id")) {
				t.Fatal("scheduled share was not inherited")
			}
			if !empty {
				var revenue float64
				var count int
				a.db.QueryRow("SELECT COUNT(*),SUM(revenue) FROM revenue_facts WHERE account='123456'").Scan(&count, &revenue)
				if count != 2 || revenue != 2.5 || reportPages != 4 {
					t.Fatal(count, revenue, reportPages)
				}
				if !a.exists("SELECT 1 FROM link_metadata WHERE network_code='123456' AND domain='second.new.example.com' AND channel_id IS NULL AND channel_assigned=1") {
					t.Fatal("reported subdomain was missed")
				}
				totals, err := a.botReportTotalsAt(time.Now())
				if err != nil {
					t.Fatal(err)
				}
				if numberValue(totals["channelRevenue"]) != 0 || numberValue(totals["grossRevenue"]) != 0 || len(totals["accounts"].([]map[string]any)) != 0 {
					t.Fatal(totals)
				}
			} else if !a.exists("SELECT 1 FROM soap_sync_runs WHERE soap_account_id=7 AND status='success' AND rows_written=0") {
				t.Fatal("no verified empty sync")
			}
			if err := a.pauseGam(account, "test"); err != nil {
				t.Fatal(err)
			}
			again, err := a.setupNewGamSync(t.Context(), 7, "test")
			if err != nil {
				t.Fatal(err)
			}
			if again["status"] != "configured" || again["syncEnabled"] != false || creates != 1 {
				t.Fatal(again, creates)
			}
		})
	}
}

func TestDuplicateGamCreateNeverResetsWorkingConnection(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO soap_accounts(name,network_code,credential_ciphertext,status,rest_sync_enabled,rest_report_name,created_by) VALUES('Existing','123456','keep','active',1,'networks/123456/reports/11','test')"); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"Duplicate","networkCode":"123456","credentials":{"client_email":"fake@example.com","private_key":"test"}}`))
	r = r.WithContext(context.WithValue(r.Context(), userKey{}, user{ID: 1, Role: "admin"}))
	w := httptest.NewRecorder()
	if err := a.createGamAccount(w, r); err != nil {
		t.Fatal(err)
	}
	if w.Code != 409 || !a.exists("SELECT 1 FROM soap_accounts WHERE network_code='123456' AND credential_ciphertext='keep' AND status='active' AND rest_sync_enabled=1 AND rest_report_name='networks/123456/reports/11'") {
		t.Fatal(w.Code, w.Body.String())
	}
}

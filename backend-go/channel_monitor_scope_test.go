package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestChannelMonitoringRequiresCurrentExactAssignment(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(81,'A','a@scope.test',80),(82,'B','b@scope.test',80)",
		"INSERT INTO users(id,email,name,password_hash,role,channel_id,status) VALUES(181,'viewer@scope.test','A','fixture','channel',81,'active')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by,rest_channel_id) VALUES(1,'One','111','test','active','test',81),(2,'Two','222','test','active','test',81)",
		"INSERT INTO gam_domain_channel_assignments(root_domain,channel_id,effective_from,created_by) VALUES('root.test',81,'2020-01-01','test')",
		"INSERT INTO link_metadata(network_code,domain,channel_assigned,channel_id,channel_start_date,updated_by) VALUES('111','kept.root.test',1,81,NULL,'test'),('111','pending.root.test',1,NULL,NULL,'test'),('111','moved.root.test',1,82,NULL,'test'),('111','new.root.test',1,81,'2026-12-04','test'),('111','root.test',1,81,NULL,'test')",
		"INSERT INTO regression_runs(id,soap_account_id,cadence,period_start,period_end,baseline_start,baseline_end,status) VALUES(1,1,'day','2026-12-03','2026-12-03','2026-12-02','2026-12-02','success'),(2,2,'day','2026-12-03','2026-12-03','2026-12-02','2026-12-02','success')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, domain := range []string{"kept.root.test", "pending.root.test", "moved.root.test", "new.root.test", "root.test", "unlisted.root.test", "child.kept.root.test"} {
		for _, account := range []int{1, 2} {
			if _, err := a.db.Exec("INSERT INTO regression_events(run_id,soap_account_id,cadence,period_start,period_end,domain,old_revenue,new_revenue,old_requests,new_requests,old_impressions,new_impressions,old_clicks,new_clicks,alert_status) VALUES(?,?,'day','2026-12-03','2026-12-03',?,100,80,100,80,100,80,10,8,'sent')", account, account, domain); err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec("INSERT INTO coverage_alerts(soap_account_id,report_date,report_hour,domain,channel_id,baseline_requests,baseline_matched,current_requests,current_matched) VALUES(?,'2026-12-03',9,?,81,100,80,100,20)", account, domain); err != nil {
				t.Fatal(err)
			}
		}
	}
	u := user{Role: "channel", ChannelID: sql.NullInt64{Int64: 81, Valid: true}}
	for _, kind := range []string{"events", "coverage-events"} {
		for _, preview := range []bool{false, true} {
			r := httptest.NewRequest("GET", "/api/channel/regression/"+kind+"?alertsOnly=1&channelId=82", nil)
			r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
			w := httptest.NewRecorder()
			if preview {
				r.SetPathValue("id", "181")
				r.SetPathValue("path", "api/channel/regression/"+kind)
				a.channelPreview(w, r)
			} else if kind == "events" {
				a.channelRegressionEvents(w, r)
			} else {
				a.channelCoverageEvents(w, r)
			}
			var result struct {
				Items []struct {
					Domain      string
					NetworkCode string
				}
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || len(result.Items) != 1 || result.Items[0].Domain != "kept.root.test" || result.Items[0].NetworkCode != "111" {
				t.Fatalf("%s preview=%v status=%d body=%s err=%v", kind, preview, w.Code, w.Body.String(), err)
			}
		}
	}
	if _, err := a.db.Exec("UPDATE link_metadata SET channel_id=82 WHERE domain='kept.root.test'"); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/channel/regression/events", nil)
	r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
	a.channelRegressionEvents(w, r)
	var result struct{ Total int }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Total != 0 {
		t.Fatalf("transferred domain still visible: %s", w.Body.String())
	}
}

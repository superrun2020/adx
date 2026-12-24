package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegressionEventsDateFilterIncludesOverlappingWindow(t *testing.T) {
	t.Setenv("ADX_DB_PATH", filepath.Join(t.TempDir(), "adx.sqlite"))
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	for _, statement := range []string{
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by) VALUES(1,'GAM','123456','test','admin')",
		"INSERT INTO regression_runs(id,soap_account_id,cadence,period_start,period_end,baseline_start,baseline_end,status) VALUES(1,1,'week','2026-11-01','2026-11-07','2026-10-25','2026-10-31','success')",
		"INSERT INTO regression_events(run_id,soap_account_id,cadence,period_start,period_end,domain,old_revenue,new_revenue,old_requests,new_requests,old_impressions,new_impressions,old_clicks,new_clicks) VALUES(1,1,'week','2026-11-01','2026-11-07','example.com',100,80,1000,800,700,600,10,8)",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	check := func(date string, expected int) {
		w := httptest.NewRecorder()
		a.regressionEvents(w, httptest.NewRequest("GET", "/api/admin/regression/events?start="+date+"&end="+date, nil))
		var body struct {
			Total int `json:"total"`
			Items []struct {
				BaselineStart string `json:"baselineStart"`
			} `json:"items"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || body.Total != expected || len(body.Items) != expected {
			t.Fatalf("date=%s status=%d body=%s", date, w.Code, w.Body.String())
		}
		if expected > 0 && body.Items[0].BaselineStart != "2026-10-25" {
			t.Fatalf("missing comparison window: %s", w.Body.String())
		}
	}
	check("2026-11-02", 1)
	check("2026-11-08", 0)
}

func TestAdminRegressionChannelFilter(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(111,'Alpha','alpha@example.test',75),(222,'Beta','beta@example.test',75)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,rest_channel_id) VALUES(1,'GAM','123456','test','admin',222)",
		"INSERT INTO gam_channel_assignments(soap_account_id,channel_id,effective_from,created_by) VALUES(1,111,'2026-11-01','admin'),(1,222,'2026-11-09','admin')",
		"INSERT INTO gam_domain_channel_assignments(root_domain,channel_id,effective_from,created_by) VALUES('special.test',222,'2026-11-03','admin')",
		"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('123456','exact.special.test',111,1,'admin')",
		"INSERT INTO regression_runs(id,soap_account_id,cadence,period_start,period_end,baseline_start,baseline_end,status) VALUES(1,1,'week','2026-11-01','2026-11-07','2026-10-25','2026-10-31','success')",
		`INSERT INTO regression_events(run_id,soap_account_id,cadence,period_start,period_end,domain,old_revenue,new_revenue,old_requests,new_requests,old_impressions,new_impressions,old_clicks,new_clicks,alert_status)
		 VALUES(1,1,'week','2026-11-01','2026-11-07','base.test',100,80,100,80,100,80,10,8,'sent'),
		       (1,1,'week','2026-11-01','2026-11-07','news.special.test',100,80,100,80,100,80,10,8,'sent'),
		       (1,1,'week','2026-11-01','2026-11-07','exact.special.test',100,80,100,80,100,80,10,8,'sent')`,
		`INSERT INTO coverage_alerts(soap_account_id,report_date,report_hour,domain,channel_id,baseline_requests,baseline_matched,current_requests,current_matched)
		 VALUES(1,'2026-11-07',9,'base.test',222,100,80,100,35),(1,'2026-11-07',9,'other.test',111,100,80,100,35)`,
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	a.regressionEvents(w, httptest.NewRequest("GET", "/api/admin/regression/events?channelId=111&accountId=1&start=2026-11-04&end=2026-11-04&cadence=week&alertsOnly=1", nil))
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, `"total":2`) || !strings.Contains(body, "base.test") ||
		!strings.Contains(body, "exact.special.test") || strings.Contains(body, "news.special.test") {
		t.Fatalf("filtered regression events: %d %s", w.Code, body)
	}
	w = httptest.NewRecorder()
	a.coverageEvents(w, httptest.NewRequest("GET", "/api/admin/regression/coverage-events?channelId=222&accountId=1&domain=.test", nil))
	body = w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "base.test") || strings.Contains(body, "other.test") {
		t.Fatalf("filtered coverage events: %d %s", w.Code, body)
	}
	w = httptest.NewRecorder()
	a.coverageEvents(w, httptest.NewRequest("GET", "/api/admin/regression/coverage-events?channelId=-1", nil))
	if w.Code != 400 {
		t.Fatalf("invalid channel filter: %d %s", w.Code, w.Body)
	}
}

func TestRegressionWindowsAndThresholds(t *testing.T) {
	instant := time.Date(2026, 11, 4, 1, 30, 0, 0, time.UTC)
	day, err := regressionWindowAt("America/Los_Angeles", instant, "day")
	if err != nil || day.Start != "2026-11-03" || day.End != "2026-11-03" || day.BaselineStart != "" {
		t.Fatalf("day=%+v error=%v", day, err)
	}
	three, err := regressionWindowAt("Asia/Tokyo", instant, "three_days")
	if err != nil || three.Start != "2026-11-01" || three.End != "2026-11-03" || three.BaselineStart != "2026-10-29" || three.BaselineEnd != "2026-10-31" {
		t.Fatalf("three=%+v error=%v", three, err)
	}
	month, err := regressionWindowAt("Asia/Tokyo", instant, "month")
	if err != nil || month.Start != "2026-10-05" || month.End != "2026-11-03" || month.BaselineStart != "2026-09-05" || month.BaselineEnd != "2026-10-04" {
		t.Fatalf("month=%+v error=%v", month, err)
	}
	c := regressionConfig{MinRevenue: 50, MinDropPercent: 2}
	if !alertQualified(regressionMeasure{Revenue: 100}, regressionMeasure{Revenue: 98}, c) ||
		alertQualified(regressionMeasure{Revenue: 50}, regressionMeasure{Revenue: 30}, c) ||
		alertQualified(regressionMeasure{Revenue: 100}, regressionMeasure{Revenue: 98.01}, c) {
		t.Fatal("threshold must require both conditions")
	}
}

func TestRegressionDispatchUsesPacificClockAndCompletedNetworkDay(t *testing.T) {
	beforeWinter := time.Date(2026, 11, 19, 8, 59, 0, 0, time.UTC)
	winter := beforeWinter.Add(time.Minute)
	summer := time.Date(2026, 7, 1, 8, 0, 0, 0, time.UTC)
	if regressionDispatchDue(beforeWinter) || !regressionDispatchDue(winter) || !regressionDispatchDue(summer) || regressionDispatchDue(winter.Add(time.Hour)) {
		t.Fatal("Pacific 01:00-02:00 must follow US daylight saving time")
	}
	if !regressionWindowReadyToSend("Asia/Singapore", regressionWindow{End: "2026-11-18"}, winter) ||
		regressionWindowReadyToSend("Asia/Singapore", regressionWindow{End: "2026-11-19"}, winter) ||
		regressionWindowReadyToSend("Asia/Singapore", regressionWindow{End: "2026-11-18"}, beforeWinter) {
		t.Fatal("only complete GAM publisher dates may be notified in the Pacific dispatch window")
	}
}

func TestRegressionPendingAlertRecoversBeforePacificDispatch(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email) VALUES(1,'Test','test@example.test')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,rest_report_name,rest_money_divisor,rest_upstream_account_id,rest_channel_id,rest_network_timezone) VALUES(1,'GAM','123','test','admin','networks/123/reports/1',1,1,1,'Asia/Singapore')",
		"INSERT INTO upstream_accounts(id,account_key,name,soap_account_id) VALUES(1,'upstream','Upstream',1)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file,revenue) VALUES(1,'2026-11-18','example.com','upstream','gam-rest:123:test',100)",
		"INSERT INTO regression_runs(id,soap_account_id,cadence,period_start,period_end,status) VALUES(1,1,'day','2026-11-18','2026-11-18','success')",
		"INSERT INTO regression_events(id,run_id,soap_account_id,cadence,period_start,period_end,domain,old_revenue,new_revenue,old_requests,new_requests,old_impressions,new_impressions,old_clicks,new_clicks,alert_status,drop_start_date) VALUES(1,1,1,'day','2026-11-18','2026-11-18','example.com',100,70,0,0,0,0,0,0,'pending','2026-11-18')",
		"UPDATE regression_settings SET feishu_enabled=1,webhook_ciphertext='configured' WHERE id=1",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	a.retryRegressionAlertsAt(context.Background(), account, due.Add(-time.Minute))
	if !a.exists("SELECT id FROM regression_events WHERE id=1 AND alert_status='pending'") {
		t.Fatal("alert must remain queued before Pacific 01:00")
	}
	a.retryRegressionAlertsAt(context.Background(), account, due)
	if !a.exists("SELECT id FROM regression_events WHERE id=1 AND alert_status='not_triggered' AND new_revenue=100 AND drop_start_date IS NULL AND send_attempts=0") {
		t.Fatal("recovered revenue must cancel the queued alert without sending")
	}
}

func TestRegressionCycleWaitsForFullLocalPeriods(t *testing.T) {
	instant := time.Date(2026, 11, 13, 1, 30, 0, 0, time.UTC)
	three, ready, err := regressionCycleWindowAt("Asia/Shanghai", instant, "three_days", "2026-11-11")
	if err != nil || ready || three.Start != "2026-11-12" || three.End != "2026-11-14" || three.BaselineStart != "2026-11-09" || three.BaselineEnd != "2026-11-11" {
		t.Fatalf("incomplete three-day period: window=%+v ready=%v error=%v", three, ready, err)
	}
	three, ready, err = regressionCycleWindowAt("Asia/Shanghai", time.Date(2026, 11, 15, 0, 30, 0, 0, time.UTC), "three_days", "2026-11-11")
	if err != nil || !ready {
		t.Fatalf("completed three-day period: window=%+v ready=%v error=%v", three, ready, err)
	}
	next, ready, err := regressionCycleWindowAt("Asia/Shanghai", time.Date(2026, 11, 16, 0, 30, 0, 0, time.UTC), "three_days", three.End)
	if err != nil || ready || next.Start != "2026-11-15" || next.End != "2026-11-17" {
		t.Fatalf("next three-day period: window=%+v ready=%v error=%v", next, ready, err)
	}
	la, ready, err := regressionCycleWindowAt("America/Los_Angeles", time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC), "week", "2026-11-08")
	if err != nil || ready || la.Start != "2026-11-09" || la.End != "2026-11-15" || la.BaselineStart != "2026-11-02" || la.BaselineEnd != "2026-11-08" {
		t.Fatalf("incomplete Los Angeles week: window=%+v ready=%v error=%v", la, ready, err)
	}
	_, ready, err = regressionCycleWindowAt("America/Los_Angeles", time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC), "week", "2026-11-08")
	if err != nil || !ready {
		t.Fatalf("completed Los Angeles week: ready=%v error=%v", ready, err)
	}
}

func TestCompletedRegressionCycleDoesNotRunAgain(t *testing.T) {
	t.Setenv("ADX_DB_PATH", filepath.Join(t.TempDir(), "adx.sqlite"))
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	if _, err := a.db.Exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by) VALUES(1,'GAM','123456','test','admin')"); err != nil {
		t.Fatal(err)
	}
	window := regressionWindow{Cadence: "three_days", Start: "2026-11-09", End: "2026-11-11"}
	if !a.regressionDue(1, window) {
		t.Fatal("new completed period should run")
	}
	if _, err := a.db.Exec("INSERT INTO regression_runs(soap_account_id,cadence,period_start,period_end,status,finished_at) VALUES(1,'three_days','2026-11-09','2026-11-11','success','2026-11-11 12:00:00')"); err != nil {
		t.Fatal(err)
	}
	if a.regressionDue(1, window) {
		t.Fatal("successful period must not run again even after its interval")
	}
	window.Start, window.End = "2026-11-12", "2026-11-14"
	if !a.regressionDue(1, window) {
		t.Fatal("next complete period should run")
	}
}

func TestRegressionPauseExclusionKeepsOtherRevenueDrops(t *testing.T) {
	t.Setenv("ADX_DB_PATH", filepath.Join(t.TempDir(), "adx.sqlite"))
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email) VALUES(1,'channel','channel@example.test')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,rest_report_name,rest_money_divisor,rest_network_timezone,rest_channel_id,rest_upstream_account_id) VALUES(1,'GAM A','123456','test','admin','networks/123456/reports/1',1,'Asia/Shanghai',1,1)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,rest_report_name,rest_money_divisor,rest_network_timezone,rest_channel_id,rest_upstream_account_id) VALUES(2,'GAM B','654321','test','admin','networks/654321/reports/1',1,'America/Los_Angeles',1,2)",
		"INSERT INTO upstream_accounts(id,account_key,name,soap_account_id) VALUES(1,'upstream-a','A',1)",
		"INSERT INTO upstream_accounts(id,account_key,name,soap_account_id) VALUES(2,'upstream-b','B',2)",
		"INSERT INTO audit_logs(actor_email,action,target_type,target_id,detail,created_at) VALUES('admin','gam.ad_unit_archive','gam_ad_unit','123456','{\"names\":[\"networks/123456/adUnits/11\"]}','2026-11-05 02:00:00')",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,ad_unit_id,source_file,revenue) VALUES(1,'2026-11-01','pause.example','upstream-a','11','gam-rest:123456:test',60),(1,'2026-11-01','pause.example','upstream-a','12','gam-rest:123456:test',100),(1,'2026-11-04','pause.example','upstream-a','12','gam-rest:123456:test',100)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,ad_unit_id,source_file,revenue) VALUES(1,'2026-11-01','mixed.example','upstream-a','11','gam-rest:123456:test',50),(1,'2026-11-01','mixed.example','upstream-a','12','gam-rest:123456:test',100),(1,'2026-11-04','mixed.example','upstream-a','12','gam-rest:123456:test',70)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,ad_unit_id,source_file,revenue) VALUES(1,'2026-11-01','other.example','upstream-b','11','gam-rest:654321:test',80)",
		"UPDATE regression_settings SET feishu_enabled=1,webhook_ciphertext='configured' WHERE id=1",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	window := regressionWindow{Cadence: "three_days", Start: "2026-11-04", End: "2026-11-06", BaselineStart: "2026-11-01", BaselineEnd: "2026-11-03"}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	paused, err := a.pausedAdUnitRevenue(context.Background(), account, window)
	if err != nil || paused["pause.example"].Before != 60 || paused["mixed.example"].Before != 50 || paused["other.example"].Before != 0 {
		t.Fatalf("paused=%+v error=%v", paused, err)
	}
	old := map[string]regressionMeasure{"pause.example": {Revenue: 160}, "mixed.example": {Revenue: 150}}
	newer := map[string]regressionMeasure{"pause.example": {Revenue: 100}, "mixed.example": {Revenue: 70}}
	alerts, err := a.saveRegressionRun(context.Background(), account, window, "success", "", old, newer)
	if err != nil || len(alerts) != 1 || alerts[0].Domain != "mixed.example" || !alerts[0].PauseExcluded || alerts[0].Old.Revenue != 100 || alerts[0].New.Revenue != 70 {
		t.Fatalf("alerts=%+v error=%v", alerts, err)
	}
	if !a.exists("SELECT id FROM regression_events WHERE domain='pause.example' AND alert_status='paused_suppressed'") {
		t.Fatal("pure ad-unit pause should not alert")
	}
	if _, err := a.db.Exec("UPDATE regression_events SET alert_status='sent' WHERE domain='mixed.example' AND alert_status='pending'"); err != nil {
		t.Fatal(err)
	}
	var runID int64
	if err := a.db.QueryRow("SELECT MAX(id) FROM regression_runs").Scan(&runID); err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec("INSERT INTO regression_events(run_id,soap_account_id,cadence,period_start,period_end,domain,old_revenue,new_revenue,old_requests,new_requests,old_impressions,new_impressions,old_clicks,new_clicks,alert_status) VALUES(?,?,?,?,?,?,160,100,0,0,0,0,0,0,'failed')", runID, 1, window.Cadence, window.Start, window.End, "pause.example")
	if err != nil {
		t.Fatal(err)
	}
	a.retryRegressionAlertsAt(context.Background(), account, time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC))
	if !a.exists("SELECT id FROM regression_events WHERE domain='pause.example' AND alert_old_revenue=100 AND alert_status='paused_suppressed'") {
		t.Fatal("old failed alert must be rechecked before sending")
	}
	other, err := a.gamAccount(2)
	if err != nil {
		t.Fatal(err)
	}
	otherPaused, err := a.pausedAdUnitRevenue(context.Background(), other, window)
	if err != nil || len(otherPaused) != 0 {
		t.Fatalf("another account must not inherit pause: %+v error=%v", otherPaused, err)
	}
	_, err = a.db.Exec("INSERT INTO audit_logs(actor_email,action,target_type,target_id,detail,created_at) VALUES('admin','gam.ad_unit_activate','gam_ad_unit','123456','{\"names\":[\"networks/123456/adUnits/11\"]}','2026-11-06 02:00:00')")
	if err != nil {
		t.Fatal(err)
	}
	paused, err = a.pausedAdUnitRevenue(context.Background(), account, window)
	if err != nil || len(paused) != 0 {
		t.Fatalf("reactivated unit must not stay excluded: %+v error=%v", paused, err)
	}
}

func TestRegressionAlertMessageIdentifiesSourceAndTime(t *testing.T) {
	account := map[string]any{"name": "GAM Test", "network_code": "123456"}
	window := regressionWindow{Cadence: "day", Start: "2026-11-09", End: "2026-11-09"}
	alert := regressionAlert{Domain: "news.example.com", DropStartDate: "2026-11-09", DetectedAtUTC: "2026-11-09 08:29:00", Old: regressionMeasure{Revenue: 100, Requests: 100, Impressions: 80, Clicks: 10}, New: regressionMeasure{Revenue: 90, Requests: 95, Impressions: 85, Clicks: 10}}
	message := regressionAlertMessage(account, "赵飞", "Asia/Shanghai", "2026-11-09 16:30", window, "单日快照", []regressionAlert{alert})
	expected := strings.Join([]string{
		"【AdX 收入回退】", "账号：GAM Test（123456）", "域名：news.example.com", "渠道：赵飞",
		"数据日：2026-11-09", "回退：$100.00 → $90.00，减少 $10.00（10.00%）", "发现：2026-11-09 16:29（Asia/Shanghai）",
	}, "\n")
	if message != expected {
		t.Fatalf("unexpected alert message:\n%s", message)
	}
	second := alert
	second.Domain = "finance.example.com"
	grouped := regressionAlertMessage(account, "赵飞", "Asia/Shanghai", "2026-11-09 16:30", window, "单日快照", []regressionAlert{alert, second})
	if strings.Count(grouped, "渠道：赵飞") != 2 || !strings.Contains(grouped, "域名：finance.example.com\n渠道：赵飞") {
		t.Fatalf("each domain must show its channel: %s", grouped)
	}
	alert.DropStartDate = ""
	unknown := regressionAlertMessage(account, "赵飞", "Asia/Shanghai", "2026-11-09 16:30", window, "单日快照", []regressionAlert{alert})
	if !strings.Contains(unknown, "数据日：2026-11-09") || strings.Contains(unknown, "已确认下修日") {
		t.Fatalf("day alert should show only the data date: %s", unknown)
	}
	multi := regressionWindow{Cadence: "three_days", Start: "2026-11-07", End: "2026-11-09", BaselineStart: "2026-11-04", BaselineEnd: "2026-11-06"}
	alert.PauseExcluded = true
	multiText := regressionAlertMessage(account, "赵飞", "Asia/Singapore", "2026-11-10 00:43", multi, "近 3 天", []regressionAlert{alert})
	for _, part := range []string{"区间：2026-11-07 至 2026-11-09（对比 2026-11-04 至 2026-11-06）", "回退：$100.00 → $90.00，减少 $10.00（10.00%），已排除停投广告", "发现：2026-11-09 16:29（Asia/Singapore）"} {
		if !strings.Contains(multiText, part) {
			t.Fatalf("multi-day alert missing %q: %s", part, multiText)
		}
	}
}

func TestRegressionTestMessageIsClearlySyntheticAndLabelsEveryChannel(t *testing.T) {
	message := regressionTestMessage(time.Date(2026, 11, 18, 8, 30, 0, 0, time.UTC))
	if !strings.HasPrefix(message, "【手动测试｜以下均为示例数据，不代表真实告警】\n") {
		t.Fatalf("test alert is not visibly labeled: %s", message)
	}
	if strings.Count(message, "渠道：示例渠道") != 3 ||
		!strings.Contains(message, "域名：news.example.com\n渠道：示例渠道") ||
		!strings.Contains(message, "域名：finance.example.com\n渠道：示例渠道") ||
		!strings.Contains(message, "【AdX 覆盖率下降】") {
		t.Fatalf("test domains must each show their channel: %s", message)
	}
}

func TestRegressionSnapshotAndNotificationDedup(t *testing.T) {
	t.Setenv("ADX_DB_PATH", filepath.Join(t.TempDir(), "adx.sqlite"))
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	_, err = a.db.Exec("INSERT INTO soap_accounts(name,network_code,credential_ciphertext,created_by) VALUES('GAM','123456','test','admin')")
	if err != nil {
		t.Fatal(err)
	}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	w := regressionWindow{Cadence: "day", Start: "2026-11-04", End: "2026-11-04"}
	baseline := map[string]regressionMeasure{"example.com": {Revenue: 100, Requests: 1000, Impressions: 800, Clicks: 10}}
	alerts, err := a.saveRegressionRun(context.Background(), account, w, "success", "", nil, baseline)
	if err != nil || len(alerts) != 0 {
		t.Fatalf("baseline alerts=%v error=%v", alerts, err)
	}
	previous, err := a.previousDailySnapshot(1, w)
	if err != nil || previous["example.com"].Revenue != 100 {
		t.Fatalf("snapshot=%v error=%v", previous, err)
	}
	decreased := map[string]regressionMeasure{"example.com": {Revenue: 97, Requests: 950, Impressions: 750, Clicks: 9}}
	alerts, err = a.saveRegressionRun(context.Background(), account, w, "success", "", previous, decreased)
	if err != nil || len(alerts) != 0 {
		t.Fatalf("disabled alerts=%v error=%v", alerts, err)
	}
	if !a.exists("SELECT id FROM regression_events WHERE alert_status='disabled' AND old_revenue=100 AND new_revenue=97") {
		t.Fatal("missing comparison")
	}
	cipher, err := a.encryptCredential(map[string]any{"url": "https://open.feishu.cn/open-apis/bot/v2/hook/test", "secret": ""})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec("UPDATE regression_settings SET feishu_enabled=1,webhook_ciphertext=? WHERE id=1", cipher)
	if err != nil {
		t.Fatal(err)
	}
	alerts, err = a.saveRegressionRun(context.Background(), account, w, "success", "", previous, decreased)
	if err != nil || len(alerts) != 1 {
		t.Fatalf("qualified alerts=%v error=%v", alerts, err)
	}
	pendingID := alerts[0].ID
	alerts, err = a.saveRegressionRun(context.Background(), account, w, "success", "", previous, decreased)
	if err != nil || len(alerts) != 0 {
		t.Fatalf("pending dedup alerts=%v error=%v", alerts, err)
	}
	_, err = a.db.Exec("UPDATE regression_events SET alert_status='sent' WHERE id=?", pendingID)
	if err != nil {
		t.Fatal(err)
	}
	alerts, err = a.saveRegressionRun(context.Background(), account, w, "success", "", previous, decreased)
	if err != nil || len(alerts) != 0 || !a.exists("SELECT id FROM regression_events WHERE alert_status='duplicate'") {
		t.Fatalf("duplicate alerts=%v error=%v", alerts, err)
	}
	otherDay := regressionWindow{Cadence: "day", Start: "2026-11-05", End: "2026-11-05", Interval: 15 * time.Minute}
	if !a.regressionDue(1, otherDay) {
		t.Fatal("a new date must get its own first snapshot")
	}
}

func TestRegressionRequiresClosedDatesFromGAM(t *testing.T) {
	t.Setenv("ADX_DB_PATH", filepath.Join(t.TempDir(), "adx.sqlite"))
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	for _, statement := range []string{
		"INSERT INTO channels(name,email) VALUES('channel','channel@example.test')",
		"INSERT INTO soap_accounts(name,network_code,credential_ciphertext,created_by,rest_report_name,rest_channel_id,rest_upstream_account_id,rest_money_divisor,rest_network_timezone) VALUES('GAM','123456','test','admin','networks/123456/reports/1',1,1,1,'Asia/Singapore')",
		"INSERT INTO upstream_accounts(account_key,name,soap_account_id) VALUES('upstream','upstream',1)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file) VALUES(1,'2026-11-02','example.com','upstream','gam-rest:123456:test')",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file) VALUES(1,'2026-11-03','example.com','upstream','gam-rest:123456:test')",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file) VALUES(1,'2026-11-04','example.com','upstream','manual-import')",
		"INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,started_at) VALUES(1,'2026-11-02','2026-11-04','success','2026-11-03 15:59:59'),(1,'2026-11-02','2026-11-04','failed','2026-11-04 16:00:00'),(1,'2026-11-04','2026-11-04','success','2026-11-04 16:00:00')",
	} {
		if _, err = a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	missing, err := a.regressionMissingDays(context.Background(), account, "2026-11-02", "2026-11-04")
	if err != nil || strings.Join(missing, ",") != "2026-11-03,2026-11-04" {
		t.Fatalf("missing days=%v error=%v", missing, err)
	}
	_, err = a.db.Exec("UPDATE revenue_facts SET source_file='gam-rest:123456:test' WHERE report_date='2026-11-04'")
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec("INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,started_at) VALUES(1,'2026-11-03','2026-11-03','success','2026-11-03 16:00:00')")
	if err != nil {
		t.Fatal(err)
	}
	missing, err = a.regressionMissingDays(context.Background(), account, "2026-11-02", "2026-11-04")
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing days=%v error=%v", missing, err)
	}
}

func TestRegressionRetryCooldown(t *testing.T) {
	t.Setenv("ADX_DB_PATH", filepath.Join(t.TempDir(), "adx.sqlite"))
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	if _, err = a.db.Exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by) VALUES(1,'GAM','123456','test','admin')"); err != nil {
		t.Fatal(err)
	}
	window := regressionWindow{Cadence: "week", Start: "2026-11-25", End: "2026-12-01", Interval: 7 * 24 * time.Hour}
	for _, test := range []struct {
		status, detail string
		elapsed        time.Duration
		due            bool
	}{
		{"failed", "rest_report_too_large", time.Minute, true},
		{"failed", "GAM 单日补拉 2026-11-27: rest_report_too_large", time.Minute, false},
		{"skipped", "missing date", 59 * time.Minute, false},
		{"skipped", "missing date", 61 * time.Minute, true},
		{"success", "", 12 * time.Hour, false},
	} {
		if _, err = a.db.Exec("INSERT INTO regression_runs(soap_account_id,cadence,period_start,period_end,status,detail,finished_at) VALUES(1,?,?,?,?,?,?)", window.Cadence, window.Start, window.End, test.status, test.detail, time.Now().UTC().Add(-test.elapsed).Format(time.DateTime)); err != nil {
			t.Fatal(err)
		}
		if due := a.regressionDue(1, window); due != test.due {
			t.Errorf("status=%s detail=%q elapsed=%v due=%t, want %t", test.status, test.detail, test.elapsed, due, test.due)
		}
	}
}

func TestRegressionStartDateNeedsPreviousSameDaySnapshot(t *testing.T) {
	t.Setenv("ADX_DB_PATH", filepath.Join(t.TempDir(), "adx.sqlite"))
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	for _, statement := range []string{
		"INSERT INTO channels(name,email) VALUES('channel','channel@example.test')",
		"INSERT INTO soap_accounts(name,network_code,credential_ciphertext,created_by,rest_report_name,rest_channel_id,rest_upstream_account_id,rest_money_divisor) VALUES('GAM','123456','test','admin','networks/123456/reports/1',1,1,1)",
		"INSERT INTO upstream_accounts(account_key,name,soap_account_id) VALUES('upstream','upstream',1)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file,revenue) VALUES(1,'2026-11-02','example.com','upstream','gam-rest:123456:test',30)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file,revenue) VALUES(1,'2026-11-03','example.com','upstream','gam-rest:123456:test',30)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file,revenue) VALUES(1,'2026-11-04','example.com','upstream','gam-rest:123456:test',30)",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	window := regressionWindow{Cadence: "three_days", Start: "2026-11-02", End: "2026-11-04"}
	old := map[string]regressionMeasure{"example.com": {Revenue: 100}}
	first := map[string]regressionMeasure{"example.com": {Revenue: 90}}
	if _, err := a.saveRegressionRun(context.Background(), account, window, "success", "", old, first); err != nil {
		t.Fatal(err)
	}
	var firstDate sql.NullString
	if err := a.db.QueryRow("SELECT drop_start_date FROM regression_events ORDER BY id DESC LIMIT 1").Scan(&firstDate); err != nil || firstDate.Valid {
		t.Fatalf("first date=%v error=%v", firstDate, err)
	}
	var priorRunCutoff int64
	if err := a.db.QueryRow("SELECT MAX(id) FROM regression_runs").Scan(&priorRunCutoff); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("UPDATE revenue_facts SET revenue=25 WHERE report_date='2026-11-03'"); err != nil {
		t.Fatal(err)
	}
	dayWindow := regressionWindow{Cadence: "day", Start: "2026-11-03", End: "2026-11-03"}
	if _, err := a.saveRegressionRun(context.Background(), account, dayWindow, "success", "", map[string]regressionMeasure{"example.com": {Revenue: 30}}, map[string]regressionMeasure{"example.com": {Revenue: 25}}, priorRunCutoff); err != nil {
		t.Fatal(err)
	}
	second := map[string]regressionMeasure{"example.com": {Revenue: 85}}
	if _, err := a.saveRegressionRun(context.Background(), account, window, "success", "", old, second, priorRunCutoff); err != nil {
		t.Fatal(err)
	}
	var secondDate sql.NullString
	if err := a.db.QueryRow("SELECT drop_start_date FROM regression_events ORDER BY id DESC LIMIT 1").Scan(&secondDate); err != nil || !secondDate.Valid || secondDate.String != "2026-11-03" {
		t.Fatalf("second date=%v error=%v", secondDate, err)
	}
}
func TestRegressionSuppressesAlertsForTransferredAccount(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email) VALUES(1,'Old','old@example.test'),(2,'New','new@example.test')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,rest_report_name,rest_money_divisor,rest_upstream_account_id,rest_channel_id,rest_network_timezone) VALUES(1,'GAM','123456','test','admin','networks/123456/reports/1',1,1,2,'Asia/Shanghai')",
		"INSERT INTO upstream_accounts(id,account_key,name,soap_account_id) VALUES(1,'upstream','Upstream',1)",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,account,source_file,revenue) VALUES(1,'2026-11-15','example.com','upstream','gam-rest:123456:test',80)",
		"INSERT INTO gam_channel_assignments(soap_account_id,channel_id,effective_from,created_by) VALUES(1,1,'1900-01-01','test'),(1,2,'2026-11-16','test')",
		"INSERT INTO regression_runs(id,soap_account_id,cadence,period_start,period_end,status) VALUES(1,1,'day','2026-11-15','2026-11-15','success')",
		"INSERT INTO regression_events(id,run_id,soap_account_id,cadence,period_start,period_end,domain,old_revenue,new_revenue,old_requests,new_requests,old_impressions,new_impressions,old_clicks,new_clicks,alert_status) VALUES(1,1,1,'day','2026-11-15','2026-11-15','example.com',100,80,0,0,0,0,0,0,'failed')",
		"UPDATE regression_settings SET feishu_enabled=1,webhook_ciphertext='configured' WHERE id=1",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	a.retryRegressionAlertsAt(context.Background(), account, time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC))
	var status, detail string
	var attempts int
	if err := a.db.QueryRow("SELECT alert_status,alert_error,send_attempts FROM regression_events WHERE id=1").Scan(&status, &detail, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "ownership_suppressed" || detail != "账号已转归其他渠道" || attempts != 0 {
		t.Fatalf("status=%s detail=%s attempts=%d", status, detail, attempts)
	}
}

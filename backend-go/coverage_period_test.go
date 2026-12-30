package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCoverageCycleWindowsAreClosedAndNonOverlapping(t *testing.T) {
	now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	for cadence, days := range map[string]int{"day": 1, "three_days": 3, "week": 7, "month": 30} {
		w, due, err := coverageWindowAt("Asia/Singapore", now, cadence, "", "")
		if err != nil || !due || w.End != "2026-12-06" {
			t.Fatalf("%s: %+v %v", cadence, w, err)
		}
		end, _ := time.Parse(time.DateOnly, w.End)
		if w.Start != end.AddDate(0, 0, 1-days).Format(time.DateOnly) || w.BaselineEnd != end.AddDate(0, 0, -days).Format(time.DateOnly) || w.BaselineStart != end.AddDate(0, 0, 1-2*days).Format(time.DateOnly) {
			t.Fatal(w)
		}
		next, ready, err := coverageWindowAt("Asia/Singapore", now, cadence, w.End, "success")
		if err != nil || ready || next.Start != end.AddDate(0, 0, 1).Format(time.DateOnly) || next.End != end.AddDate(0, 0, days).Format(time.DateOnly) {
			t.Fatal(next, ready, err)
		}
		retry, ready, err := coverageWindowAt("Asia/Singapore", now, cadence, w.End, "failed")
		if err != nil || !ready || retry != w {
			t.Fatal(retry, ready, err)
		}
		_, ready, err = coverageWindowAt("Asia/Singapore", now.AddDate(0, 0, days), cadence, w.End, "success")
		if err != nil || !ready {
			t.Fatal("next cycle not ready", cadence, err)
		}
	}
}

func TestCoveragePeriodsRequireCompleteDataAndPersistEachCadence(t *testing.T) {
	for _, cadence := range []string{"day", "three_days", "week", "month"} {
		t.Run(cadence, func(t *testing.T) {
			a := testApp(t)
			for _, q := range []string{
				"INSERT INTO channels(id,name,email) VALUES(1,'Channel','channel@period.test')",
				"INSERT INTO upstream_accounts(id,account_key,name,status,soap_account_id) VALUES(1,'acct','Upstream','active',1)",
				"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_network_timezone,rest_channel_id,rest_upstream_account_id,rest_report_name,rest_money_divisor) VALUES(1,'GAM','123','test','test','active','Asia/Singapore',1,1,'networks/123/reports/1',1)",
				"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('123','news.period.test',1,1,'test')",
				"INSERT INTO coverage_alerts(soap_account_id,report_date,report_hour,domain,channel_id,baseline_requests,baseline_matched,current_requests,current_matched,status) VALUES(1,'2026-12-06',11,'news.period.test',1,100,99,100,10,'failed')",
			} {
				if _, err := a.db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
			window, _, _ := coverageWindowAt("Asia/Singapore", now, cadence, "", "")
			date, _ := time.Parse(time.DateOnly, window.BaselineStart)
			for day := date; day.Format(time.DateOnly) <= window.End; day = day.AddDate(0, 0, 1) {
				match := 990
				if day.Format(time.DateOnly) >= window.Start {
					match = 200
				}
				for _, hour := range []int{0, 23} {
					if _, err := a.db.Exec("INSERT INTO revenue_facts(channel_id,report_date,hour,domain,account,ad_unit,ad_unit_id,requests,matched_requests,source_file) VALUES(1,?,?,'news.period.test','acct','unit','100',1000,?,'gam-rest:123:test')", day.Format(time.DateOnly), hour, match); err != nil {
						t.Fatal(err)
					}
				}
			}
			cipher, err := a.encryptCredential(map[string]any{"url": "https://open.feishu.cn/open-apis/bot/v2/hook/test"})
			if err != nil {
				t.Fatal(err)
			}
			config := regressionConfig{CoverageEnabled: true, Ciphertext: cipher, MinCoverageDropPoints: 30, MinCoverageRequests: 100}
			account, _ := a.gamAccount(1)
			sends := 0
			sender := func(_ context.Context, _, _, message string) error {
				sends++
				if strings.Contains(message, "同小时") || !strings.Contains(message, "99.00% → 20.00%") || !strings.Contains(message, window.BaselineStart) || !strings.Contains(message, window.Start) {
					t.Fatal(message)
				}
				return nil
			}
			if err := a.runCoveragePeriod(context.Background(), account, config, cadence, now, sender); err != nil {
				t.Fatal(err)
			}
			if sends != 0 {
				t.Fatal("incomplete dates were notified")
			}
			if _, err := a.db.Exec("INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,started_at) VALUES(1,?,?,'success','2026-12-07 01:00:00')", window.BaselineStart, window.End); err != nil {
				t.Fatal(err)
			}
			for _, instant := range []time.Time{now.Add(16 * time.Minute), now.Add(32 * time.Minute)} {
				if err := a.runCoveragePeriod(context.Background(), account, config, cadence, instant, sender); err != nil {
					t.Fatal(err)
				}
			}
			if sends != 1 || !a.exists("SELECT 1 FROM coverage_period_alerts WHERE cadence=? AND status='sent' AND attempts=1", cadence) {
				t.Fatal("incorrect delivery count", sends)
			}
			if !a.exists("SELECT 1 FROM coverage_alerts WHERE status='failed' AND attempts=0") {
				t.Fatal("legacy hourly alert was retried")
			}
		})
	}
}

func TestCoverageDailyRatioUsesAllHoursAndRequestWeights(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email) VALUES(1,'One','one@weighted.test')",
		"INSERT INTO upstream_accounts(id,account_key,name,status,soap_account_id) VALUES(1,'acct','Upstream','active',1)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_network_timezone,rest_channel_id,rest_upstream_account_id,rest_report_name,rest_money_divisor) VALUES(1,'GAM','123','test','test','active','Asia/Singapore',1,1,'networks/123/reports/1',1)",
		"INSERT INTO revenue_facts(channel_id,report_date,hour,domain,account,ad_unit,ad_unit_id,requests,matched_requests,source_file) VALUES(1,'2026-12-05',0,'news.weighted.test','acct','unit','100',10000,9900,'gam-rest:123:test'),(1,'2026-12-06',0,'news.weighted.test','acct','unit','100',10000,8000,'gam-rest:123:test'),(1,'2026-12-06',11,'news.weighted.test','acct','unit','100',100,0,'gam-rest:123:test')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)
	w, _, _ := coverageWindowAt("Asia/Singapore", now, "day", "", "")
	account, _ := a.gamAccount(1)
	pairs, err := a.coveragePeriodPairs(context.Background(), account, w, now)
	if err != nil {
		t.Fatal(err)
	}
	pair := pairs["news.weighted.test"]
	if pair.After.Requests != 10100 || pair.After.Matched != 8000 || coverageQualified(pair, regressionConfig{MinCoverageRequests: 100, MinCoverageDropPoints: 1}) {
		t.Fatal(pair)
	}
}

func TestRealtimeCoverageAlertsWhenRequestsAreHighAndMatchRateIsLow(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email) VALUES(1,'Rinser','rinser@low-match.test')",
		"INSERT INTO upstream_accounts(id,account_key,name,status,soap_account_id) VALUES(1,'acct','Upstream','active',1)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_network_timezone,rest_channel_id,rest_upstream_account_id,rest_report_name,rest_money_divisor) VALUES(1,'GAM','123','test','test','active','Asia/Singapore',1,1,'networks/123/reports/1',1)",
		"INSERT INTO gam_domain_channel_assignments(root_domain,channel_id,effective_from,created_by) VALUES('low-match.test',1,'1900-01-01','test')",
		"INSERT INTO revenue_facts(channel_id,report_date,hour,domain,account,ad_unit,ad_unit_id,requests,matched_requests,source_file) VALUES(1,'2026-12-24',10,'low-match.test','acct','unit','100',1000,120,'gam-rest:123:test')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	cipher, err := a.encryptCredential(map[string]any{"url": "https://open.feishu.cn/open-apis/bot/v2/hook/test"})
	if err != nil {
		t.Fatal(err)
	}
	config := regressionConfig{CoverageEnabled: true, Ciphertext: cipher, MinCoverageRequests: 100}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	sends := 0
	sender := func(_ context.Context, _, _, message string) error {
		sends++
		if !strings.Contains(message, "【AdX 匹配率异常】") || !strings.Contains(message, "请求 1000，匹配 120，匹配率 12.00%") {
			t.Fatalf("unexpected message: %s", message)
		}
		return nil
	}
	if err := a.runRealtimeZeroMatchAlerts(context.Background(), account, config, time.Date(2026, 12, 24, 4, 0, 0, 0, time.UTC), sender); err != nil {
		t.Fatal(err)
	}
	if sends != 1 || !a.exists("SELECT 1 FROM coverage_alerts WHERE domain='low-match.test' AND status='sent' AND current_requests=1000 AND current_matched=120") {
		t.Fatalf("sends=%d", sends)
	}
}

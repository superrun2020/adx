package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCoverageUnitWindowsUseRequestedIntervals(t *testing.T) {
	now := time.Date(2026, 12, 22, 8, 35, 0, 0, time.UTC)
	for cadence, hours := range map[string]int{"two_hours": 2, "six_hours": 6, "twelve_hours": 12, "day": 24, "three_days": 72, "week": 168} {
		window, err := coverageUnitWindowAt("UTC", now, cadence)
		if err != nil || window.End.Sub(window.Start) != time.Duration(hours-1)*time.Hour || window.Start.Sub(window.BaselineEnd) != time.Hour {
			t.Fatalf("cadence=%s window=%+v error=%v", cadence, window, err)
		}
	}
}

func TestCoverageUnitMessageListsChannelAndUnitUnderDomain(t *testing.T) {
	window, err := coverageUnitWindowAt("UTC", time.Date(2026, 12, 22, 8, 35, 0, 0, time.UTC), "six_hours")
	if err != nil {
		t.Fatal(err)
	}
	message := coverageUnitAlertMessage(map[string]any{"name": "GAM", "network_code": "123"}, "Rinser", "UTC", window, []coverageUnitNotice{{Domain: "news.example.test", AdUnitID: "456", AdUnit: "home_banner_01", Before: coverageCount{Requests: 1000, Matched: 800}, After: coverageCount{Requests: 1000, Matched: 300}}}, time.Now())
	for _, expected := range []string{"渠道：Rinser", "子域名：news.example.test", "广告单元：home_banner_01（ID 456）", "6小时"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("message missing %q: %s", expected, message)
		}
	}
}

func TestUnitCoverageFirstAttemptAndFilterEndDate(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email) VALUES(1,'Channel','channel@period.test')",
		"INSERT INTO upstream_accounts(id,account_key,name,status,soap_account_id) VALUES(1,'acct','Upstream','active',1)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_network_timezone,rest_channel_id,rest_upstream_account_id,rest_report_name,rest_money_divisor) VALUES(1,'GAM','123','test','test','active','Asia/Singapore',1,1,'networks/123/reports/1',1)",
		"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('123','news.period.test',1,1,'test')",
		"INSERT INTO revenue_facts(channel_id,report_date,hour,domain,account,ad_unit,ad_unit_id,requests,matched_requests,source_file) VALUES(1,'2026-12-07',8,'news.period.test','acct','banner','100',100,84,'gam-rest:123:test'),(1,'2026-12-07',10,'news.period.test','acct','banner','100',100,69,'gam-rest:123:test')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	cipher, err := a.encryptCredential(map[string]any{"url": "https://open.feishu.cn/open-apis/bot/v2/hook/test"})
	if err != nil {
		t.Fatal(err)
	}
	account, err := a.gamAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	config := regressionConfig{CoverageEnabled: true, Ciphertext: cipher, MinCoverageDropPoints: 15, MinCoverageRequests: 100}
	now := time.Date(2026, 12, 7, 4, 45, 0, 0, time.UTC)
	sends := 0
	for i := 0; i < 2; i++ {
		err = a.runAdUnitCoverageCadence(context.Background(), account, config, "two_hours", now, func(_ context.Context, _, _, msg string) error { sends++; return nil })
		if err != nil || sends != 1 {
			t.Fatalf("iteration %d sent %d: %v", i, sends, err)
		}
	}
	w := httptest.NewRecorder()
	a.listCoverageEvents(w, httptest.NewRequest("GET", "/?start=2026-12-07&end=2026-12-07", nil), 0)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "news.period.test") {
		t.Fatal(w.Code, w.Body.String())
	}
}

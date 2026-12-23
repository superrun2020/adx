package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestBotReportUsesRealRestRevenueAndSendsOnce(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_sync_enabled,rest_network_timezone,rest_channel_id) VALUES(1,'Shanghai GAM','123','test','admin','active',1,'Asia/Shanghai',1)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_sync_enabled,rest_network_timezone,rest_channel_id) VALUES(2,'Kiritimati GAM','456','test','admin','active',1,'Pacific/Kiritimati',1)",
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','channel@example.test',50)",
		"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('123','news.example.test',1,1,'test'),('456','news.example.test',1,1,'test')",
		"INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,finished_at) VALUES(1,'2026-11-10','2026-11-10','success','2026-11-10 15:40:00'),(2,'2026-11-11','2026-11-11','success','2026-11-10 15:40:00')",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,50,'1900-01-01','test')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent,status) VALUES(1,'acct','Account',80,'active')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent,status) VALUES(2,'acct-two','Account Two',70,'active')",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,revenue,source_file) VALUES(1,'2026-11-10','https://news.example.test','news.example.test','acct','unit','1',100,'gam-rest:123:2026-11-10')",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,revenue,source_file) VALUES(1,'2026-11-11','https://news.example.test','news.example.test','acct-two','unit','3',50,'gam-rest:456:2026-11-11')",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,revenue,source_file) VALUES(1,'2026-11-10','https://news.example.test','news.example.test','acct','legacy','2',50,'manual-import')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	cipher, err := a.encryptCredential(map[string]any{"url": "https://open.feishu.cn/open-apis/bot/v2/hook/test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("UPDATE bot_report_settings SET enabled=1,webhook_ciphertext=? WHERE id=1", cipher); err != nil {
		t.Fatal(err)
	}
	before := time.Date(2026, 11, 10, 15, 44, 0, 0, time.UTC)
	now := before.Add(time.Minute)
	totals, err := a.botReportTotalsAt(now)
	if err != nil {
		t.Fatal(err)
	}
	preview := botReportPreview("2026-11-10", totals)
	if preview["revenue"] != float64(150) || preview["upstreamSettlement"] != float64(115) ||
		preview["upstreamSharePercent"] != 115.0/150*100 ||
		preview["channelRevenue"] != float64(57.5) || preview["profit"] != float64(57.5) || preview["rows"] != float64(2) {
		t.Fatalf("preview=%+v", preview)
	}
	accounts := preview["accounts"].([]map[string]any)
	if accounts[0]["date"] != "2026-11-10" || accounts[1]["date"] != "2026-11-11" {
		t.Fatalf("account dates=%+v", accounts)
	}
	if accounts[0]["channelName"] != "Test" {
		t.Fatalf("channel=%+v", accounts[0])
	}
	if accounts[0]["upstreamSharePercent"] != float64(80) || accounts[1]["upstreamSharePercent"] != float64(70) {
		t.Fatalf("account upstream shares=%+v", accounts)
	}
	if date, due := botReportDate(before); due || date != "" {
		t.Fatalf("before schedule: %s %v", date, due)
	}
	var sends int
	sender := func(_ context.Context, webhook, secret, text string) error {
		sends++
		if webhook != "https://open.feishu.cn/open-apis/bot/v2/hook/test" || secret != "" ||
			!strings.Contains(text, "流水（GAM REST 原始收入）：$150.00") ||
			!strings.Contains(text, "上游应结算：$115.00\n上游结算比例（按流水加权）：76.67%\n平台留存（上游应结算 − 渠道结算）：$57.50\n渠道结算：$57.50") ||
			!strings.Contains(text, "账号：Shanghai GAM（Network 123）\n渠道：Test\n数据日：2026-11-10（Asia/Shanghai）\n流水：$100.00\n上游结算比例：80.00%\n上游应结算：$80.00\n平台留存：$40.00\n渠道结算：$40.00") ||
			!strings.Contains(text, "账号：Kiritimati GAM（Network 456）\n渠道：Test\n数据日：2026-11-11（Pacific/Kiritimati）\n流水：$50.00\n上游结算比例：70.00%\n上游应结算：$35.00") ||
			!strings.Contains(text, "2026-11-11（Pacific/Kiritimati）") ||
			strings.Contains(text, "已同步明细：") || strings.Contains(text, "匹配率：") || strings.Contains(text, "点击率：") {
			t.Errorf("unexpected report content: %s", text)
		}
		return nil
	}
	for _, instant := range []time.Time{before, now, now.Add(time.Minute), now.Add(20 * time.Minute), now.Add(30 * time.Minute)} {
		if err := a.runBotReportAt(context.Background(), instant, sender); err != nil {
			t.Fatal(err)
		}
	}
	if sends != 1 {
		t.Fatalf("sent %d times, want once", sends)
	}
	var status string
	if err := a.db.QueryRow("SELECT status FROM bot_report_deliveries WHERE report_date='2026-11-10'").Scan(&status); err != nil || status != "sent" {
		t.Fatalf("delivery status=%s error=%v", status, err)
	}
}

func TestBotReportNamesEachActualDomainChannel(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Zhao','zhao@example.test',70),(2,'Rinser','rinser@example.test',70)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_sync_enabled,rest_network_timezone,rest_channel_id) VALUES(1,'GAM','123','test','admin','active',1,'Asia/Shanghai',2)",
		"INSERT INTO link_metadata(network_code,domain,channel_assigned,channel_id,updated_by) VALUES('123','news.youxiglobal.xyz',1,1,'test'),('123','news.other.test',1,2,'test')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent,status) VALUES(1,'acct','Account',100,'active')",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,revenue,source_file) VALUES(1,'2026-11-18','https://news.youxiglobal.xyz','news.youxiglobal.xyz','acct','unit','1',10,'gam-rest:123:today'),(2,'2026-11-18','https://news.other.test','news.other.test','acct','unit','2',20,'gam-rest:123:today')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 11, 18, 14, 0, 0, 0, time.UTC)
	totals, err := a.botReportTotalsAt(now)
	if err != nil {
		t.Fatal(err)
	}
	accounts := totals["accounts"].([]map[string]any)
	if len(accounts) != 2 || accounts[0]["channelName"] != "Zhao" || accounts[1]["channelName"] != "Rinser" {
		t.Fatalf("channel split=%+v", accounts)
	}
}

func TestBotReportLabelsUnassignedAccountsAndDoesNotPresentMissingDataAsZero(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent,status,internal_only) VALUES(5,'Pending allocation','pending@example.test',0,'sync_only',1)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_report_name,rest_sync_enabled,rest_network_timezone,rest_channel_id) VALUES(3,'publisher@example.test','789','test','admin','active','networks/789/reports/1',1,'Asia/Singapore',5)",
		"INSERT INTO gam_channel_assignments(soap_account_id,channel_id,effective_from,created_by) VALUES(3,5,'1900-01-01','test')",
		"INSERT INTO soap_sync_runs(soap_account_id,channel_id,window_start,window_end,status,started_at,finished_at) VALUES(3,5,'2026-12-16','2026-12-16','success','2026-12-16 11:59:00','2026-12-16 12:00:00')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	totals, err := a.botReportTotalsAt(now)
	if err != nil {
		t.Fatal(err)
	}
	accounts := totals["accounts"].([]map[string]any)
	if len(accounts) != 0 || botReportMessage("2026-12-16", now, totals) != "" {
		t.Fatal(totals)
	}
}

func TestBotReportRetriesRecordedFailureAfterMorningWindow(t *testing.T) {
	a := testApp(t)
	cipher, err := a.encryptCredential(map[string]any{"url": "https://open.feishu.cn/open-apis/bot/v2/hook/test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("UPDATE bot_report_settings SET enabled=1,webhook_ciphertext=? WHERE id=1", cipher); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("INSERT INTO bot_report_deliveries(report_date,status,attempts,last_attempt_at,error) VALUES('2026-11-25','failed',25,'2026-11-25 21:45:00','database error')"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','report@example.test',50)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_sync_enabled,rest_network_timezone,rest_channel_id) VALUES(1,'GAM','123','test','admin','active',1,'Asia/Shanghai',1)",
		"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('123','a.example.test',1,1,'test')",
		"INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,finished_at) VALUES(1,'2026-11-25','2026-11-25','success','2026-11-25 15:40:00')",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,revenue,source_file) VALUES(1,'2026-11-25','https://a.example.test','a.example.test','acct','unit','1',10,'gam-rest:123:today')",
	} {
		if _, err = a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 11, 26, 2, 0, 0, 0, time.UTC)
	sends := 0
	send := func(_ context.Context, _, _, message string) error {
		sends++
		if !strings.Contains(message, "汇报批次：2026-11-25") {
			t.Fatalf("catch-up used the wrong reporting date: %s", message)
		}
		return nil
	}
	for i := 0; i < 2; i++ {
		if err := a.runBotReportAt(context.Background(), now, send); err != nil {
			t.Fatal(err)
		}
	}
	if sends != 1 {
		t.Fatalf("catch-up sent %d messages, expected one", sends)
	}
	var status string
	if err := a.db.QueryRow("SELECT status FROM bot_report_deliveries WHERE report_date='2026-11-25'").Scan(&status); err != nil || status != "sent" {
		t.Fatalf("catch-up status %s, error %v", status, err)
	}
}

func TestAssignedReportAndPendingDashboard(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent,status,internal_only) VALUES(1,'Test','t@a.com',80,'active',0),(5,'Pending allocation','p@a.com',0,'sync_only',1)",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,80,'1900-01-01','test')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_sync_enabled,rest_network_timezone,rest_channel_id) VALUES(1,'GAM','123','test','admin','active',1,'Asia/Shanghai',5)",
		"INSERT INTO link_metadata(network_code,domain,channel_assigned,channel_id,channel_start_date,updated_by) VALUES('123','a.example.com',1,1,NULL,'test'),('123','b.example.com',1,NULL,NULL,'test'),('123','c.example.com',1,1,'2026-12-18','test'),('123','d.example.com',1,1,NULL,'test'),('123','e.example.com',1,1,NULL,'test'),('123','example.com',1,1,NULL,'test')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for i, d := range []string{"a.example.com", "b.example.com", "c.example.com", "d.example.com", "e.example.com", "example.com", "f.example.com"} {
		if _, err := a.db.Exec("INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,ad_unit_id,revenue,requests,source_file) VALUES(5,'2026-12-17',?,?,'acct','unit','1',?,?,'gam-rest:123:today')", d, d, []int{100, 10, 20, 0, 0, 15, 25}[i], []int{1, 1, 1, 0, 2, 1, 1}[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.refreshDashboardRestDaily(0, "", ""); err != nil {
		t.Fatal(err)
	}
	t1, err := a.botReportTotalsAt(botReportScheduledInstant("2026-12-17"))
	if err != nil {
		t.Fatal(err)
	}
	rows := t1["accounts"].([]map[string]any)
	if len(rows) != 1 || intMap(rows[0], "linkCount") != 2 || numberValue(t1["grossRevenue"]) != 100 || numberValue(t1["channelRevenue"]) != 80 {
		t.Fatal(t1)
	}
}

func TestBotNoAccountFallbackOrStaleDelivery(t *testing.T) {
	a := testApp(t)
	for _, s := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','one@example.test',80)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_sync_enabled,rest_network_timezone,rest_channel_id,channel_locked_to_account) VALUES(1,'GAM','123','x','admin','active',1,'Asia/Shanghai',1,1)",
		"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,updated_by) VALUES('123','ok.example.test',1,1,'test'),('456','wrong.example.test',1,1,'test')",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-12-17','ok.example.test','ok.example.test','acct','Default',10,'gam-rest:123:x'),(1,'2026-12-17','wrong.example.test','wrong.example.test','acct','banner',99,'gam-rest:123:x')",
		"INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,finished_at) VALUES(1,'2026-12-17','2026-12-17','success','2026-12-17 14:40:00')",
	} {
		if _, err := a.db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	scheduled := botReportScheduledInstant("2026-12-17")
	if a.checkBotReportImports(context.Background(), scheduled) == nil {
		t.Fatal("stale import accepted")
	}
	if _, err := a.db.Exec("UPDATE soap_sync_runs SET finished_at='2026-12-17 15:40:00'"); err != nil {
		t.Fatal(err)
	}
	if err := a.checkBotReportImports(context.Background(), scheduled); err != nil {
		t.Fatal(err)
	}
	got, err := a.botReportTotalsAt(scheduled)
	if err != nil || numberValue(got["grossRevenue"]) != 10 || numberValue(got["channelRevenue"]) != 0 {
		t.Fatal(got, err)
	}
}

package main

import (
	"testing"
	"time"
)

func TestCurrentBillingLinksIncludesNewSitesAndRespectsAssignmentDate(t *testing.T) {
	a := testApp(t)
	for _, query := range []string{
		"INSERT INTO channels(id,name,email) VALUES(1,'Channel One','one@example.test')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_channel_id,rest_sync_enabled,rest_network_timezone) VALUES(1,'First GAM','123','fixture','test','active',1,1,'Asia/Shanghai'),(2,'Second GAM','456','fixture','test','active',1,1,'Asia/Shanghai')",
		"INSERT INTO link_metadata(network_code,domain,channel_id,channel_assigned,channel_start_date,updated_by) VALUES('123','news.example.test',1,1,'2026-12-17','test'),('123','new.example.test',NULL,1,NULL,'test'),('456','news.example.test',1,1,NULL,'test')",
		"INSERT INTO adx_gam_report_domains(network_code,domain) VALUES('123','news.example.test'),('123','report-only.example.test')",
		"INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,source_file) VALUES(1,'2026-12-16','news.example.test','news.example.test','first','banner',20,'gam-rest:123:2026-12-16'),(1,'2026-12-17','report-only.example.test','report-only.example.test','first','banner',30,'gam-rest:123:2026-12-17')",
	} {
		if _, err := a.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 17, 7, 0, 0, 0, time.UTC)
	month, rows, err := a.currentBillingLinks(t.Context(), now)
	if err != nil || month != "2026-12" || len(rows) != 4 {
		t.Fatalf("month=%s links=%+v err=%v", month, rows, err)
	}
	want := map[string]string{
		"123:news.example.test": "no_revenue", "123:new.example.test": "unassigned",
		"123:report-only.example.test": "awaiting_billing", "456:news.example.test": "no_revenue",
	}
	for _, row := range rows {
		key := row.NetworkCode + ":" + row.Domain
		if row.Status != want[key] || (row.ChannelName == "") != (row.Status == "unassigned") {
			t.Fatalf("unexpected link: %+v", row)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatalf("missing links: %+v", want)
	}
}

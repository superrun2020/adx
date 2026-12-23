package main

import (
	"testing"
	"time"
)

func TestSyncHealthSeparatesNoRowsFromFailureAndStaleData(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent,status,internal_only) VALUES(5,'Pending allocation','pending-gam@internal.invalid',0,'sync_only',1)",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status,rest_report_name,rest_sync_enabled,rest_network_timezone,rest_channel_id) VALUES(3,'New','789','cipher','test','active','networks/789/reports/1',1,'Asia/Singapore',5)",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	check := func(want string) {
		account, err := firstMap(a.db, "SELECT id,status,rest_report_name,rest_last_preview_at,rest_sync_enabled FROM soap_accounts WHERE id=3")
		if err != nil {
			t.Fatal(err)
		}
		state, err := a.gamDailySyncHealth(account, "2026-12-16", now, 0)
		if err != nil || state["status"] != want {
			t.Fatal(want, state, err)
		}
	}
	for _, tc := range []struct{ status, finished, want string }{
		{"", "", "pending"},
		{"success", "2026-12-16 11:59:59", "empty"},
		{"failed", "2026-12-16 12:00:00", "failed"},
		{"running", "", "syncing"},
		{"success", "2026-12-16 10:00:00", "stale"},
	} {
		if tc.status != "" {
			if _, err := a.db.Exec("INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,started_at,finished_at) VALUES(3,'2026-12-16','2026-12-16',?,'2026-12-16 11:59:00',?)", tc.status, tc.finished); err != nil {
				t.Fatal(err)
			}
		}
		check(tc.want)
	}
	if _, err := a.db.Exec("UPDATE soap_accounts SET rest_sync_enabled=0,rest_last_preview_at='2026-12-16 12:00:00' WHERE id=3"); err != nil {
		t.Fatal(err)
	}
	check("paused")
}

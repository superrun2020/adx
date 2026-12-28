package main

import (
	"context"
	"testing"
	"time"
)

func TestRevenueRollRetriesDoNotStarveOtherCheckpoints(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	today, err := localGamDateAt("Asia/Singapore", time.Date(2026, 12, 31, 16, 1, 0, 0, time.UTC), 0)
	if err != nil || today != "2027-01-01" {
		t.Fatal(today, err)
	}
	if _, err := a.db.Exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'GAM','123','test','test','active')"); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		got, err := a.nextRevenueRoll(ctx, 1, today)
		if err != nil || got != want {
			t.Fatalf("got date %q err %v, want %q", got, err, want)
		}
	}
	mark := func(date string, commit bool) {
		t.Helper()
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err = markRevenueRoll(ctx, tx, 1, today, map[string]bool{date: true, today: true}); err != nil {
			t.Fatal(err)
		}
		if commit {
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}
	check("2026-12-31")
	mark("2026-12-31", false)
	check("2026-12-31")
	for _, date := range []string{"2026-12-31", "2026-12-29"} {
		check(date)
		if _, err := a.db.Exec("INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status) VALUES(1,?,?,'failed')", date, date); err != nil {
			t.Fatal(err)
		}
	}
	for _, date := range []string{"2026-12-25", "2026-12-17", "2026-12-31", "2026-12-29"} {
		check(date)
		mark(date, true)
	}
	check("")
	if a.exists("SELECT 1 FROM revenue_roll_days WHERE stat_date=?", today) {
		t.Fatal("T+0 marked")
	}
}

func TestScheduledGamPullHonorsCancellationWhileBusy(t *testing.T) {
	a := testApp(t)
	a.lockGam(1)
	defer a.unlockGam(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.scheduledGamPull(ctx, map[string]any{"id": 1}, ""); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestRestNumbersRejectMissingMetricsAndKeepCorrections(t *testing.T) {
	for _, value := range []any{nil, "", " ", false, true, "NaN", "Inf", "1e500"} {
		if _, err := restNumber(map[string]any{"doubleValue": value}); err == nil {
			t.Fatalf("accepted %v", value)
		}
		if _, err := restInteger(map[string]any{"intValue": value}); err == nil {
			t.Fatalf("accepted %v", value)
		}
	}
	for _, value := range []float64{0, -1, 1.25} {
		if got, err := restNumber(map[string]any{"doubleValue": value}); err != nil || got != value {
			t.Fatal(got, err)
		}
	}
}

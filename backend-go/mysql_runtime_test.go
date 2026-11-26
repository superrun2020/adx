//go:build adxmysql

package main

import (
	"context"
	"math"
	"os"
	"testing"
	"time"
)

func TestMySQLBotReportTotals(t *testing.T) {
	if os.Getenv("ADX_MYSQL_VERIFY") != "true" {
		t.Skip("requires isolated migration database")
	}
	db, err := openPlatformDatabase("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &app{db: db}
	totals, err := a.botReportTotalsAt(botReportScheduledInstant("2026-11-25"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var count int64
	var revenue float64
	for _, account := range totals["accounts"].([]map[string]any) {
		date := importString(account["date"])
		network := importString(account["networkCode"])
		key := date + ":" + network
		if seen[key] {
			continue
		}
		seen[key] = true
		var rows int64
		var amount float64
		if err := db.QueryRow("SELECT COUNT(*),COALESCE(SUM(revenue),0) FROM revenue_facts WHERE report_date=? AND source_file LIKE ?", date, "gam-rest:"+network+":%").Scan(&rows, &amount); err != nil {
			t.Fatal(err)
		}
		count += rows
		revenue += amount
	}
	if numberValue(totals["rows"]) != float64(count) || math.Abs(numberValue(totals["grossRevenue"])-revenue) > 0.000001 {
		t.Fatalf("report differs from raw GAM facts")
	}
	t.Logf("verified accounts=%d fact_rows=%d", len(seen), count)
}

// Run against an isolated imported database with both worker types disabled.
func TestMySQLRuntime(t *testing.T) {
	if os.Getenv("ADX_MYSQL_VERIFY") != "true" {
		t.Skip("requires isolated migration database")
	}
	db, err := openPlatformDatabase("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx := context.Background()
	if err = lockUnitDays(ctx, tx); err != nil {
		t.Fatal(err)
	}
	var uid, channel int64
	if err = tx.QueryRow("SELECT id FROM users ORDER BY id LIMIT 1").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow("SELECT id FROM channels ORDER BY id LIMIT 1").Scan(&channel); err != nil {
		t.Fatal(err)
	}
	codeSQL := "INSERT INTO channel_contract_email_codes(user_id,email,contract_hash,code_hash,expires_at,sent_at,attempts,consumed_at) VALUES(?,?,?,?,?,?,0,NULL)" + contractCodeConflictSQL()
	if _, err = tx.Exec("DELETE FROM channel_contract_email_codes WHERE user_id=?", uid); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	args := []any{uid, "test@example.invalid", "contract", "old", now.Add(time.Hour).Format(time.RFC3339Nano), now.Add(-2 * time.Minute).Format(time.RFC3339Nano)}
	if _, err = tx.Exec(codeSQL, args...); err != nil {
		t.Fatal(err)
	}
	args[3] = "new"
	args[5] = now.Format(time.RFC3339Nano)
	if _, err = tx.Exec(codeSQL, args...); err != nil {
		t.Fatal(err)
	}
	args[3] = "blocked"
	result, err := tx.Exec(codeSQL, args...)
	if err != nil {
		t.Fatal(err)
	}
	changed, _ := result.RowsAffected()
	if changed != 0 {
		t.Fatal("email resend cooldown was bypassed")
	}
	var actual string
	if err = tx.QueryRow("SELECT code_hash FROM channel_contract_email_codes WHERE user_id=?", uid).Scan(&actual); err != nil || actual != "new" {
		t.Fatalf("code changed during cooldown %v", err)
	}
	insert := "INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(?,?,?,?)" + onConflictUpdate("channel_id,effective_from", "share_percent=excluded.share_percent,created_by=excluded.created_by")
	for _, rate := range []int{70, 90} {
		if _, err = tx.Exec(insert, channel, rate, "2099-01-01", "verification"); err != nil {
			t.Fatal(err)
		}
	}
	var share int
	if err = tx.QueryRow("SELECT share_percent FROM channel_share_versions WHERE channel_id=? AND effective_from='2099-01-01'", channel).Scan(&share); err != nil || share != 90 {
		t.Fatalf("upsert failed %v", err)
	}
	if err = refreshUnitDays(ctx, tx, "2026-11-22", "2026-11-22"); err != nil {
		t.Fatal(err)
	}
	var base, rollup float64
	if err = tx.QueryRow("SELECT COALESCE(SUM(revenue),0) FROM revenue_facts WHERE report_date='2026-11-22'").Scan(&base); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow("SELECT COALESCE(SUM(revenue),0) FROM adx_unit_daily WHERE report_date='2026-11-22'").Scan(&rollup); err != nil {
		t.Fatal(err)
	}
	if difference := base - rollup; difference > 0.000001 || difference < -0.000001 {
		t.Fatalf("rollup differs by %f", difference)
	}
}

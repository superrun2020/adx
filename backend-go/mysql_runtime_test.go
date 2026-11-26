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

func TestMySQLReportCacheCancellation(t *testing.T) {
	if os.Getenv("ADX_MYSQL_VERIFY") != "true" {
		t.Skip("requires isolated migration database")
	}
	db, err := openPlatformDatabase("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cache, err := newResponseCache(db)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cache.lookup(ctx, "canceled")
	_, version := cache.lookup(context.Background(), "live")
	if version == "" {
		t.Fatal("canceled request broke cache version reads")
	}
	cache.save(context.Background(), version, "live", []byte("verified"), nil)
	entry, _ := cache.lookup(context.Background(), "live")
	if entry == nil || string(entry.body) != "verified" {
		t.Fatal("cache failed to recover after canceled request")
	}
}

func TestMySQLReportCacheLockIsolation(t *testing.T) {
	if os.Getenv("ADX_MYSQL_VERIFY") != "true" {
		t.Skip("requires isolated migration database")
	}
	db, err := openPlatformDatabase("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	writer, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	if err = lockUnitDays(context.Background(), writer); err != nil {
		t.Fatal(err)
	}
	config, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer config.Rollback()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var before, after int64
	if err = config.QueryRowContext(ctx, cacheVersionQuery).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err = config.ExecContext(ctx, "UPDATE channels SET name=name WHERE id=(SELECT id FROM (SELECT MIN(id) id FROM channels) chosen)"); err != nil {
		t.Fatalf("configuration trigger blocked on fact-write lock: %v", err)
	}
	if err = config.QueryRowContext(ctx, cacheVersionQuery).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after <= before {
		t.Fatal("configuration change did not invalidate report cache")
	}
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
	var rawCount, factCount int64
	if err = tx.QueryRow("SELECT COUNT(*) FROM revenue_facts WHERE report_date='2026-11-22'").Scan(&rawCount); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow("SELECT COALESCE(SUM(revenue),0),COALESCE(SUM(factRows),0) FROM adx_report_daily WHERE report_date='2026-11-22'").Scan(&rollup, &factCount); err != nil {
		t.Fatal(err)
	}
	if rawCount != factCount || math.Abs(base-rollup) > 0.000001 {
		t.Fatal("report summary changed raw money or fact count")
	}
}

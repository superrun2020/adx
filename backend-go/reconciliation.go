package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"
)

type revenuePull struct {
	origin, file, date, start, end, account string
	run, channel                            int64
}

const snapshotFields = "pull_batch_id,pull_date,stat_date,site_domain,account_id,channel_id,source_kind,raw_revenue,upstream_payable,channel_settlement,requests,matched_requests,impressions,clicks"
const dailyKey = "stat_date,site_domain,account_id,channel_id,source_kind"

// Called under the fact writer lock. The batch, journal, alert and current
// pointers commit with the source rows or all roll back together.
func recordRevenuePull(ctx context.Context, tx *sql.Tx, p revenuePull) error {
	result, err := tx.ExecContext(ctx, "INSERT INTO revenue_pull_batches(origin,run_id,pull_date,source_file) VALUES(?,?,?,?)", p.origin, p.run, p.date, p.file)
	if err != nil {
		return err
	}
	batch, err := result.LastInsertId()
	if err != nil {
		return err
	}
	kind, condition := "G", "rf.account=? AND rf.source_file LIKE 'gam-rest:%'"
	var scope any = p.account
	if p.origin == "import" {
		kind, condition, scope = "I", "rf.channel_id=? AND rf.source_file NOT LIKE 'gam-rest:%'", p.channel
	}
	source := dbSQL("revenue_facts", "adx_unit_daily")
	query := "INSERT INTO revenue_raw_snapshots(" + snapshotFields + ") SELECT ?,?,rf.report_date," + mappedDomainSQL("rf") + ",rf.account," + factSettlementOwnerSQL("rf") +
		",?,ROUND(SUM(rf.revenue),9),ROUND(SUM(rf.revenue*(" + upstreamShareSQL("rf") + ")/100.0),9),ROUND(SUM(" + settledRevenueSQL("rf") + "),9)," +
		"SUM(rf.requests),SUM(rf.matched_requests),SUM(rf.impressions),SUM(rf.clicks) FROM " + source + " rf WHERE rf.report_date BETWEEN ? AND ? AND " + condition + " GROUP BY 3,4,5,6"
	if _, err = tx.ExecContext(ctx, query, batch, p.date, kind, p.start, p.end, scope); err != nil {
		return fmt.Errorf("capture daily revenue: %w", err)
	}
	if p.origin == "gam" {
		// A complete day may lose one site. A missing entire day is handled
		// before replacement, never interpreted as a zero-valued report.
		_, err = tx.ExecContext(ctx, `INSERT INTO revenue_raw_snapshots(`+snapshotFields+`)
     SELECT ?,?,k.stat_date,k.site_domain,k.account_id,k.channel_id,'G',0,0,0,0,0,0,0
     FROM revenue_daily_keys k
     WHERE k.stat_date BETWEEN ? AND ? AND k.account_id=? AND k.source_kind='G'
     AND NOT EXISTS (SELECT 1 FROM revenue_raw_snapshots n WHERE n.pull_batch_id=? AND n.stat_date=k.stat_date AND n.site_domain=k.site_domain AND n.account_id=k.account_id)`,
			batch, p.date, p.start, p.end, p.account, batch)
		if err != nil {
			return err
		}
	}
	if p.origin == "gam" || p.origin == "import" {
		if err = logRevenueDrops(ctx, tx, batch, p.start, p.end); err != nil {
			return err
		}
	}
	// An ownership transfer starts a new baseline. Keep all old observations
	// in the journal but retire the old open-month pointer.
	if kind == "G" {
		_, err = tx.ExecContext(ctx, `DELETE FROM revenue_daily_keys WHERE source_kind='G' AND stat_date BETWEEN ? AND ? AND account_id=?
    AND NOT EXISTS (SELECT 1 FROM revenue_period_locks WHERE original_month=SUBSTR(revenue_daily_keys.stat_date,1,7))
    AND EXISTS (SELECT 1 FROM revenue_raw_snapshots n WHERE n.pull_batch_id=? AND n.stat_date=revenue_daily_keys.stat_date
      AND n.account_id=revenue_daily_keys.account_id AND n.site_domain=revenue_daily_keys.site_domain AND n.channel_id<>revenue_daily_keys.channel_id)
    AND NOT EXISTS (SELECT 1 FROM revenue_raw_snapshots n WHERE n.pull_batch_id=? AND n.stat_date=revenue_daily_keys.stat_date
      AND n.account_id=revenue_daily_keys.account_id AND n.site_domain=revenue_daily_keys.site_domain AND n.channel_id=revenue_daily_keys.channel_id)`, p.start, p.end, p.account, batch, batch)
		if err != nil {
			return err
		}
	}
	return advanceLedger(ctx, tx, batch)
}

func advanceLedger(ctx context.Context, tx *sql.Tx, batch int64) error {
	// Closed keys accept observations only. They can never acquire new payable rows.
	_, err := tx.ExecContext(ctx, `UPDATE revenue_daily_keys SET observed_id=(
 SELECT n.id FROM revenue_raw_snapshots n WHERE n.pull_batch_id=? AND n.stat_date=revenue_daily_keys.stat_date
 AND n.account_id=revenue_daily_keys.account_id AND n.site_domain=revenue_daily_keys.site_domain AND n.channel_id=revenue_daily_keys.channel_id AND n.source_kind=revenue_daily_keys.source_kind)
 WHERE EXISTS (SELECT 1 FROM revenue_period_locks WHERE original_month=SUBSTR(revenue_daily_keys.stat_date,1,7))
 AND EXISTS (SELECT 1 FROM revenue_raw_snapshots n WHERE n.pull_batch_id=? AND n.stat_date=revenue_daily_keys.stat_date
 AND n.account_id=revenue_daily_keys.account_id AND n.site_domain=revenue_daily_keys.site_domain AND n.channel_id=revenue_daily_keys.channel_id AND n.source_kind=revenue_daily_keys.source_kind)`, batch, batch)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO revenue_daily_keys("+dailyKey+",first_id,latest_id,observed_id) SELECT "+dailyKey+`,id,id,id FROM revenue_raw_snapshots s
 WHERE pull_batch_id=? AND NOT EXISTS (SELECT 1 FROM revenue_period_locks WHERE original_month=SUBSTR(s.stat_date,1,7))`+
		onConflictUpdate(dailyKey, "latest_id=excluded.latest_id,observed_id=excluded.observed_id"), batch)
	return err
}

func logRevenueDrops(ctx context.Context, tx *sql.Tx, batch int64, start, end string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO revenue_rollback_alerts(pull_batch_id,stat_date,channel_id,previous_revenue,current_revenue,threshold_percent)
 WITH changes AS (
 SELECT n.stat_date,n.channel_id,SUM(n.raw_revenue-COALESCE(o.raw_revenue,0)) delta
 FROM revenue_raw_snapshots n LEFT JOIN revenue_daily_keys k USING (`+dailyKey+`)
 LEFT JOIN revenue_raw_snapshots o ON o.id=k.observed_id
 WHERE n.pull_batch_id=? AND n.channel_id>0 GROUP BY n.stat_date,n.channel_id
 ), prior AS (
 SELECT k.stat_date,k.channel_id,SUM(o.raw_revenue) amount
 FROM revenue_daily_keys k JOIN revenue_raw_snapshots o ON o.id=k.observed_id
 WHERE k.stat_date BETWEEN ? AND ? AND k.channel_id>0 GROUP BY k.stat_date,k.channel_id)
 SELECT ?,p.stat_date,p.channel_id,p.amount,p.amount+d.delta,c.threshold_percent
 FROM prior p JOIN changes d USING(stat_date,channel_id) CROSS JOIN revenue_alert_settings c
 WHERE p.amount>0 AND ROUND(-d.delta*100-p.amount*c.threshold_percent,9)>0`, batch, start, end, batch)
	return err
}

// One bounded window per account per tick. A failed transaction leaves its
// dates due. Use the publisher's calendar even across DST changes.
func (a *app) rollRevenue(ctx context.Context, account map[string]any, now time.Time) error {
	zone := importString(account["rest_network_timezone"])
	today, err := localGamDateAt(zone, now, 0)
	if err != nil {
		return err
	}
	id := intMap(account, "id")
	date, err := a.nextRevenueRoll(ctx, id, today)
	if err != nil || date == "" {
		return err
	}
	_, err = a.scheduledGamPull(ctx, account, date)
	return err
}

// Pick the least recently attempted outstanding date. A repeatedly failing
// report must not starve the later checkpoints. One request per tick per account.
func (a *app) nextRevenueRoll(ctx context.Context, id int64, today string) (string, error) {
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return "", err
	}
	dates := make([]string, 0, 4)
	for _, offset := range revenueOffsets {
		dates = append(dates, day.AddDate(0, 0, -offset).Format(time.DateOnly))
	}
	rows, err := a.db.QueryContext(ctx, "SELECT stat_date FROM revenue_roll_days WHERE account_id=? AND pull_date=? AND stat_date IN (?,?,?,?)", id, today, dates[0], dates[1], dates[2], dates[3])
	if err != nil {
		return "", err
	}
	done := map[string]bool{}
	for rows.Next() {
		var date string
		if err := rows.Scan(&date); err != nil {
			rows.Close()
			return "", err
		}
		done[date] = true
	}
	rows.Close()
	if err = rows.Err(); err != nil || len(done) == len(dates) {
		return "", err
	}
	// Once all four dates are complete, no run history needs to be scanned.
	failed, err := a.db.QueryContext(ctx, `SELECT window_start, MAX(id) FROM soap_sync_runs WHERE soap_account_id=? AND window_start=window_end
	 AND window_start IN (?,?,?,?) AND status='failed' GROUP BY window_start`, id, dates[0], dates[1], dates[2], dates[3])
	if err != nil {
		return "", err
	}
	defer failed.Close()
	attempts := map[string]int64{}
	for failed.Next() {
		var date string
		var attempt int64
		if err := failed.Scan(&date, &attempt); err != nil {
			return "", err
		}
		attempts[date] = attempt
	}
	if err := failed.Err(); err != nil {
		return "", err
	}
	next := ""
	for _, date := range dates {
		if !done[date] && (next == "" || attempts[date] < attempts[next]) {
			next = date
		}
	}
	return next, nil
}

var revenueOffsets = [...]int{1, 3, 7, 15}

func markRevenueRoll(ctx context.Context, tx *sql.Tx, id int64, today string, days map[string]bool) error {
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return err
	}
	for _, offset := range revenueOffsets {
		date := day.AddDate(0, 0, -offset).Format(time.DateOnly)
		if !days[date] {
			continue
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO revenue_roll_days(account_id,stat_date,pull_date) VALUES(?,?,?)"+onConflictUpdate("account_id,stat_date", "pull_date=excluded.pull_date"), id, date, today)
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *app) runRevenueRoll() {
	accounts, err := queryMaps(a.db, "SELECT id,rest_network_timezone FROM soap_accounts WHERE status='active' AND rest_sync_enabled=1 AND enabled=1 ORDER BY id")
	if err != nil {
		log.Printf("revenue_roll_accounts: %v", err)
		return
	}
	for _, account := range accounts {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		err = a.rollRevenue(ctx, account, time.Now())
		cancel()
		if err != nil {
			log.Printf("revenue_roll account=%d: %v", intMap(account, "id"), err)
		}
	}
}

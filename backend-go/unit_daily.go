package main

import (
	"context"
	"database/sql"
)

func lockUnitDays(ctx context.Context, tx *sql.Tx) error {
	if !mysqlBackend {
		return nil
	}
	var id int
	return tx.QueryRowContext(ctx, "SELECT id FROM adx_storage_state WHERE id=1 FOR UPDATE").Scan(&id)
}

// Ownership and revenue shares are evaluated at query time. Only raw counters are aggregated here.
func refreshUnitDays(ctx context.Context, tx *sql.Tx, start, end string) error {
	if !mysqlBackend {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM adx_report_daily WHERE report_date BETWEEN ? AND ?", start, end); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, reportDailyInsertSQL+" WHERE report_date BETWEEN ? AND ?"+reportDailyGroupSQL, start, end); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM adx_unit_daily WHERE report_date BETWEEN ? AND ?", start, end); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO adx_unit_daily(report_date,source_file,account,ad_unit,domain,channel_id,revenue,requests,matched_requests,impressions,clicks)
 SELECT report_date,source_file,account,ad_unit,domain,channel_id,SUM(revenue),SUM(requests),SUM(matched_requests),SUM(impressions),SUM(clicks)
 FROM adx_report_daily WHERE report_date BETWEEN ? AND ? GROUP BY report_date,source_file,account,ad_unit,domain,channel_id`, start, end)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE adx_storage_state SET revision=revision+1 WHERE id=1")
	return err
}

const reportDailyInsertSQL = "INSERT INTO adx_report_daily(report_date,source_file,account,ad_unit,ad_unit_id,domain,country,channel_id,revenue,requests,matched_requests,impressions,clicks,factRows) SELECT report_date,source_file,account,ad_unit,ad_unit_id,domain,country,channel_id,SUM(revenue),SUM(requests),SUM(matched_requests),SUM(impressions),SUM(clicks),COUNT(*) FROM revenue_facts"
const reportDailyGroupSQL = " GROUP BY report_date,source_file,account,ad_unit,ad_unit_id,domain,country,channel_id"

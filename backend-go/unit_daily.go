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
	if _, err := tx.ExecContext(ctx, "DELETE FROM adx_unit_daily WHERE report_date BETWEEN ? AND ?", start, end); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO adx_unit_daily(report_date,source_file,account,ad_unit,domain,channel_id,revenue,requests,matched_requests,impressions,clicks)
 SELECT report_date,source_file,account,ad_unit,domain,channel_id,SUM(revenue),SUM(requests),SUM(matched_requests),SUM(impressions),SUM(clicks)
 FROM revenue_facts WHERE report_date BETWEEN ? AND ? GROUP BY report_date,source_file,account,ad_unit,domain,channel_id`, start, end)
	return err
}

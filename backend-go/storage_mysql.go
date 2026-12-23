//go:build adxmysql

package main

import (
	"database/sql"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"os"
	"time"
)

const mysqlBackend = true
const noCaseSQL = " COLLATE utf8mb4_0900_as_ci"
const cacheVersionQuery = "SELECT revision FROM adx_storage_state WHERE id=2"

func openPlatformDatabase(root string) (*sql.DB, error) {
	password := os.Getenv("ADX_MYSQL_PASSWORD")
	if password == "" {
		return nil, fmt.Errorf("ADX_MYSQL_PASSWORD is required")
	}
	config := mysql.NewConfig()
	config.User = "adx_app"
	config.Passwd = password
	config.Net = "unix"
	config.Addr = "/run/adx-mysql/mysql.sock"
	config.DBName = "adx_platform"
	config.Collation = "utf8mb4_0900_bin"
	config.Timeout = 5 * time.Second
	config.Params = map[string]string{"transaction_isolation": "'READ-COMMITTED'"}
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(8)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func (a *app) checkPlatformSchema() error {
	var revision uint64
	if err := a.db.QueryRow(cacheVersionQuery).Scan(&revision); err != nil {
		return fmt.Errorf("AdX report cache schema is incomplete: %w", err)
	}
	var tables int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name IN ('revenue_facts','adx_monthly_bills','adx_monthly_bill_links','adx_monthly_bill_reports','adx_channel_monthly_bills','adx_unit_daily','adx_report_daily','adx_storage_state','adx_gam_report_domains','coverage_period_runs','coverage_period_alerts','coverage_unit_alerts','adx_payment_statements','adx_bill_source_snapshots','revenue_pull_batches','revenue_raw_snapshots','revenue_period_locks','revenue_daily_keys','revenue_daily_current','revenue_adjustments','revenue_alert_settings','revenue_rollback_alerts','revenue_roll_days','revenue_bill_basis')").Scan(&tables); err != nil {
		return err
	}
	if tables != 24 {
		return fmt.Errorf("AdX MySQL schema migration is incomplete")
	}
	return a.ensureAdmin()
}

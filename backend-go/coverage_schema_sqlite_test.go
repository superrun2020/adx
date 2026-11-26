//go:build !adxmysql

package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestCoverageSchemaUpgradePreservesExistingWebhookAndIncomeSwitch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := sql.Open(sqliteDriver, sqliteDSN(path))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE regression_settings(id INTEGER PRIMARY KEY,feishu_enabled INTEGER NOT NULL DEFAULT 0,min_revenue REAL NOT NULL DEFAULT 50,min_drop_percent REAL NOT NULL DEFAULT 2,webhook_ciphertext TEXT NOT NULL DEFAULT '',updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP); INSERT INTO regression_settings(id,feishu_enabled,webhook_ciphertext) VALUES(1,0,'existing-cipher')")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADX_DB_PATH", path)
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	defer a.reportCache.close()
	config, err := a.currentRegressionConfig()
	if err != nil || config.Enabled || !config.CoverageEnabled || config.MinCoverageDropPoints != 30 ||
		config.MinCoverageRequests != 100 || config.Ciphertext != "existing-cipher" {
		t.Fatalf("coverage schema upgrade config=%+v error=%v", config, err)
	}
}

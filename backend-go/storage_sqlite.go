//go:build !adxmysql

package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"time"
)

const mysqlBackend = false
const noCaseSQL = " COLLATE NOCASE"
const cacheVersionQuery = "PRAGMA data_version"

func openPlatformDatabase(root string) (*sql.DB, error) {
	dbPath := os.Getenv("ADX_DB_PATH")
	if dbPath == "" {
		dbPath = filepath.Join(root, "data", "adx-channel.sqlite")
	}
	if !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(root, dbPath)
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open(sqliteDriver, sqliteDSN(dbPath))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
func (a *app) checkPlatformSchema() error { return a.ensureSchema() }

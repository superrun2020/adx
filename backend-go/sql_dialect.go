package main

import (
	"regexp"
	"strings"
)

func dbSQL(sqlite, mysql string) string {
	if mysqlBackend {
		return mysql
	}
	return sqlite
}

var insertedColumn = regexp.MustCompile(`excluded\.([a-z_]+)`)

func onConflictUpdate(keys, assignments string) string {
	if mysqlBackend {
		return " ON DUPLICATE KEY UPDATE " + insertedColumn.ReplaceAllString(assignments, "VALUES($1)")
	}
	return " ON CONFLICT(" + keys + ") DO UPDATE SET " + assignments
}
func insertOnce(query, key string) string {
	if mysqlBackend {
		return query + " ON DUPLICATE KEY UPDATE " + key + "=" + key
	}
	return strings.Replace(query, "INSERT INTO", "INSERT OR IGNORE INTO", 1)
}
func duplicateDatabaseKey(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "unique constraint") || strings.Contains(message, "error 1062 ")
}

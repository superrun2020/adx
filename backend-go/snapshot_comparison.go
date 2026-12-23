package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Compare observations, never payable amounts. The current ledger key selects
// one ownership interval even if a domain transfers away and then returns.
func (a *app) revenueSnapshotComparison(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	start, e1 := time.Parse(time.DateOnly, q.Get("start"))
	end, e2 := time.Parse(time.DateOnly, q.Get("end"))
	if e1 != nil || e2 != nil || start.After(end) || end.Sub(start) > 30*24*time.Hour {
		writeError(w, 400, "invalid_report_date")
		return
	}
	where := []string{"k.stat_date BETWEEN ? AND ?", "k.source_kind='G'"}
	args := []any{q.Get("start"), q.Get("end")}
	for key, field := range map[string]string{"accountId": "u.soap_account_id", "channelId": "k.channel_id", "keyId": "k.first_id"} {
		if val := q.Get(key); val != "" {
			id, err := strconv.ParseInt(val, 10, 64)
			if err != nil || id < 1 {
				writeError(w, 400, "invalid_snapshot_filter")
				return
			}
			where = append(where, field+"=?")
			args = append(args, id)
		}
	}
	if domain := strings.TrimSpace(q.Get("domain")); domain != "" {
		if len(domain) > 253 {
			writeError(w, 400, "invalid_domain_filter")
			return
		}
		where = append(where, "INSTR(LOWER(k.site_domain),LOWER(?))>0")
		args = append(args, domain)
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		page = 10000
	}
	order := "statDate DESC,domain,summary.keyId"
	if field, dir := q.Get("sortBy"), q.Get("sortDir"); field != "" || dir != "" {
		switch field {
		case "day0", "day1", "day3", "day7", "latest", "netChange", "lastChange":
		default:
			writeError(w, 400, "invalid_regression_sort")
			return
		}
		if dir != "asc" && dir != "desc" {
			writeError(w, 400, "invalid_regression_sort")
			return
		}
		order = field + " IS NULL," + field + " " + dir + "," + order
	}
	// Collapse intraday runs BEFORE comparing distinct publisher dates. Migrated
	// observations can have newer IDs than fresh data. Skip local seed batches.
	age := dbSQL("CAST(julianday(s.pull_date)-julianday(k.stat_date) AS INTEGER)", "DATEDIFF(s.pull_date,k.stat_date)")
	query := `WITH ranked AS (
 SELECT k.first_id keyId, s.raw_revenue amount, s.pull_date pullDate, b.pulled_at pulledAt,
 b.origin,` + age + ` ageDays,
 ROW_NUMBER() OVER(PARTITION BY k.first_id,s.pull_date ORDER BY b.pulled_at DESC,s.id DESC) dayRank
 FROM revenue_daily_keys k
 JOIN revenue_raw_snapshots f ON f.id=k.first_id
 JOIN revenue_pull_batches initialBatch ON initialBatch.id=f.pull_batch_id
 JOIN revenue_raw_snapshots s ON s.stat_date=k.stat_date AND s.site_domain=k.site_domain
 AND s.account_id=k.account_id AND s.channel_id=k.channel_id AND s.source_kind=k.source_kind
 JOIN revenue_pull_batches b ON b.id=s.pull_batch_id
 LEFT JOIN upstream_accounts u ON u.account_key=k.account_id
 WHERE ` + strings.Join(where, " AND ") + `
 AND b.origin IN ('gam','history') AND s.pull_date>=k.stat_date
 AND (initialBatch.origin<>'gam' OR s.id>=k.first_id)
 ), daily AS (
 SELECT keyId,amount,pullDate,pulledAt,origin,ageDays,
 ROW_NUMBER() OVER(PARTITION BY keyId ORDER BY pullDate DESC) recency,
 ROUND(amount-LAG(amount) OVER(PARTITION BY keyId ORDER BY pullDate),9) changeAmount
 FROM ranked WHERE dayRank=1
 ) `
	detail := q.Get("keyId") != ""
	if detail {
		query += `SELECT pullDate,pulledAt,origin,ageDays,amount,changeAmount FROM daily ORDER BY pullDate DESC`
	} else {
		query += `, summary AS (
 SELECT keyId,
 MAX(CASE WHEN ageDays=0 THEN amount END) day0,
 MAX(CASE WHEN ageDays=1 THEN amount END) day1,
 MAX(CASE WHEN ageDays=3 THEN amount END) day3,
 MAX(CASE WHEN ageDays=7 THEN amount END) day7,
 MAX(CASE WHEN recency=1 THEN amount END) latest,
 MAX(CASE WHEN recency=1 THEN changeAmount END) lastChange,
 MAX(CASE WHEN recency=1 THEN pulledAt END) latestAt,
 MAX(ageDays) latestDay,
 CASE WHEN MAX(ageDays)>1 THEN ROUND(MAX(CASE WHEN recency=1 THEN amount END)-
 MAX(CASE WHEN ageDays=1 THEN amount END),9) END netChange,
 SUM(CASE WHEN changeAmount<0 THEN 1 ELSE 0 END) drops
 FROM daily GROUP BY keyId
 )
 SELECT summary.*, k.stat_date statDate,k.site_domain domain,k.channel_id channelId,
 COALESCE(a.name,u.name,k.account_id) accountName,a.network_code networkCode,
 a.rest_network_timezone timeZone,c.name channelName,
 CASE WHEN l.original_month IS NULL THEN 0 ELSE 1 END isClosed,COUNT(*) OVER() totalRows
 FROM summary JOIN revenue_raw_snapshots k ON k.id=summary.keyId
 LEFT JOIN upstream_accounts u ON u.account_key=k.account_id
 LEFT JOIN soap_accounts a ON a.id=u.soap_account_id
 LEFT JOIN channels c ON c.id=k.channel_id
 LEFT JOIN revenue_period_locks l ON l.original_month=SUBSTR(k.stat_date,1,7)`
		if q.Get("dropsOnly") == "1" {
			query += " WHERE drops>0"
		}
		query += " ORDER BY " + order + " LIMIT 50 OFFSET ?"
		args = append(args, (page-1)*50)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	rows, err := a.db.QueryContext(ctx, query, args...)
	var items []map[string]any
	if err == nil {
		items, err = scanMaps(rows)
	}
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("snapshot comparison: %v", err)
		}
		writeError(w, 500, "snapshot_comparison_unavailable")
		return
	}
	total := int64(len(items))
	if !detail && len(items) > 0 {
		total = intMap(items[0], "totalRows")
		for _, row := range items {
			delete(row, "totalRows")
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items, "total": total})
}

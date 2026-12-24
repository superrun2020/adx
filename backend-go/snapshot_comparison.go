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
	if e1 != nil || e2 != nil || start.After(end) || end.Sub(start) > 365*24*time.Hour {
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
	order := "statDate DESC,domain,keyId"
	if field, dir := q.Get("sortBy"), q.Get("sortDir"); field != "" || dir != "" {
		switch field {
		case "day0", "day1", "day3", "day7", "day15", "day30", "latest", "netChange", "lastChange", "reportRevenue", "reportChange", "rollbackRevenue":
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
	if q.Get("currentLinks") == "1" {
		where = append(where, "(eff.raw_revenue<>0 OR eff.impressions<>0 OR eff.clicks<>0 OR "+currentLinkSQL("a.network_code", "k.site_domain")+")")
	}
	query := snapshotDailySQL(where)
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
 MAX(CASE WHEN ageDays=15 THEN amount END) day15,
 MAX(CASE WHEN ageDays=30 THEN amount END) day30,
 MAX(CASE WHEN recency=1 THEN amount END) latest,
 MAX(CASE WHEN recency=1 THEN changeAmount END) lastChange,
 MAX(CASE WHEN recency=1 THEN pulledAt END) latestAt,
 MAX(ageDays) latestDay,
 CASE WHEN MAX(ageDays)>1 THEN ROUND(MAX(CASE WHEN recency=1 THEN amount END)-
 MAX(CASE WHEN ageDays=1 THEN amount END),9) END netChange,
 SUM(CASE WHEN changeAmount<0 THEN 1 ELSE 0 END) drops
 FROM daily GROUP BY keyId
 ), aligned AS (
 SELECT k.first_id keyId,k.stat_date statDate,k.site_domain domain,k.channel_id channelId,
 k.accountName,k.networkCode,k.timeZone,k.channelName,k.isClosed,k.reportRevenue,
 s.day0,s.day1,s.day3,s.day7,s.day15,s.day30,s.latest,s.latestDay,s.latestAt,s.lastChange,s.netChange,COALESCE(s.drops,0) drops,
 CASE WHEN k.effectivePull>` + nextDaySQL("k.stat_date") + ` THEN ROUND(k.reportRevenue-s.day1,9) END reportChange
 FROM scoped k LEFT JOIN summary s ON s.keyId=k.first_id
 ), visible AS (
 SELECT aligned.*,CASE WHEN reportChange<0 THEN -reportChange WHEN reportChange IS NOT NULL THEN 0 END rollbackRevenue
 FROM aligned WHERE 1=1`
		if q.Get("dropsOnly") == "1" {
			query += " AND drops>0"
		}
		if q.Get("rollbackOnly") == "1" {
			query += " AND reportChange<0"
		}
		query += `) SELECT visible.*,COUNT(*) OVER() totalRows,
 SUM(day1) OVER() totalFirst,SUM(reportChange) OVER() totalDelta,SUM(rollbackRevenue) OVER() totalRollback,
 SUM(reportRevenue) OVER() totalRevenue, COUNT(day1) OVER() totalBaseline, COUNT(reportChange) OVER() totalCompared
 FROM visible ORDER BY ` + order + " LIMIT 50 OFFSET ?"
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
	var summary map[string]any
	if !detail && len(items) > 0 {
		total = intMap(items[0], "totalRows")
		summary = map[string]any{"ledgerCount": total}
		for src, dst := range map[string]string{"totalFirst": "firstRevenue", "totalDelta": "diffAmount", "totalRollback": "rollbackRevenue", "totalRevenue": "revenue", "totalBaseline": "baselineCount", "totalCompared": "comparedCount"} {
			summary[dst] = items[0][src]
			for _, row := range items {
				delete(row, src)
				delete(row, "totalRows")
			}
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items, "total": total, "summary": summary})
}

// Both screens use the same account calendar, ownership interval and last
// successful observation per pull date. The daily ledger remains read-only.
func snapshotDailySQL(where []string) string {
	return `WITH scoped AS (
 SELECT k.stat_date,k.site_domain,k.account_id,k.channel_id,k.source_kind,k.first_id,u.soap_account_id,
 eff.raw_revenue reportRevenue,eff.pull_date effectivePull,
 COALESCE(a.name,u.name,k.account_id) accountName,a.network_code networkCode,
 a.rest_network_timezone timeZone,c.name channelName,
 CASE WHEN l.original_month IS NULL THEN 0 ELSE 1 END isClosed
 FROM revenue_daily_keys k JOIN revenue_raw_snapshots eff ON eff.id=k.latest_id
 LEFT JOIN upstream_accounts u ON u.account_key=k.account_id
 LEFT JOIN soap_accounts a ON a.id=u.soap_account_id
 LEFT JOIN channels c ON c.id=k.channel_id
 LEFT JOIN revenue_period_locks l ON l.original_month=SUBSTR(k.stat_date,1,7)
 WHERE ` + strings.Join(where, " AND ") + `
 ), ranked AS (` + rankedRevenuePulls("scoped", "s.pull_date>=k.stat_date") + `), daily AS (
 SELECT keyId,snapshotId,payout,amount,pullDate,pulledAt,origin,ageDays,
 ROW_NUMBER() OVER(PARTITION BY keyId ORDER BY pullDate DESC) recency,
 ROUND(amount-LAG(amount) OVER(PARTITION BY keyId ORDER BY pullDate),9) changeAmount
 FROM ranked WHERE dayRank=1
 ) `
}

package main

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// A decrease between two intraday pulls is not a report rollback. Compare
// with T+1, including real zeroes, and remove recovered keys before paging.
func checkpointRollbacksSQL(where []string, channel bool) string {
	value, latest := "d.amount", "n.amount"
	identity := "k.accountName,k.networkCode,k.channelName,k.soap_account_id,k.channel_id,b.id baselineId,l.id latestId,"
	if channel {
		// Use one payout ratio for all observations of a given data day. A rate
		// edit must not appear as a GAM rollback. Match linkReportSQL at zero.
		value = "CASE WHEN n.amount=0 THEN d.payout ELSE ROUND(d.amount*n.payout/n.amount,9) END"
		identity = ""
		latest = "n.payout"
	}
	return snapshotDailySQL(where) + `, checkpoints AS (
 SELECT d.keyId,d.ageDays,` + value + ` projected
 FROM daily d JOIN daily n ON n.keyId=d.keyId AND n.recency=1
 WHERE n.ageDays>1 AND d.ageDays IN (1,3,7,15,30)
 ), stages AS (
 SELECT keyId,MAX(CASE WHEN ageDays=1 THEN projected END) day1,
 MAX(CASE WHEN ageDays=3 THEN projected END) day3,
 MAX(CASE WHEN ageDays=7 THEN projected END) day7,
 MAX(CASE WHEN ageDays=15 THEN projected END) day15,
 MAX(CASE WHEN ageDays=30 THEN projected END) day30
 FROM checkpoints GROUP BY keyId
 ), reductions AS (
 SELECT k.first_id id,k.stat_date statDate,k.site_domain domain,k.timeZone,k.isClosed,` + identity + `
 p.day1,p.day3,p.day7,p.day15,p.day30,n.ageDays latestDay,n.pulledAt latestAt,n.pullDate latestDate,` +
		latest + ` latest,
 ROUND(` + latest + `-p.day1,9) revenueDelta,
 l.requests-b.requests requestsDelta,l.impressions-b.impressions impressionsDelta,l.clicks-b.clicks clicksDelta
 FROM scoped k JOIN stages p ON p.keyId=k.first_id
 JOIN daily ref ON ref.keyId=k.first_id AND ref.ageDays=1
 JOIN daily n ON n.keyId=k.first_id AND n.recency=1
 JOIN revenue_raw_snapshots b ON b.id=ref.snapshotId
 JOIN revenue_raw_snapshots l ON l.id=n.snapshotId
 WHERE ROUND(n.amount-ref.amount,9)<0
 ) `
}

func (a *app) listCheckpointRollbacks(w http.ResponseWriter, r *http.Request, channelID int64) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	q := r.URL.Query()
	where, args := []string{"k.source_kind='G'"}, []any{}
	add := func(condition string, arg any) { where = append(where, condition); args = append(args, arg) }
	if v := q.Get("start"); v != "" {
		add("k.stat_date>=?", v)
	}
	if v := q.Get("end"); v != "" {
		add("k.stat_date<=?", v)
	}
	if v := strings.TrimSpace(q.Get("domain")); v != "" {
		if len(v) > 253 {
			writeError(w, 400, "invalid_domain_filter")
			return
		}
		add("INSTR(LOWER(k.site_domain),LOWER(?))>0", v)
	}
	if v := q.Get("accountId"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			writeError(w, 400, "invalid_account_id")
			return
		}
		add("u.soap_account_id=?", id)
	}
	channel := channelID > 0
	if channel {
		scope, params, err := a.channelAssignedScope(ctx, channelID, "u.soap_account_id", "k.site_domain", "k.stat_date")
		if err != nil {
			writeError(w, 500, "regression_events_unavailable")
			return
		}
		add("k.channel_id=?", channelID)
		where = append(where, scope, "NOT EXISTS (SELECT 1 FROM link_metadata m WHERE m.network_code=a.network_code AND m.domain=k.site_domain AND m.notes LIKE '"+deletedLinkMarker+"%')")
		args = append(args, params...)
	} else if filter, ok := adminRegressionChannelFilter(w, r); !ok {
		return
	} else if filter > 0 {
		add("k.channel_id=?", filter)
	}
	order := "statDate DESC,domain,id"
	if field, dir := q.Get("sortBy"), q.Get("sortDir"); field != "" || dir != "" {
		switch field {
		case "day1", "day3", "day7", "day15", "day30", "latest", "revenueDelta", "differencePercent", "requestsDelta", "impressionsDelta", "clicksDelta":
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
	page, _ := strconv.Atoi(q.Get("page"))
	page = max(1, min(10000, page))
	query := checkpointRollbacksSQL(where, channel)
	// An unrelated notification about an intraday change on the same link
	// must not be attributed to this T+1 comparison.
	status := ""
	if !channel {
		status = `,(SELECT e.alert_status FROM regression_events e JOIN regression_runs r ON r.id=e.run_id
   WHERE e.soap_account_id=v.soap_account_id AND e.domain=v.domain
   AND e.cadence='checkpoint' AND r.detail= ` + checkpointKeySQL("v.id", "v.latestDay") + ` AND e.period_start=v.statDate AND e.period_end=v.statDate
   AND e.alert_status IN ('sent','pending','disabled','failed','ownership_suppressed')
   AND ROUND(e.old_revenue-v.day1,9)=0 AND ROUND(e.new_revenue-v.latest,9)=0
   ORDER BY (e.alert_status='sent') DESC,e.id DESC LIMIT 1) alertStatus`
	}
	query += `, matches AS (SELECT v.*,v.revenueDelta*100.0/NULLIF(v.day1,0) differencePercent` + status + `
 FROM reductions v WHERE v.revenueDelta<0)
 SELECT matches.*,COUNT(*) OVER() totalRows FROM matches`
	if !channel && q.Get("alertsOnly") == "1" {
		query += " WHERE alertStatus IS NOT NULL"
	}
	query += " ORDER BY " + order + " LIMIT 100 OFFSET ?"
	rows, err := a.db.QueryContext(ctx, query, append(args, (page-1)*100)...)
	var items []map[string]any
	if err == nil {
		items, err = scanMaps(rows)
	}
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("checkpoint rollbacks: %v", err)
		}
		writeError(w, 500, "regression_events_unavailable")
		return
	}
	var total int64
	for _, row := range items {
		total = intMap(row, "totalRows")
		delete(row, "totalRows")
		delete(row, "soap_account_id")
		delete(row, "channel_id")
		delete(row, "baselineId")
		delete(row, "latestId")
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items, "total": total, "page": page, "pageSize": 100, "checkpoints": true})
}

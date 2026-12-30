package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func validDate(value string) bool {
	if len(value) != 10 {
		return false
	}
	date, err := time.Parse("2006-01-02", value)
	return err == nil && date.Format("2006-01-02") == value
}
func reportRange(r *http.Request) (string, string) {
	end := r.URL.Query().Get("end")
	if !validDate(end) {
		end = time.Now().UTC().Format("2006-01-02")
	}
	start := r.URL.Query().Get("start")
	if !validDate(start) {
		start = end[:8] + "01"
	}
	return start, end
}
func mappedDomainSQL(alias string) string {
	return "COALESCE((SELECT m.domain FROM ad_unit_domains m WHERE m.ad_unit=" + alias + ".ad_unit" + noCaseSQL + " LIMIT 1)," + alias + ".domain)"
}
func effectiveShareSQL(alias string) string {
	return "(SELECT v.share_percent FROM channel_share_versions v WHERE v.channel_id=" + alias + ".channel_id AND v.effective_from<=" + alias + ".report_date ORDER BY v.effective_from DESC,v.id DESC LIMIT 1)"
}
func upstreamShareSQL(alias string) string {
	return "COALESCE((SELECT v.share_percent FROM upstream_share_versions v JOIN upstream_accounts u ON u.id=v.upstream_account_id WHERE u.account_key=" + alias + ".account" + noCaseSQL + " AND u.status='active' AND v.effective_from<=" + alias + ".report_date ORDER BY v.effective_from DESC,v.id DESC LIMIT 1)," +
		"(SELECT u.share_percent FROM upstream_accounts u WHERE u.account_key=" + alias + ".account" + noCaseSQL + " AND u.status='active' LIMIT 1),100)"
}
func channelRuleShareSQL(alias string) string {
	domain := mappedDomainSQL(alias)
	rules := "COALESCE(" +
		"(SELECT r.share_percent FROM channel_domain_share_rules r JOIN upstream_accounts u ON u.id=r.upstream_account_id WHERE r.channel_id=" + alias + ".channel_id AND u.account_key=" + alias + ".account" + noCaseSQL + " AND (r.domain='' OR r.domain=" + domain + noCaseSQL + ") AND r.effective_from<=" + alias + ".report_date ORDER BY CASE WHEN r.domain='' THEN 1 ELSE 0 END,r.effective_from DESC,r.id DESC LIMIT 1)," +
		"(SELECT r.share_percent FROM channel_share_rules r WHERE r.channel_id=" + alias + ".channel_id AND r.scope_type='ad_unit' AND r.scope_value=" + alias + ".ad_unit" + noCaseSQL + " AND r.effective_from<=" + alias + ".report_date ORDER BY r.effective_from DESC,r.id DESC LIMIT 1)," +
		"(SELECT r.share_percent FROM channel_share_rules r WHERE r.channel_id=" + alias + ".channel_id AND r.scope_type='account' AND r.scope_value=" + alias + ".account" + noCaseSQL + " AND r.effective_from<=" + alias + ".report_date ORDER BY r.effective_from DESC,r.id DESC LIMIT 1)," +
		effectiveShareSQL(alias) + "," + configuredChannelShareSQL(alias+".channel_id") + ")"
	owner := factSettlementOwnerSQL(alias)
	// Sync-only owners have no share history. Their gross revenue still belongs in the dashboard.
	return "CASE WHEN " + owner + "=0 THEN 0 ELSE " + strings.ReplaceAll(rules, alias+".channel_id", owner) + " END"
}
func factSettlementOwnerSQL(alias string) string {
	return "COALESCE((SELECT CASE WHEN m.channel_start_date>" + alias + ".report_date THEN 0 ELSE COALESCE(m.channel_id,0) END FROM link_metadata m WHERE m.network_code=" + factNetworkSQL(alias) + " AND m.domain=" + alias + ".domain AND m.channel_assigned=1 LIMIT 1)," + alias + ".channel_id)"
}
func settledRevenueSQL(alias string) string {
	return "(" + alias + ".revenue*(" + upstreamShareSQL(alias) + "/100.0)*(" + channelRuleShareSQL(alias) + "/100.0))"
}
func numberValue(value any) float64 {
	switch x := value.(type) {
	case json.Number:
		n, _ := x.Float64()
		return n
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case float64:
		return x
	case []byte:
		f, _ := strconv.ParseFloat(string(x), 64)
		return f
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	default:
		return 0
	}
}

// Ownership and share rules depend on these keys. Combine hours, countries and
// individual URLs before applying the same rules to each site's daily revenue.
func groupedChannelFacts(where, alias string) string {
	if mysqlBackend {
		return "(SELECT rf.*, " + mappedDomainSQL("rf") + " scope_site, " + factNetworkSQL("rf") + " scope_network FROM adx_unit_daily rf WHERE " + where + " LIMIT 18446744073709551615) " + alias
	}
	return "(SELECT rf.report_date,rf.source_file,rf.account,rf.ad_unit,rf.domain,rf.channel_id," +
		"SUM(rf.revenue) revenue,SUM(rf.requests) requests,SUM(rf.matched_requests) matched_requests," +
		"SUM(rf.impressions) impressions,SUM(rf.clicks) clicks FROM revenue_facts rf WHERE " + where +
		" GROUP BY rf.report_date,rf.source_file,rf.account,rf.ad_unit,rf.domain,rf.channel_id) " + alias
}

func (a *app) dashboard(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	u := currentUser(r)
	start, end := reportRange(r)
	if start > end {
		writeError(w, 400, "invalid_report_range")
		return
	}
	restOnly := r.URL.Query().Get("source") == "rest"
	if mode := r.URL.Query().Get("source"); mode != "" && mode != "all" && mode != "rest" {
		writeError(w, 400, "invalid_report_source")
		return
	}
	scope, ok := dashboardScope(w, r)
	if !ok {
		return
	}
	ready := a.dailyReady.Load()
	if restOnly {
		ready = a.restDailyReady.Load()
	}
	if u.Role == "channel" {
		ready = false
	}
	source := "revenue_facts"
	if ready {
		if restOnly {
			source = "dashboard_rest_daily"
		} else {
			source = "dashboard_daily"
		}
	}
	where := "report_date BETWEEN ? AND ?"
	args := []any{start, end}
	if restOnly && !ready {
		where += " AND source_file LIKE 'gam-rest:%'"
	}
	if scope > 0 {
		if u.Role == "channel" {
			source = groupedChannelFacts(where, "revenue_facts")
			where = dashboardDomainScopeSQL("revenue_facts", scope)
		} else {
			where += " AND channel_id=?"
			args = append(args, scope)
		}
	}
	upstreamField := ""
	if ready && u.Role == "admin" {
		upstreamField = ",COALESCE(SUM(upstream_revenue),0) upstreamSettlement"
	}
	channel := u.Role == "channel"
	summary := map[string]any{"requests": int64(0), "matched": int64(0), "impressions": int64(0), "clicks": int64(0), "revenue": float64(0)}
	factor := "revenue"
	if channel {
		factor = settledRevenueForChannelSQL("revenue_facts", scope)
	} else {
		var err error
		summary, err = firstMap(a.db, "SELECT COALESCE(SUM(requests),0) requests,COALESCE(SUM(matched_requests),0) matched,COALESCE(SUM(impressions),0) impressions,COALESCE(SUM(clicks),0) clicks,COALESCE(SUM(revenue),0) revenue"+upstreamField+" FROM "+source+" WHERE "+where, args...)
		if err != nil {
			a.dashboardFailure(w, err)
			return
		}
	}
	sumMS := time.Since(started)
	aggregateRevenue := "ROUND(SUM(" + factor + "),6)"
	if channel {
		aggregateRevenue = "SUM(" + factor + ")"
	}
	trend, err := queryMaps(a.db, "SELECT report_date date,"+aggregateRevenue+" revenue,SUM(requests) requests,SUM(matched_requests) matched,SUM(impressions) impressions,SUM(clicks) clicks FROM "+source+" WHERE "+where+" GROUP BY report_date ORDER BY report_date", args...)
	if err != nil {
		a.dashboardFailure(w, err)
		return
	}
	trendMS := time.Since(started) - sumMS
	for _, row := range trend {
		if channel {
			for _, metric := range []string{"requests", "matched", "impressions", "clicks"} {
				summary[metric] = int64(numberValue(summary[metric])) + int64(numberValue(row[metric]))
			}
			revenue := numberValue(row["revenue"])
			summary["revenue"] = numberValue(summary["revenue"]) + revenue
			row["revenue"] = math.Round(revenue*1e6) / 1e6
		}
		row["matchRate"] = ratio(numberValue(row["matched"])*100, numberValue(row["requests"]))
		row["clickRate"] = ratio(numberValue(row["clicks"])*100, numberValue(row["impressions"]))
		row["ecpm"] = ratio(numberValue(row["revenue"])*1000, numberValue(row["impressions"]))
	}
	domain := mappedDomainSQL("revenue_facts")
	if ready {
		domain = "domain"
	}
	top, err := queryMaps(a.db, "SELECT "+domain+" url,SUM(impressions) impressions,ROUND(SUM("+factor+"),6) revenue FROM "+source+" WHERE "+where+" GROUP BY 1 ORDER BY revenue DESC LIMIT 10", args...)
	if err != nil {
		a.dashboardFailure(w, err)
		return
	}
	topMS := time.Since(started) - sumMS - trendMS
	channelRevenue := numberValue(summary["revenue"])
	if !channel {
		settledWhere := strings.ReplaceAll(strings.ReplaceAll(where, "report_date", "rf.report_date"), "channel_id", "rf.channel_id")
		settledSQL := "SELECT COALESCE(SUM(" + settledRevenueSQL("rf") + "),0) value FROM revenue_facts rf WHERE " + settledWhere
		if ready {
			settledSQL = "SELECT COALESCE(SUM(settled_revenue),0) value FROM " + source + " WHERE " + where
		}
		settled, err := firstMap(a.db, settledSQL, args...)
		if err != nil {
			a.dashboardFailure(w, err)
			return
		}
		channelRevenue = numberValue(settled["value"])
	}
	settlementMS := time.Since(started) - sumMS - trendMS - topMS
	var lastSync sql.NullString
	lastSyncSQL := "SELECT MAX(value) FROM (SELECT MAX(created_at) value FROM import_runs UNION ALL SELECT MAX(finished_at) value FROM soap_sync_runs WHERE status='success') sync_times"
	if restOnly {
		lastSyncSQL = "SELECT MAX(finished_at) FROM soap_sync_runs WHERE status='success'"
	}
	_ = a.db.QueryRowContext(r.Context(), lastSyncSQL).Scan(&lastSync)
	var last any
	if lastSync.Valid {
		last = lastSync.String
	}
	if !channel {
		if !ready {
			grouped := "SELECT account,report_date,SUM(revenue) revenue FROM revenue_facts WHERE " + where + " GROUP BY account,report_date"
			upstream, queryErr := firstMap(a.db, "SELECT COALESCE(SUM(rf.revenue*("+upstreamShareSQL("rf")+")/100.0),0) value FROM ("+grouped+") rf", args...)
			if queryErr != nil {
				a.dashboardFailure(w, queryErr)
				return
			}
			summary["upstreamSettlement"] = upstream["value"]
		}
		summary["platformProfit"] = numberValue(summary["upstreamSettlement"]) - channelRevenue
	}
	summary["channelRevenue"] = channelRevenue
	if numberValue(summary["requests"]) > 0 {
		summary["matchRate"] = numberValue(summary["matched"]) * 100 / numberValue(summary["requests"])
	} else {
		summary["matchRate"] = float64(0)
	}
	w.Header().Set("Server-Timing", fmt.Sprintf("summary;dur=%.1f,trend;dur=%.1f,top;dur=%.1f,settlement;dur=%.1f",
		float64(sumMS.Microseconds())/1000, float64(trendMS.Microseconds())/1000, float64(topMS.Microseconds())/1000, float64(settlementMS.Microseconds())/1000))
	writeJSON(w, 200, map[string]any{"ok": true, "summary": summary, "trend": trend, "topUrls": top, "lastSync": last})
}

func (a *app) dashboardFailure(w http.ResponseWriter, err error) {
	log.Printf("dashboard_query_failed: %v", err)
	writeError(w, 500, "internal_error")
}

func (a *app) initializeDashboardDaily() error {
	var legacyDaily, legacyRest bool
	if !mysqlBackend {
		_, err := a.db.Exec("CREATE TABLE IF NOT EXISTS dashboard_daily (report_date TEXT NOT NULL,channel_id INTEGER NOT NULL,domain TEXT NOT NULL,requests INTEGER NOT NULL,matched_requests INTEGER NOT NULL,impressions INTEGER NOT NULL,clicks INTEGER NOT NULL,revenue REAL NOT NULL,upstream_revenue REAL NOT NULL DEFAULT 0,settled_revenue REAL NOT NULL,PRIMARY KEY(report_date,channel_id,domain)) WITHOUT ROWID")
		if err != nil {
			return err
		}
		_, err = a.db.Exec("CREATE TABLE IF NOT EXISTS dashboard_rest_daily (report_date TEXT NOT NULL,channel_id INTEGER NOT NULL,network_code TEXT NOT NULL,domain TEXT NOT NULL,requests INTEGER NOT NULL,matched_requests INTEGER NOT NULL,impressions INTEGER NOT NULL,clicks INTEGER NOT NULL,revenue REAL NOT NULL,upstream_revenue REAL NOT NULL DEFAULT 0,settled_revenue REAL NOT NULL,PRIMARY KEY(report_date,channel_id,network_code,domain)) WITHOUT ROWID")
		if err != nil {
			return err
		}
		legacyDaily, err = a.ensureDashboardUpstreamColumn("dashboard_daily")
		if err != nil {
			return err
		}
		legacyRest, err = a.ensureDashboardUpstreamColumn("dashboard_rest_daily")
		if err != nil {
			return err
		}
	}
	var daily, facts int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM dashboard_daily").Scan(&daily); err != nil {
		return err
	}
	if err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM revenue_facts)").Scan(&facts); err != nil {
		return err
	}
	if (daily == 0 || legacyDaily) && facts > 0 {
		if err := a.refreshDashboardDaily(0, "", ""); err != nil {
			return err
		}
	} else {
		a.dailyReady.Store(true)
	}
	var restDaily, restFacts int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM dashboard_rest_daily").Scan(&restDaily); err != nil {
		return err
	}
	if err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM revenue_facts WHERE source_file LIKE 'gam-rest:%')").Scan(&restFacts); err != nil {
		return err
	}
	if (restDaily == 0 || legacyRest) && restFacts > 0 {
		return a.refreshDashboardRestDaily(0, "", "")
	}
	a.restDailyReady.Store(true)
	return nil
}

func (a *app) ensureDashboardUpstreamColumn(table string) (bool, error) {
	columns, err := queryMaps(a.db, "PRAGMA table_info("+table+")")
	if err != nil {
		return false, err
	}
	for _, column := range columns {
		if importString(column["name"]) == "upstream_revenue" {
			return false, nil
		}
	}
	_, err = a.db.Exec("ALTER TABLE " + table + " ADD COLUMN upstream_revenue REAL NOT NULL DEFAULT 0")
	return err == nil, err
}

func (a *app) refreshDashboardDaily(channelID int64, start, end string) error {
	return a.refreshDashboardTable("dashboard_daily", channelID, start, end, false)
}

func (a *app) refreshDashboardRestDaily(channelID int64, start, end string) error {
	return a.refreshDashboardTable("dashboard_rest_daily", channelID, start, end, true)
}

func (a *app) refreshDashboardTable(table string, channelID int64, start, end string, restOnly bool) error {
	scoped := channelID > 0 && validDate(start) && validDate(end)
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	where := ""
	var args []any
	if scoped {
		if _, err = tx.Exec("DELETE FROM "+table+" WHERE channel_id=? AND report_date BETWEEN ? AND ?", channelID, start, end); err != nil {
			return err
		}
		where = " WHERE rf.channel_id=? AND rf.report_date BETWEEN ? AND ?"
		args = []any{channelID, start, end}
	} else if _, err = tx.Exec("DELETE FROM " + table); err != nil {
		return err
	}
	if restOnly {
		if where == "" {
			where = " WHERE rf.source_file LIKE 'gam-rest:%'"
		} else {
			where += " AND rf.source_file LIKE 'gam-rest:%'"
		}
	}
	domain := mappedDomainSQL("rf")
	columns := "report_date,channel_id,domain,requests,matched_requests,impressions,clicks,revenue,upstream_revenue,settled_revenue"
	group := "1,2,3"
	selectFields := "rf.report_date,rf.channel_id," + domain
	if restOnly {
		network := "CASE WHEN instr(substr(rf.source_file,10),':')>0 THEN substr(rf.source_file,10,instr(substr(rf.source_file,10),':')-1) ELSE substr(rf.source_file,10) END"
		columns = "report_date,channel_id,network_code,domain,requests,matched_requests,impressions,clicks,revenue,upstream_revenue,settled_revenue"
		group = "1,2,3,4"
		selectFields = "rf.report_date,rf.channel_id," + network + "," + domain
	}
	source := "revenue_facts"
	if mysqlBackend {
		source = "adx_unit_daily"
	}
	query := "INSERT INTO " + table + "(" + columns + ") " +
		"SELECT " + selectFields + ",SUM(rf.requests),SUM(rf.matched_requests),SUM(rf.impressions),SUM(rf.clicks),SUM(rf.revenue),SUM(rf.revenue*(" + upstreamShareSQL("rf") + ")/100.0),SUM(" + settledRevenueSQL("rf") + ") FROM " + source + " rf" + where +
		" GROUP BY " + group
	if _, err = tx.Exec(query, args...); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if restOnly {
		a.restDailyReady.Store(true)
	} else {
		a.dailyReady.Store(true)
	}
	return nil
}

func (a *app) refreshDailySafely(channelID int64, start, end string) {
	a.invalidateReportCache()
	defer a.invalidateReportCache()
	if err := a.refreshDashboardDaily(channelID, start, end); err != nil {
		a.dailyReady.Store(false)
		log.Printf("dashboard_daily_refresh_failed: %v", err)
	}
	if err := a.refreshDashboardRestDaily(channelID, start, end); err != nil {
		a.restDailyReady.Store(false)
		log.Printf("dashboard_rest_daily_refresh_failed: %v", err)
	}
}

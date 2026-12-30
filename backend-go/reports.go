package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var reportDimensions = map[string]string{
	"date": "rf.report_date", "hour": "rf.hour", "url": mappedDomainSQL("rf"),
	"country": "rf.country", "adUnit": "rf.ad_unit", "adUnitId": "rf.ad_unit_id",
	"account": "rf.account", "channel": "COALESCE(c.id,0)",
	"advertiser": "COALESCE(NULLIF(sa.advertiser,''),ua.advertiser,'')", "bd": "COALESCE(NULLIF(sa.bd,''),ua.bd,'')",
}

var reportMetrics = map[string]bool{
	"requests": true, "matchedRequests": true, "impressions": true, "clicks": true,
	"revenue": true, "matchRate": true, "impressionRate": true, "clickRate": true,
	"ecpm": true, "adjustedEcpm": true, "upstreamRevenue": true, "channelRevenue": true,
	"grossProfit": true, "upstreamSharePercent": true, "channelSharePercent": true,
}

// Only apply the account's full-month statement deduction. Revenue already
// reflects daily revisions. Never project a partial statement onto a mixed group.
func adjustedRevenueSQL(revenue, impressions, gam string) string {
	active := "((" + revenue + ")<>0 OR (" + impressions + ")<>0)"
	return ",MAX(CASE WHEN " + gam + " THEN 1 ELSE 0 END) hasGam" +
		",MAX(CASE WHEN " + gam + " THEN 0 ELSE 1 END) hasImport" +
		",MAX(CASE WHEN ps.gross IS NOT NULL AND " + active + " THEN 1 ELSE 0 END) hasStatement" +
		",CASE WHEN MAX(CASE WHEN ps.gross IS NULL AND " + active + " THEN 1 ELSE 0 END)=0 THEN SUM((" + revenue + ")*(ps.gross-ps.monthly_deduction)*1.0000000000/NULLIF(ps.gross,0)) END adjustedRevenue"
}

// A payment statement covers a network and month, never an individual site.
func reportBasis(row map[string]any, impressions float64, admin bool) {
	gam, imported := numberValue(row["hasGam"]) > 0, numberValue(row["hasImport"]) > 0
	switch {
	case gam && imported:
		row["dataSource"] = "mixed"
	case gam:
		row["dataSource"] = "gam"
	default:
		row["dataSource"] = "import"
	}
	row["incomeBasis"] = "raw"
	if admin {
		row["incomeBasis"] = "reported"
	}
	row["adjustedEcpm"] = nil
	switch {
	case impressions <= 0:
		row["allocationStatus"] = "no_impressions"
	case row["adjustedRevenue"] != nil:
		row["adjustedEcpm"] = numberValue(row["adjustedRevenue"]) * 1000 / impressions
		row["allocationStatus"] = "allocated"
	case numberValue(row["hasStatement"]) > 0:
		row["allocationStatus"] = "partial"
	case gam:
		// Before a payment statement exists, expose the latest GAM snapshot
		// as an estimate. It must remain visibly distinct from settled data.
		row["adjustedEcpm"] = numberValue(row["revenue"]) * 1000 / impressions
		row["allocationStatus"] = "estimated"
	case !gam:
		row["allocationStatus"] = "unmatched"
	default:
		row["allocationStatus"] = "missing"
	}
	for _, key := range []string{"hasGam", "hasImport", "hasStatement", "adjustedRevenue"} {
		delete(row, key)
	}
}

func reportRatio(numerator, denominator float64) any {
	if denominator <= 0 {
		return nil
	}
	return numerator / denominator
}

func selectedKeys(raw string, defaults string, allowed map[string]bool) []string {
	if raw == "" {
		raw = defaults
	}
	seen := make(map[string]bool)
	keys := make([]string, 0)
	for _, key := range strings.Split(raw, ",") {
		if allowed[key] && !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys
}

func dimensionKeys(raw string) []string {
	allowed := make(map[string]bool, len(reportDimensions))
	for key := range reportDimensions {
		allowed[key] = true
	}
	return selectedKeys(raw, "date,url", allowed)
}

func validPage(raw string, fallback, maximum int) (int, bool) {
	if raw == "" {
		return fallback, true
	}
	n, err := strconv.Atoi(raw)
	return n, err == nil && n >= 1 && n <= maximum
}

var labelledDomain = regexp.MustCompile("(?i)(?:^|[_-])lb-((?:[a-z0-9](?:[a-z0-9-]*\\.)+)[a-z]{2,})(?:$|[-_])")
var embeddedDomain = regexp.MustCompile("(?i)(?:^|[-_])((?:[a-z0-9](?:[a-z0-9-]*\\.)+)[a-z]{2,})(?:$|[-_])")

func normalizedDomain(raw string) string {
	raw = strings.TrimSpace(raw)
	if parsed, err := url.Parse(raw); err == nil && parsed.Hostname() != "" {
		return strings.ToLower(parsed.Hostname())
	}
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	return strings.ToLower(strings.Split(raw, "/")[0])
}

func domainFromAdUnit(value string) string {
	value = gamNameNumberSuffix.ReplaceAllString(value, "")
	if match := labelledDomain.FindStringSubmatch(value); len(match) > 1 {
		return normalizedDomain(match[1])
	}
	if match := embeddedDomain.FindStringSubmatch(value); len(match) > 1 {
		return normalizedDomain(match[1])
	}
	return ""
}

func domainInfo(raw string) (string, string, string) {
	domain := normalizedDomain(raw)
	parts := strings.Split(domain, ".")
	suffix := 2
	if len(parts) > 2 {
		last := strings.Join(parts[len(parts)-2:], ".")
		if last == "co.uk" || last == "com.cn" || last == "com.au" || last == "co.jp" || last == "co.kr" {
			suffix = 3
		}
	}
	main := domain
	if len(parts) >= suffix {
		main = strings.Join(parts[len(parts)-suffix:], ".")
	}
	if domain != "" && domain == main {
		return domain, main, "主域名"
	}
	return domain, main, "子域名"
}

func (a *app) reports(w http.ResponseWriter, r *http.Request)       { a.serveReports(w, r, false) }
func (a *app) reportsExport(w http.ResponseWriter, r *http.Request) { a.serveReports(w, r, true) }

const namedReportUnit = "LOWER(TRIM(rf.ad_unit)) <> 'default'"

func (a *app) serveReports(w http.ResponseWriter, r *http.Request, export bool) {
	started := time.Now()
	q := r.URL.Query()
	dimensions := dimensionKeys(q.Get("dimensions"))
	if len(dimensions) == 0 || len(dimensions) > 10 {
		writeError(w, 400, "invalid_report_dimensions")
		return
	}
	u := currentUser(r)
	isAdmin := u.Role == "admin"
	if !isAdmin && (u.Role != "channel" || !u.ChannelID.Valid || u.ChannelID.Int64 < 1 || (q.Has("channelId") && q.Get("channelId") != strconv.FormatInt(u.ChannelID.Int64, 10))) {
		writeError(w, 403, "channel_scope_forbidden")
		return
	}
	for _, key := range dimensions {
		if !isAdmin && (key == "channel" || key == "advertiser" || key == "bd" || key == "adUnitId") {
			writeError(w, 403, "report_dimension_forbidden")
			return
		}
	}
	if !isAdmin && q.Get("adUnitId") != "" {
		writeError(w, 403, "report_filter_forbidden")
		return
	}
	if !isAdmin && (q.Get("advertiser") != "" || q.Get("bd") != "") {
		writeError(w, 403, "report_filter_forbidden")
		return
	}
	ledger := supportsDailyLedger(q, dimensions)
	baseline, valid := validPage(q.Get("baselineDay"), 1, 30)
	if !valid {
		writeError(w, 400, "invalid_baseline_day")
		return
	}
	ledgerSorts := map[string]string{
		"firstRevenue":    "CASE WHEN baselineCount>0 THEN firstRevenue END",
		"rollbackRevenue": "CASE WHEN comparedCount>0 THEN rollbackRevenue END",
		"recoveryRevenue": "CASE WHEN comparedCount>0 THEN comparableDelta+rollbackRevenue END",
		"diffAmount":      "CASE WHEN comparedCount>0 THEN comparableDelta END",
		"dataStatus":      "CASE WHEN lockedCount=ledgerCount THEN 3 WHEN lockedCount>0 THEN 2 WHEN rollbackRevenue>0 THEN 1 ELSE 0 END",
	}
	sortBy, sortDir := q.Get("sortBy"), q.Get("sortDir")
	if sortBy != "" || sortDir != "" {
		if (!reportMetrics[sortBy] && (!ledger || ledgerSorts[sortBy] == "")) || (sortDir != "asc" && sortDir != "desc") {
			writeError(w, 400, "invalid_report_sort")
			return
		}
		if !isAdmin && (sortBy == "upstreamRevenue" || sortBy == "grossProfit" || sortBy == "upstreamSharePercent" || sortBy == "channelSharePercent") {
			writeError(w, 403, "report_sort_forbidden")
			return
		}
	}
	start, end := reportRange(r)
	if start > end {
		writeError(w, 400, "invalid_report_range")
		return
	}
	page, ok := validPage(q.Get("page"), 1, 100000)
	if !ok {
		writeError(w, 400, "invalid_report_page")
		return
	}
	requested, ok := validPage(q.Get("pageSize"), 50, 50000)
	if !ok {
		writeError(w, 400, "invalid_report_page")
		return
	}
	pageSize := requested
	if export {
		pageSize = 50001
	} else if pageSize > 200 {
		pageSize = 200
	}
	where := []string{"rf.report_date BETWEEN ? AND ?"}
	unitDetail := slices.Contains(dimensions, "adUnit") || slices.Contains(dimensions, "adUnitId") || q.Get("adUnit") != "" || q.Get("adUnitId") != ""
	args := []any{start, end}
	addExact := func(expression, value string) {
		if strings.TrimSpace(value) != "" {
			where = append(where, expression+"=?"+noCaseSQL)
			args = append(args, strings.TrimSpace(value))
		}
	}
	if !isAdmin {
		where = append(where, channelDomainScopeSQL("rf", u.ChannelID.Int64))
	} else if raw := q.Get("channelId"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			writeError(w, 400, "invalid_channel_id")
			return
		}
		where = append(where, "c.id=?")
		args = append(args, id)
	}
	switch q.Get("source") {
	case "", "all":
	case "rest":
		where = append(where, "rf.source_file LIKE 'gam-rest:%'")
	default:
		writeError(w, 400, "invalid_report_source")
		return
	}
	account := q.Get("account")
	if account == "" {
		account = q.Get("upstreamAccount")
	}
	addExact("rf.account", account)
	addExact("rf.ad_unit", q.Get("adUnit"))
	addExact("rf.ad_unit_id", q.Get("adUnitId"))
	addExact("rf.country", q.Get("country"))
	addExact(reportDimensions["advertiser"], q.Get("advertiser"))
	addExact(reportDimensions["bd"], q.Get("bd"))
	if mode := q.Get("domainMatch"); mode != "" && mode != "exact" && mode != "contains" {
		writeError(w, 400, "invalid_report_domain_match")
		return
	}
	domain, domainArgs, domainErr := reportDomainCondition(q.Get("domain"), q.Get("domainMatch"))
	if domainErr != nil {
		writeError(w, 400, domainErr.Error())
		return
	}
	if domain != "" {
		where = append(where, domain)
		args = append(args, domainArgs...)
	}
	if isAdmin && q.Get("currentLinks") == "1" {
		// Never suppress billable activity or move it to another network.
		where = append(where, "(rf.revenue<>0 OR rf.impressions<>0 OR rf.clicks<>0 OR "+currentLinkSQL(factNetworkSQL("rf"), "rf.domain")+")")
	}
	if raw := q.Get("hour"); raw != "" {
		hour, err := strconv.Atoi(raw)
		if err != nil || hour < 0 || hour > 23 {
			writeError(w, 400, "invalid_report_hour")
			return
		}
		where = append(where, "rf.hour=?")
		args = append(args, hour)
	}
	if raw, present := q["drill"]; present {
		var drill map[string]any
		if len(raw) == 0 || json.Unmarshal([]byte(raw[0]), &drill) != nil || drill == nil || len(drill) > 10 {
			writeError(w, 400, "invalid_report_drill")
			return
		}
		for key, value := range drill {
			unitDetail = unitDetail || key == "adUnit" || key == "adUnitId"
			expression, allowed := reportDimensions[key]
			if !allowed || (!isAdmin && (key == "channel" || key == "advertiser" || key == "bd" || key == "adUnitId")) {
				writeError(w, 400, "invalid_report_drill")
				return
			}
			if value == nil {
				where = append(where, expression+" IS NULL")
				continue
			}
			switch value.(type) {
			case string, float64:
			default:
				writeError(w, 400, "invalid_report_drill")
				return
			}
			if len(fmt.Sprint(value)) > 500 {
				writeError(w, 400, "invalid_report_drill")
				return
			}
			where = append(where, expression+"=?")
			args = append(args, value)
		}
	}
	selects, groups := make([]string, 0, len(dimensions)), make([]string, 0, len(dimensions))
	if unitDetail {
		where = append(where, namedReportUnit)
	}
	for _, key := range dimensions {
		expression := reportDimensions[key]
		if key == "channel" {
			selects = append(selects, "COALESCE(c.id,0) AS channelId,COALESCE(c.name,'待分配') AS channel")
		} else {
			selects = append(selects, expression+" AS "+key)
		}
		groups = append(groups, strconv.Itoa(len(groups)+1))
		if key == "channel" {
			groups = append(groups, strconv.Itoa(len(groups)+1))
		}
	}
	visible := "grossRevenue"
	channelRevenueExpression := settledRevenueSQL("rf")
	if !isAdmin {
		visible = "channelRevenue"
		channelRevenueExpression = settledRevenueForChannelSQL("rf", u.ChannelID.Int64)
	}
	rateSQL := map[string]string{
		"requests": "requests", "matchedRequests": "matchedRequests", "impressions": "impressions", "clicks": "clicks",
		"revenue": visible, "upstreamRevenue": "upstreamRevenue", "channelRevenue": "channelRevenue",
		"grossProfit": "upstreamRevenue-channelRevenue", "upstreamSharePercent": "upstreamSharePercent", "channelSharePercent": "channelSharePercent",
		"matchRate":      "matchedRequests*100.0/NULLIF(requests,0)",
		"impressionRate": "impressions*100.0/NULLIF(matchedRequests,0)",
		"clickRate":      "clicks*100.0/NULLIF(impressions,0)",
		"ecpm":           visible + "*1000.0/NULLIF(impressions,0)",
		"adjustedEcpm":   "adjustedRevenue*1000.0/NULLIF(impressions,0)",
	}
	metricWhere := make([]string, 0)
	metricArgs := make([]any, 0)
	for key, expression := range rateSQL {
		capitalized := strings.ToUpper(key[:1]) + key[1:]
		for _, bound := range []struct{ name, op string }{{"min", ">="}, {"max", "<="}} {
			if raw := q.Get(bound.name + capitalized); raw != "" {
				if !isAdmin && (key == "upstreamRevenue" || key == "grossProfit" || key == "upstreamSharePercent" || key == "channelSharePercent") {
					writeError(w, 403, "report_filter_forbidden")
					return
				}
				threshold, err := strconv.ParseFloat(raw, 64)
				if err != nil || math.IsNaN(threshold) || math.IsInf(threshold, 0) {
					writeError(w, 400, "invalid_report_metric_filter")
					return
				}
				metricWhere = append(metricWhere, expression+" "+bound.op+" ?")
				metricArgs = append(metricArgs, threshold)
			}
		}
	}
	adminAggregates := ",ROUND(SUM(rf.revenue),6) grossRevenue"
	source := "revenue_facts rf"
	var sourceArgs []any
	if mysqlBackend {
		source, sourceArgs = groupedReportSource(q, dimensions, start, end)
		// This report needs neither the original row-weighted admin rates
		// nor country, hour or unit ID. Keep the unit name for share rules.
		if ledger && !isAdmin {
			source = "(SELECT u.*, '' ad_unit_id, 1 factRows FROM adx_unit_daily u WHERE u.report_date BETWEEN ? AND ?) rf"
			sourceArgs = []any{start, end}
		}
	}
	if isAdmin {
		upstream := upstreamShareSQL("rf")
		upstreamAverage := "AVG(" + upstream + ")"
		channelAverage := "AVG(" + channelRuleShareSQL("rf") + ")"
		if mysqlBackend {
			upstreamAverage = weightedShareSQL(upstream)
			channelAverage = weightedShareSQL(channelRuleShareSQL("rf"))
		}
		adminAggregates += ",ROUND(SUM(rf.revenue*(" + upstream + ")/100.0),6) upstreamRevenue," +
			"ROUND(" + upstreamAverage + ",2) upstreamSharePercent,ROUND(" + channelAverage + ",2) channelSharePercent"
	}
	// Unassigned links still carry a source FK. Show and filter by settlement owner.
	channelJoin := ""
	if isAdmin && (slices.Contains(dimensions, "channel") || q.Get("channelId") != "" || q.Get("drill") != "") {
		channelJoin = " LEFT JOIN channels c ON c.id=" + factSettlementOwnerSQL("rf") + " AND c.status NOT IN ('sync_only','deleted')"
	}
	if mysqlBackend && isAdmin {
		channelJoin = " LEFT JOIN link_metadata assignment ON assignment.network_code=" + factNetworkSQL("rf") + " AND assignment.domain=rf.domain AND assignment.channel_assigned=1" + channelJoin
	}
	includeSummary := !export && q.Get("summary") == "1"
	statementJoin := " LEFT JOIN adx_payment_statements ps ON ps.network_code=" + factNetworkSQL("rf") + " AND ps.bill_month=SUBSTR(rf.report_date,1,7) AND ps.gross>0 AND ps.monthly_deduction BETWEEN 0 AND ps.gross "
	// The report's visible revenue is the raw linked-site income for both
	// roles. Channel settlement shares are calculated in billing, separately.
	visibleRevenue := "rf.revenue"
	summaryAggregate := ""
	if includeSummary {
		// Round once after summing all qualifying groups, never per page or per link.
		summaryAggregate = ",SUM(" + visibleRevenue + ") summaryAmount"
	}
	grouped := "WITH grouped AS (SELECT " + strings.Join(selects, ",") + ",MAX(rf.report_date) sortDate," +
		"SUM(rf.requests) requests,SUM(rf.matched_requests) matchedRequests,SUM(rf.impressions) impressions,SUM(rf.clicks) clicks," +
		"ROUND(SUM(" + channelRevenueExpression + "),6) channelRevenue" + adminAggregates + summaryAggregate + adjustedRevenueSQL(visibleRevenue, "rf.impressions", "rf.source_file LIKE 'gam-rest:%'") + " " +
		"FROM " + source + channelJoin + statementJoin + " LEFT JOIN upstream_accounts ua ON ua.account_key=rf.account LEFT JOIN soap_accounts sa ON sa.id=ua.soap_account_id " +
		"WHERE " + strings.Join(where, " AND ") + " GROUP BY " + strings.Join(groups, ",") + ") "
	if ledger {
		source = ledgerReportSource(source)
		sourceArgs = append([]any{start, end}, append(sourceArgs, start, end)...)
		from := " FROM " + source + channelJoin + " LEFT JOIN upstream_accounts ua ON ua.account_key=rf.account LEFT JOIN soap_accounts sa ON sa.id=ua.soap_account_id WHERE " + strings.Join(where, " AND ")
		grouped = linkReportSQL(dimensions, selects, groups, from, channelRevenueExpression, isAdmin, includeSummary, u.ChannelID.Int64, baseline)
	}
	if mysqlBackend && isAdmin {
		// Resolve the unique settlement link once per row. The joins, payout
		// rules and weighted share columns all use the same effective owner.
		grouped = strings.ReplaceAll(grouped, factSettlementOwnerSQL("rf"), "(CASE WHEN assignment.network_code IS NULL THEN rf.channel_id WHEN assignment.channel_start_date>rf.report_date THEN 0 ELSE COALESCE(assignment.channel_id,0) END)")
	}
	grouped += "SELECT grouped.*,COUNT(*) OVER() totalRows"
	if includeSummary {
		grouped += ",SUM(requests) OVER() totalRequests,SUM(matchedRequests) OVER() totalMatched,SUM(impressions) OVER() totalImpressions,ROUND(SUM(summaryAmount) OVER(),6) totalRevenue"
		if ledger {
			grouped += ",SUM(comparedCount) OVER() totalCompared,SUM(comparableDelta) OVER() totalDelta,SUM(firstRevenue) OVER() totalFirst,SUM(rollbackRevenue) OVER() totalRollback,SUM(ledgerCount) OVER() totalLedger,SUM(baselineCount) OVER() totalBaseline,SUM(lockedCount) OVER() totalLocked"
		}
	}
	grouped += " FROM grouped"
	if len(metricWhere) > 0 {
		grouped += " WHERE " + strings.Join(metricWhere, " AND ")
	}
	order := "sortDate DESC," + visible + " DESC"
	if sortBy != "" {
		expression := rateSQL[sortBy]
		if expr := ledgerSorts[sortBy]; expr != "" {
			expression = expr
		}
		order = "(" + expression + ") " + strings.ToUpper(sortDir) + "," + order
		if sortBy == "ecpm" || sortBy == "clickRate" || sortBy == "matchRate" || sortBy == "impressionRate" || sortBy == "firstRevenue" || sortBy == "rollbackRevenue" || sortBy == "adjustedEcpm" || sortBy == "recoveryRevenue" || sortBy == "diffAmount" {
			order = "CASE WHEN (" + expression + ") IS NULL THEN 1 ELSE 0 END," + order
		}
	}
	for _, key := range dimensions {
		order += "," + key + " ASC"
	}
	grouped += " ORDER BY " + order + " LIMIT ? OFFSET ?"
	args = append(args, metricArgs...)
	offset := (page - 1) * pageSize
	if export {
		offset = 0
	}
	args = append(args, pageSize, offset)
	args = append(sourceArgs, args...)
	resultRows, err := a.db.QueryContext(r.Context(), grouped, args...)
	var rows []map[string]any
	if err == nil {
		rows, err = scanMaps(resultRows)
	}
	if err != nil {
		log.Printf("reports_query_failed: %v", err)
		writeError(w, 500, "internal_error")
		return
	}
	items := make([]map[string]any, 0, len(rows))
	archivedUnits, archivedErr := a.reportArchivedUnits(r.Context())
	if archivedErr != nil {
		log.Printf("report_archived_units_lookup_failed: %v", archivedErr)
		archivedUnits = map[string]archivedReportUnit{}
	}
	var total int64
	var summary map[string]any
	for _, row := range rows {
		if includeSummary {
			if total == 0 {
				summary = map[string]any{"requests": numberValue(row["totalRequests"]), "matchedRequests": numberValue(row["totalMatched"]), "impressions": numberValue(row["totalImpressions"]), "revenue": numberValue(row["totalRevenue"])}
				if ledger {
					summary["comparedCount"] = row["totalCompared"]
					summary["comparableDelta"] = row["totalDelta"]
					summary["firstRevenue"] = row["totalFirst"]
					summary["rollbackRevenue"] = row["totalRollback"]
					summary["ledgerCount"] = row["totalLedger"]
					summary["baselineCount"] = row["totalBaseline"]
					summary["lockedCount"] = row["totalLocked"]
					reportLedgerFields(summary, numberValue(row["totalRevenue"]))
				}
			}
			for _, key := range []string{"totalRequests", "totalMatched", "totalImpressions", "totalRevenue", "totalCompared", "totalDelta", "totalFirst", "totalRollback", "totalLedger", "totalBaseline", "totalLocked", "summaryAmount"} {
				delete(row, key)
			}
		}
		if total == 0 {
			total = int64(numberValue(row["totalRows"]))
		}
		gross := numberValue(row["grossRevenue"])
		rawURL, hasURL := row["url"]
		delete(row, "grossRevenue")
		delete(row, "sortDate")
		delete(row, "totalRows")
		revenue := gross
		if !isAdmin {
			// Channel reports show the linked site's raw GAM income. Settlement
			// shares remain available in billing and admin-only settlement views.
			revenue = gross
		}
		lookup := fmt.Sprint(rawURL)
		if rawURL == nil || lookup == "" {
			lookup = domainFromAdUnit(fmt.Sprint(row["adUnit"]))
		}
		domain, main, kind := domainInfo(lookup)
		if rawURL == nil || rawURL == "" {
			row["url"] = domain
		}
		if hasURL {
			row["rawUrl"] = rawURL
		}
		row["mainDomain"] = main
		row["domainType"] = kind
		if ledger {
			reportLedgerFields(row, revenue)
			row["baselineDay"] = baseline
		}
		if _, present := row["adUnit"]; present {
			row["adUnitArchived"] = isArchivedReportUnit(row, archivedUnits)
		}
		row["revenue"] = revenue
		impressions, matched, requests, clicks := numberValue(row["impressions"]), numberValue(row["matchedRequests"]), numberValue(row["requests"]), numberValue(row["clicks"])
		row["ecpm"] = reportRatio(revenue*1000, impressions)
		reportBasis(row, impressions, isAdmin)
		row["matchRate"] = reportRatio(matched*100, requests)
		row["impressionRate"] = reportRatio(impressions*100, matched)
		row["clickRate"] = reportRatio(clicks*100, impressions)
		if isAdmin {
			row["grossProfit"] = numberValue(row["upstreamRevenue"]) - numberValue(row["channelRevenue"])
		} else {
			delete(row, "upstreamRevenue")
			delete(row, "upstreamSharePercent")
			delete(row, "channelSharePercent")
		}
		items = append(items, row)
	}
	if export {
		if len(rows) > 50000 {
			writeError(w, 413, "report_export_too_large")
			return
		}
		metrics := selectedKeys(q.Get("metrics"), "requests,matchedRequests,impressions,clicks,revenue,matchRate,impressionRate,clickRate,ecpm", reportMetrics)
		columns := append(append([]string{}, dimensions...), metrics...)
		if !isAdmin {
			columns = append([]string{}, dimensions...)
			for _, key := range metrics {
				if key != "upstreamRevenue" && key != "grossProfit" && key != "upstreamSharePercent" && key != "channelSharePercent" {
					columns = append(columns, key)
				}
			}
		}
		if ledger && q.Get("ledger") == "1" {
			columns = append(columns, "firstRevenue", "diffAmount", "rollbackRevenue", "postRollbackRevenue", "dataStatus")
			if q.Has("baselineDay") {
				columns = append(columns, "baselineDay")
			}
			if q.Get("breakdown") == "1" {
				columns = append(columns, "recoveryRevenue", "uncomparedAmount")
			}
		}
		headers := slices.Clone(columns)
		if q.Get("basis") == "1" {
			columns = append(columns, "dataSource", "incomeBasis")
			if i := slices.Index(headers, "adjustedEcpm"); i >= 0 {
				headers[i] = "allocatedEcpm"
				columns = append(columns, "allocationStatus")
			}
			headers = append(headers, columns[len(headers):]...)
		}
		var output bytes.Buffer
		output.Write([]byte{0xef, 0xbb, 0xbf})
		output.WriteString(strings.Join(headers, ","))
		for _, item := range items {
			output.WriteString("\r\n")
			for i, key := range columns {
				if i > 0 {
					output.WriteByte(',')
				}
				value := ""
				if item[key] != nil {
					value = fmt.Sprint(item[key])
					// Preserve the existing public magnitude. The new UI export
					// uses signed changes so a spreadsheet can sum the columns.
					if key == "rollbackRevenue" && q.Get("breakdown") == "1" && numberValue(item[key]) > 0 {
						value = "-" + value
					}
				}
				if reportDimensions[key] != "" {
					trimmed := strings.TrimLeft(value, " \t")
					if len(trimmed) > 0 && strings.Contains("=+@-", trimmed[:1]) {
						value = "'" + value
					}
				}
				output.WriteString("\"" + strings.ReplaceAll(value, "\"", "\"\"") + "\"")
			}
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=adx-report.csv")
		w.WriteHeader(200)
		_, _ = w.Write(output.Bytes())
		return
	}
	w.Header().Set("Server-Timing", fmt.Sprintf("reports;dur=%.1f", float64(time.Since(started).Microseconds())/1000))
	result := map[string]any{"ok": true, "items": items, "total": total, "page": page, "pageSize": pageSize, "dimensions": dimensions}
	if summary != nil {
		result["summary"] = summary
	}
	writeJSON(w, 200, result)
}

func ratio(numerator, denominator float64) float64 {
	if denominator == 0 {
		return 0
	}
	return numerator / denominator
}

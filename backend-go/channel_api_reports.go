package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var channelAPIDimensions = map[string]string{
	"date": "rf.report_date", "hour": "rf.hour", "url": mappedDomainSQL("rf"), "raw_url": "rf.url",
	"country": "rf.country", "account": "rf.account", "ad_unit": "rf.ad_unit", "ad_unit_id": "rf.ad_unit_id",
	"advertiser": "COALESCE(NULLIF(sa.advertiser,''),ua.advertiser,'')", "bd": "COALESCE(NULLIF(sa.bd,''),ua.bd,'')",
	"network_code": factNetworkSQL("rf"),
	"data_source":  "CASE WHEN rf.source_file LIKE 'gam-rest:%' THEN 'gam_rest' ELSE 'import' END",
}
var channelAPIMetrics = []string{"requests", "matched_requests", "impressions", "clicks", "revenue", "match_rate", "click_rate", "impression_rate", "ecpm"}

const channelMetricSQL = "requests,matched_requests,impressions,clicks,ROUND(revenue,6) revenue,CASE WHEN requests>0 THEN ROUND(matched_requests*100.0/requests,6) ELSE 0 END match_rate,CASE WHEN impressions>0 THEN ROUND(clicks*100.0/impressions,6) ELSE 0 END click_rate,CASE WHEN matched_requests>0 THEN ROUND(impressions*100.0/matched_requests,6) ELSE 0 END impression_rate,CASE WHEN impressions>0 THEN ROUND(revenue*1000.0/impressions,6) ELSE 0 END ecpm"
const channelAggregateSQL = "COUNT(*) total,COALESCE(SUM(requests),0) requests,COALESCE(SUM(matched_requests),0) matched_requests,COALESCE(SUM(impressions),0) impressions,COALESCE(SUM(clicks),0) clicks,COALESCE(SUM(revenue),0) revenue"

func (a *app) channelAPIIdentity(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	auth := strings.Fields(r.Header.Get("Authorization"))
	if len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") {
		channelAPIError(w, 401, "invalid_api_key")
		return nil, false
	}
	channel, err := firstMap(a.db, "SELECT id,name,status FROM channels WHERE api_secret_hash=? AND internal_only=0", sha256Hex(auth[1]))
	if err == sql.ErrNoRows {
		channelAPIError(w, 401, "invalid_api_key")
		return nil, false
	}
	if err != nil {
		log.Printf("channel_api_auth_failed: %v", err)
		channelAPIError(w, 503, "service_unavailable")
		return nil, false
	}
	if channel["status"] != "active" {
		channelAPIError(w, 403, "channel_disabled")
		return nil, false
	}
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(channelAPIRateLimit))
	if a.apiLimiter.limited("channel:" + strconv.FormatInt(intMap(channel, "id"), 10)) {
		w.Header().Set("Retry-After", "60")
		channelAPIError(w, 429, "rate_limit_exceeded")
		return nil, false
	}
	return channel, true
}

type channelAPIParams struct {
	start, end          string
	page, size          int
	dimensions, metrics []string
	where               string
	args                []any
	sort, order         string
	legacy              bool
}

func channelAPIKeys(raw string, defaults []string, allowed map[string]bool) ([]string, error) {
	if raw == "" {
		return defaults, nil
	}
	result := []string{}
	seen := map[string]bool{}
	for _, key := range strings.Split(raw, ",") {
		key = strings.TrimSpace(key)
		switch key {
		case "domain":
			key = "url"
		case "adUnit":
			key = "ad_unit"
		case "adUnitId":
			key = "ad_unit_id"
		}
		if !allowed[key] {
			return nil, fmt.Errorf("unsupported_field_%s", key)
		}
		if !seen[key] {
			result = append(result, key)
			seen[key] = true
		}
	}
	return result, nil
}

func parseChannelAPI(q url.Values, channelID int64, legacy bool) (channelAPIParams, error) {
	p := channelAPIParams{start: q.Get("start_date"), end: q.Get("end_date"), legacy: legacy}
	now := time.Now().UTC()
	if p.start == "" {
		p.start = now.AddDate(0, 0, -2).Format(time.DateOnly)
	}
	if p.end == "" {
		p.end = now.Format(time.DateOnly)
	}
	if !validDate(p.start) || !validDate(p.end) || p.start > p.end {
		return p, fmt.Errorf("invalid_date_range")
	}
	start, _ := time.Parse(time.DateOnly, p.start)
	end, _ := time.Parse(time.DateOnly, p.end)
	if end.Sub(start) > 365*24*time.Hour {
		return p, fmt.Errorf("date_range_exceeds_366_days")
	}
	var ok bool
	if p.page, ok = validPage(q.Get("page"), 1, 1000000); !ok {
		return p, fmt.Errorf("invalid_page")
	}
	if p.size, ok = validPage(q.Get("page_size"), 500, 5000); !ok {
		return p, fmt.Errorf("invalid_page_size")
	}
	dimensions := map[string]bool{"channel": true}
	metrics := map[string]bool{}
	for key := range channelAPIDimensions {
		dimensions[key] = true
	}
	for _, key := range channelAPIMetrics {
		metrics[key] = true
	}
	var err error
	p.dimensions, err = channelAPIKeys(q.Get("dimensions"), []string{"date", "url"}, dimensions)
	if err != nil {
		return p, err
	}
	p.metrics, err = channelAPIKeys(q.Get("metrics"), channelAPIMetrics, metrics)
	if err != nil {
		return p, err
	}
	p.sort = q.Get("sort_by")
	if p.sort == "" {
		p.sort = "revenue"
	}
	if !metrics[p.sort] && !containsString(p.dimensions, p.sort) {
		return p, fmt.Errorf("invalid_sort_by")
	}
	p.order = q.Get("sort_order")
	if p.order == "" {
		p.order = "desc"
	}
	if p.order != "asc" && p.order != "desc" {
		return p, fmt.Errorf("invalid_sort_order")
	}
	for _, key := range []string{"channel_id", "channelId"} {
		if q.Has(key) && (len(q[key]) != 1 || q.Get(key) != strconv.FormatInt(channelID, 10)) {
			return p, fmt.Errorf("channel_scope_forbidden")
		}
	}
	where := []string{"rf.report_date BETWEEN ? AND ?", channelAPIFactScope()}
	if legacy || slices.Contains(p.dimensions, "ad_unit") || slices.Contains(p.dimensions, "ad_unit_id") || q.Get("ad_unit") != "" || q.Get("ad_unit_id") != "" {
		where = append(where, namedReportUnit)
	}
	p.args = []any{p.start, p.end, channelID}
	for _, key := range []string{"account", "country", "ad_unit", "ad_unit_id", "raw_url", "advertiser", "bd", "network_code", "data_source", "hour"} {
		if raw := q.Get(key); raw != "" {
			values := strings.Split(raw, ",")
			if len(values) > 50 || len(raw) > 4096 {
				return p, fmt.Errorf("too_many_filter_values")
			}
			placeholders := []string{}
			for _, value := range values {
				value = strings.TrimSpace(value)
				if key == "hour" {
					hour, err := strconv.Atoi(value)
					if err != nil || hour < 0 || hour > 23 {
						return p, fmt.Errorf("invalid_hour")
					}
					p.args = append(p.args, hour)
				} else {
					if key == "data_source" && value != "gam_rest" && value != "import" {
						return p, fmt.Errorf("invalid_data_source")
					}
					p.args = append(p.args, value)
				}
				placeholders = append(placeholders, "?")
			}
			where = append(where, channelAPIDimensions[key]+" IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if source := q.Get("source"); source == "rest" {
		where = append(where, "rf.source_file LIKE 'gam-rest:%'")
	} else if source != "" && source != "all" {
		return p, fmt.Errorf("invalid_source")
	}
	raw := q.Get("domains")
	if raw == "" {
		raw = q.Get("domain")
	}
	if raw != "" {
		values := strings.FieldsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",，;；", r) })
		if len(values) == 0 || len(values) > 50 || len(raw) > 13000 {
			return p, fmt.Errorf("invalid_domains")
		}
		matches := []string{}
		domain := mappedDomainSQL("rf")
		include := q.Get("include_subdomains")
		if include != "" && include != "true" && include != "false" {
			return p, fmt.Errorf("invalid_include_subdomains")
		}
		for _, value := range values {
			normalized, err := gamSiteDomain(value)
			if err != nil {
				return p, fmt.Errorf("invalid_domain")
			}
			clause := "LOWER(" + domain + ")=?"
			p.args = append(p.args, normalized)
			if include == "true" {
				clause = "(" + clause + " OR LOWER(" + domain + ") LIKE ? ESCAPE '!')"
				p.args = append(p.args, "%."+strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(normalized))
			}
			matches = append(matches, clause)
		}
		where = append(where, "("+strings.Join(matches, " OR ")+")")
	}
	p.where = strings.Join(where, " AND ")
	return p, nil
}

func containsString(items []string, key string) bool {
	for _, item := range items {
		if item == key {
			return true
		}
	}
	return false
}

func channelAssignedDomainFilter(q url.Values) (string, []any) {
	raw := q.Get("domains")
	if raw == "" {
		raw = q.Get("domain")
	}
	if raw == "" {
		return "", nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",，;；", r) })
	conditions := make([]string, 0, len(parts))
	args := make([]any, 0, len(parts)*2)
	for _, part := range parts {
		domain, _ := gamSiteDomain(part) // parseChannelAPI validated every domain.
		condition := "LOWER(domain)=?"
		args = append(args, domain)
		if q.Get("include_subdomains") == "true" {
			condition = "(" + condition + " OR LOWER(domain) LIKE ? ESCAPE '!')"
			args = append(args, "%."+strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(domain))
		}
		conditions = append(conditions, condition)
	}
	return " AND (" + strings.Join(conditions, " OR ") + ")", args
}

func channelAPIMetricFilter(q url.Values) (string, []any, error) {
	parts := []string{}
	args := []any{}
	for _, metric := range channelAPIMetrics {
		for _, bound := range []struct{ name, op string }{{"min_", ">="}, {"max_", "<="}} {
			if raw := q.Get(bound.name + metric); raw != "" {
				value, err := strconv.ParseFloat(raw, 64)
				if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
					return "", nil, fmt.Errorf("invalid_metric_filter")
				}
				parts = append(parts, metric+bound.op+"?")
				args = append(args, value)
			}
		}
	}
	if len(parts) == 0 {
		return "", args, nil
	}
	return " WHERE " + strings.Join(parts, " AND "), args, nil
}

func (a *app) publicChannelRevenue(w http.ResponseWriter, r *http.Request) {
	a.serveChannelAPI(w, r, "revenue")
}
func (a *app) publicChannelReports(w http.ResponseWriter, r *http.Request) {
	a.serveChannelAPI(w, r, "reports")
}

func (a *app) channelReportBy(dimensions string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		q.Set("dimensions", dimensions)
		r.URL.RawQuery = q.Encode()
		a.publicChannelReports(w, r)
	}
}
func (a *app) publicChannelSummary(w http.ResponseWriter, r *http.Request) {
	a.serveChannelAPI(w, r, "summary")
}
func (a *app) publicChannelDomains(w http.ResponseWriter, r *http.Request) {
	a.serveChannelAPI(w, r, "domains")
}

func (a *app) runChannelAPI(w http.ResponseWriter, r *http.Request, kind string, channel map[string]any, scope channelAPIScope) {
	channelID := intMap(channel, "id")
	p, err := parseChannelAPI(r.URL.Query(), channelID, kind == "revenue" && r.URL.Query().Get("dimensions") == "")
	if err != nil {
		status := 400
		if err.Error() == "channel_scope_forbidden" {
			status = 403
		}
		channelAPIError(w, status, err.Error())
		return
	}
	metricWhere, metricArgs, err := channelAPIMetricFilter(r.URL.Query())
	if err != nil {
		channelAPIError(w, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		channelAPIError(w, 503, "report_unavailable")
		return
	}
	defer tx.Rollback()
	current, err := loadChannelAPIScope(ctx, tx, channelID)
	if err != nil || !slices.Equal(current.sites, scope.sites) {
		w.Header().Set("Retry-After", "1")
		channelAPIError(w, 503, "channel_scope_changed_retry")
		return
	}
	inventory, sites := scope.inventorySQL()
	p.args = append([]any{sites}, p.args...)
	query := func(sql string, args ...any) ([]map[string]any, error) {
		rows, err := tx.QueryContext(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		return scanMaps(rows)
	}
	failure := func(err error) {
		log.Printf("channel_api_query_failed channel=%d kind=%s: %v", channelID, kind, err)
		if ctx.Err() != nil {
			channelAPIError(w, 504, "query_timeout_reduce_date_range")
		} else {
			channelAPIError(w, 503, "report_unavailable")
		}
	}
	meta := map[string]any{"start_date": p.start, "end_date": p.end, "page": p.page, "page_size": p.size, "channel_id": channelID, "channel_name": channel["name"], "currency": "USD", "revenue_basis": "channel_settlement", "report_timezone": "GAM account timezone", "default_date_timezone": "UTC", "refresh_interval_minutes": 15}
	var rows, summary []map[string]any
	var total int64
	source := "revenue_facts"
	if mysqlBackend && kind != "revenue" {
		needsFacts := false
		for _, dimension := range p.dimensions {
			if dimension == "hour" || dimension == "country" || dimension == "ad_unit_id" || dimension == "raw_url" {
				needsFacts = true
			}
		}
		for _, key := range []string{"hour", "country", "ad_unit_id", "raw_url"} {
			needsFacts = needsFacts || r.URL.Query().Has(key)
		}
		if !needsFacts {
			source = "adx_unit_daily"
		}
	}
	from := " FROM " + source + " rf LEFT JOIN upstream_accounts ua ON ua.account_key=rf.account LEFT JOIN soap_accounts sa ON sa.id=ua.soap_account_id WHERE " + p.where
	if kind == "domains" {
		// Include explicitly assigned sites even when the requested interval has no traffic.
		assignedFilter, assignedArgs := channelAssignedDomainFilter(r.URL.Query())
		cte := inventory + ", sites AS (SELECT " + mappedDomainSQL("rf") + " domain" + from + " UNION SELECT domain FROM owned WHERE 1=1" + assignedFilter + ") "
		args := append(append([]any{}, p.args...), assignedArgs...)
		counts, e := query(cte+"SELECT COUNT(*) total FROM sites", args...)
		if e != nil {
			failure(e)
			return
		}
		total = intMap(counts[0], "total")
		args = append(args, p.size, (p.page-1)*p.size)
		rows, err = query(cte+"SELECT domain FROM sites ORDER BY domain LIMIT ? OFFSET ?", args...)
	} else {
		dims := p.dimensions
		if p.legacy {
			dims = []string{"date", "hour", "url", "country", "account", "ad_unit", "ad_unit_id"}
		}
		selectDimensions := []string{}
		for _, key := range dims {
			expression := channelAPIDimensions[key]
			if key == "channel" {
				expression = "(SELECT name FROM channels WHERE id=" + strconv.FormatInt(channelID, 10) + ")"
			}
			selectDimensions = append(selectDimensions, expression+" AS "+key)
		}
		rowID := ""
		if p.legacy {
			rowID = ",rf.id row_id"
		}
		cte := inventory + ", filtered AS (SELECT " + strings.Join(selectDimensions, ",") + rowID + ",rf.requests,rf.matched_requests,rf.impressions,rf.clicks," + settledRevenueForChannelSQL("rf", channelID) + " revenue" + from + ")"
		if p.legacy {
			cte += ",grouped AS(SELECT *," + strings.Replace(channelMetricSQL, "requests,matched_requests,impressions,clicks,ROUND(revenue,6) revenue,", "", 1) + " FROM filtered) "
		} else {
			group := []string{}
			for i := range dims {
				group = append(group, strconv.Itoa(i+1))
			}
			if kind == "summary" {
				cte += ",aggregated AS(SELECT " + channelAggregateSQL + " FROM filtered) "
			} else {
				cte += ",aggregated AS(SELECT " + strings.Join(dims, ",") + ",SUM(requests) requests,SUM(matched_requests) matched_requests,SUM(impressions) impressions,SUM(clicks) clicks,SUM(revenue) revenue FROM filtered GROUP BY " + strings.Join(group, ",") + ") "
			}
			cte += ",grouped AS(SELECT "
			if kind != "summary" {
				cte += strings.Join(dims, ",") + ","
			}
			cte += channelMetricSQL + " FROM aggregated) "
		}
		args := append(append([]any{}, p.args...), metricArgs...)
		summary, err = query(cte+"SELECT "+channelAggregateSQL+" FROM grouped"+metricWhere, args...)
		if err != nil {
			failure(err)
			return
		}
		total = intMap(summary[0], "total")
		delete(summary[0], "total")
		channelAPIRates(summary[0])
		selected := strings.Join(p.metrics, ",")
		if kind != "summary" {
			selected = strings.Join(dims, ",") + "," + selected
		}
		order := p.sort + " " + strings.ToUpper(p.order)
		if kind == "summary" {
			order = "revenue DESC"
		} else {
			for _, dim := range dims {
				order += "," + dim + " ASC"
			}
			if p.legacy {
				order += ",row_id ASC"
			}
		}
		rows, err = query(cte+"SELECT "+selected+" FROM grouped"+metricWhere+" ORDER BY "+order+" LIMIT ? OFFSET ?", append(args, p.size, (p.page-1)*p.size)...)
		meta["dimensions"] = dims
		meta["metrics"] = p.metrics
		meta["mode"] = "grouped"
		if p.legacy {
			meta["mode"] = "detail"
		}
	}
	if err != nil {
		failure(err)
		return
	}
	meta["total"] = total
	meta["has_more"] = int64(p.page)*int64(p.size) < total
	meta["generated_at"] = time.Now().UTC().Format(time.RFC3339)
	var latestSync sql.NullString
	if err := tx.QueryRowContext(ctx, inventory+" SELECT MAX(finished_at) FROM soap_sync_runs WHERE status='success' AND soap_account_id IN (SELECT account_id FROM owned)", sites).Scan(&latestSync); err == nil && latestSync.Valid {
		meta["last_successful_sync_at"] = latestSync.String
	}
	if err := tx.Commit(); err != nil {
		failure(err)
		return
	}
	if p.legacy {
		for _, row := range rows {
			if value, ok := row["revenue"]; ok {
				row["revenue"] = math.Round(numberValue(value)*1e6) / 1e6
			}
		}
	}
	response := map[string]any{"code": 0, "msg": "ok", "data": rows, "meta": meta}
	if len(summary) > 0 {
		response["summary"] = summary[0]
	}
	writeJSON(w, 200, response)
}

func channelAPIRates(row map[string]any) {
	ratio := func(numerator, denominator string, factor float64) float64 {
		if numberValue(row[denominator]) == 0 {
			return 0
		}
		return math.Round(numberValue(row[numerator])*factor/numberValue(row[denominator])*1e6) / 1e6
	}
	row["match_rate"] = ratio("matched_requests", "requests", 100)
	row["click_rate"] = ratio("clicks", "impressions", 100)
	row["impression_rate"] = ratio("impressions", "matched_requests", 100)
	row["ecpm"] = ratio("revenue", "impressions", 1000)
	row["revenue"] = math.Round(numberValue(row["revenue"])*1e6) / 1e6
}

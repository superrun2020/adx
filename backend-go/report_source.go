package main

import (
	"encoding/json"
	"net/url"
	"strings"
)

// Share rules and ownership depend on date/account/unit/domain/channel. Preserve
// those keys and the fact count so both money and row-weighted percentages agree.
func groupedReportSource(q url.Values, dimensions []string, start, end string) (string, []any) {
	needed := map[string]bool{}
	for _, dimension := range dimensions {
		needed[dimension] = true
	}
	var drill map[string]any
	_ = json.Unmarshal([]byte(q.Get("drill")), &drill)
	for dimension := range drill {
		needed[dimension] = true
	}
	source := "revenue_facts"
	factCount := "COUNT(*)"
	if mysqlBackend && !needed["hour"] && q.Get("hour") == "" {
		source = "adx_report_daily"
		factCount = "SUM(factRows)"
	}
	columns := []string{"report_date", "channel_id", "source_file", "account", "ad_unit", "ad_unit_id", "domain"}
	for _, field := range []struct{ key, column string }{{"hour", "hour"}, {"country", "country"}} {
		if needed[field.key] || q.Get(field.key) != "" {
			columns = append(columns, field.column)
		}
	}
	filters := []string{"report_date BETWEEN ? AND ?"}
	args := []any{start, end}
	if q.Get("source") == "rest" {
		filters = append(filters, "source_file LIKE 'gam-rest:%'")
	}
	// Filter before aggregating all countries/hours. Keep mapped units for
	// the definitive outer domain check, even if their raw SITE differs.
	if condition, values, err := reportDomainCondition(q.Get("domain"), q.Get("domainMatch")); err == nil && condition != "" {
		raw := strings.ReplaceAll(condition, mappedDomainSQL("rf"), "domain")
		filters = append(filters, "("+raw+" OR ad_unit"+noCaseSQL+" IN (SELECT ad_unit FROM ad_unit_domains))")
		args = append(args, values...)
	}
	account := q.Get("account")
	if account == "" {
		account = q.Get("upstreamAccount")
	}
	for _, field := range []struct{ column, value string }{
		{"account", account}, {"ad_unit", q.Get("adUnit")}, {"ad_unit_id", q.Get("adUnitId")}, {"country", q.Get("country")}, {"hour", q.Get("hour")},
	} {
		if value := strings.TrimSpace(field.value); value != "" {
			predicate := field.column + "=?"
			if field.column != "hour" {
				predicate += noCaseSQL
			}
			filters = append(filters, predicate)
			args = append(args, value)
		}
	}
	joined := strings.Join(columns, ",")
	query := "(SELECT " + joined + ",SUM(requests) requests,SUM(matched_requests) matched_requests,SUM(impressions) impressions,SUM(clicks) clicks,SUM(revenue) revenue," + factCount + " factRows FROM " + source + " WHERE " +
		strings.Join(filters, " AND ") + " GROUP BY " + joined + ") rf"
	return query, args
}

func weightedShareSQL(expression string) string {
	return "SUM((" + expression + ")*rf.factRows)/NULLIF(SUM(CASE WHEN (" + expression + ") IS NOT NULL THEN rf.factRows ELSE 0 END),0)"
}

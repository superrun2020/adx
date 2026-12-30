package main

import (
	"net/http"
	"strconv"
	"strings"
)

func (a *app) channelReportAdUnits(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	start, end := reportRange(r)
	if start > end {
		writeError(w, 400, "invalid_report_range")
		return
	}
	q := r.URL.Query()
	scope, scopeArgs, err := a.channelAssignedScope(r.Context(), currentUser(r).ChannelID.Int64, "s.id", mappedDomainSQL("rf"), "rf.report_date")
	if err != nil {
		serverError(w, err)
		return
	}
	where := []string{"rf.report_date BETWEEN ? AND ?", scope, namedReportUnit, "rf.ad_unit<>''"}
	args := append([]any{start, end}, scopeArgs...)
	if source := q.Get("source"); source == "" || source == "rest" {
		where = append(where, "rf.source_file LIKE 'gam-rest:%'")
	} else if source != "all" {
		writeError(w, 400, "invalid_report_source")
		return
	}
	if mode := q.Get("domainMatch"); mode != "" && mode != "exact" && mode != "contains" {
		writeError(w, 400, "invalid_report_domain_match")
		return
	}
	domain, values, err := reportDomainCondition(q.Get("domain"), q.Get("domainMatch"))
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if domain != "" {
		where = append(where, domain)
		args = append(args, values...)
	}
	for _, field := range []struct{ key, column string }{{"upstreamAccount", "account"}, {"country", "country"}} {
		if value := strings.TrimSpace(q.Get(field.key)); value != "" {
			where = append(where, "rf."+field.column+"=?"+noCaseSQL)
			args = append(args, value)
		}
	}
	source := dbSQL("revenue_facts", "adx_report_daily")
	if mysqlBackend && strings.TrimSpace(q.Get("country")) == "" {
		source = "adx_unit_daily"
	}
	if raw := q.Get("hour"); raw != "" {
		hour, err := strconv.Atoi(raw)
		if err != nil || hour < 0 || hour > 23 {
			writeError(w, 400, "invalid_report_hour")
			return
		}
		where = append(where, "rf.hour=?")
		args = append(args, hour)
		source = "revenue_facts"
	}
	rows, err := a.db.QueryContext(r.Context(), "SELECT DISTINCT rf.ad_unit FROM "+source+" rf JOIN soap_accounts s ON s.network_code="+factNetworkSQL("rf")+" WHERE "+strings.Join(where, " AND ")+" ORDER BY rf.ad_unit", args...)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]string{}
	for rows.Next() {
		var unit string
		if err := rows.Scan(&unit); err != nil {
			serverError(w, err)
			return
		}
		items = append(items, map[string]string{"adUnit": unit})
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items})
}

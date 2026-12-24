package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type coverageCount struct{ Requests, Matched int64 }
type coveragePair struct{ Before, After coverageCount }
type coverageNotice struct {
	ID     int64
	Domain string
	Before coverageCount
	After  coverageCount
}

func coveragePercent(count coverageCount) float64 {
	if count.Requests <= 0 {
		return 0
	}
	return float64(count.Matched) * 100 / float64(count.Requests)
}

func coverageQualified(pair coveragePair, config regressionConfig) bool {
	return coveragePercent(pair.After) < 70 &&
		pair.Before.Requests >= config.MinCoverageRequests &&
		pair.After.Requests >= config.MinCoverageRequests &&
		coveragePercent(pair.Before)-coveragePercent(pair.After) >= config.MinCoverageDropPoints-1e-9
}

// Archive actions made in this dashboard remove those units from both comparison periods.
func (a *app) coverageArchivedUnits(ctx context.Context, network string, now time.Time) (map[string]bool, error) {
	rows, err := a.db.QueryContext(ctx, "SELECT action,detail FROM audit_logs WHERE target_id=? AND created_at<=? AND action IN ('gam.ad_unit_archive','gam.ad_unit_activate') ORDER BY id", network, now.UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := map[string]bool{}
	prefix := "networks/" + network + "/adUnits/"
	for rows.Next() {
		var action, detail string
		if err := rows.Scan(&action, &detail); err != nil {
			return nil, err
		}
		var record struct{ Names []string }
		if json.Unmarshal([]byte(detail), &record) != nil {
			continue
		}
		for _, name := range record.Names {
			if strings.HasPrefix(name, prefix) {
				states[strings.TrimPrefix(name, prefix)] = action == "gam.ad_unit_archive"
			}
		}
	}
	return states, rows.Err()
}

func coverageAlertMessage(account map[string]any, channel, zone string, window regressionWindow, now time.Time, notices []coverageNotice) string {
	labels := map[string]string{"day": "24小时", "three_days": "3天", "week": "7天", "month": "30天"}
	lines := []string{"【AdX 覆盖率下降】",
		fmt.Sprintf("账号：%s（%s）", importString(account["name"]), importString(account["network_code"])),
		"周期：" + labels[window.Cadence],
		fmt.Sprintf("数据：%s 00:00–%s 23:59（%s）", window.Start, window.End, zone),
		fmt.Sprintf("对比：%s 00:00–%s 23:59", window.BaselineStart, window.BaselineEnd)}
	for _, item := range notices {
		before, after := coveragePercent(item.Before), coveragePercent(item.After)
		lines = append(lines, fmt.Sprintf("%s（渠道：%s）：%.2f%% → %.2f%%（降 %.2f 个百分点；请求 %d → %d）", item.Domain, channel, before, after, before-after, item.Before.Requests, item.After.Requests))
	}
	lines = append(lines, "发现："+now.In(mustCoverageLocation(zone)).Format("2006-01-02 15:04"))
	return strings.Join(lines, "\n")
}

func mustCoverageLocation(zone string) *time.Location {
	location, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}
	return location
}

func (a *app) coverageEvents(w http.ResponseWriter, r *http.Request) {
	a.listCoverageEvents(w, r, 0)
}

func (a *app) listCoverageEvents(w http.ResponseWriter, r *http.Request, channelID int64) {
	if channelID > 0 {
		w.Header().Set("Cache-Control", "no-store")
	}
	q := r.URL.Query()
	where := []string{"1=1"}
	args := []any{}
		if cadence := q.Get("cadence"); cadence != "" {
			if cadence != "two_hours" && cadence != "six_hours" && cadence != "twelve_hours" && cadence != "day" && cadence != "three_days" && cadence != "week" && cadence != "month" {
			writeError(w, 400, "invalid_coverage_cadence")
			return
		}
		where = append(where, "e.cadence=?")
		args = append(args, cadence)
	}
	if channelID > 0 {
		scope, scopeArgs, err := a.channelAssignedScope(r.Context(), channelID, "e.soap_account_id", "e.domain", "e.report_date")
		if err != nil {
			writeError(w, 500, "coverage_alerts_unavailable")
			return
		}
		where = append(where, scope)
		args = append(args, scopeArgs...)
	} else {
		filter, ok := adminRegressionChannelFilter(w, r)
		if !ok {
			return
		}
		if filter > 0 {
			where = append(where, "e.channel_id=?")
			args = append(args, filter)
		}
	}
	if raw := q.Get("accountId"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			writeError(w, 400, "invalid_gam_account")
			return
		}
		where = append(where, "e.soap_account_id=?")
		args = append(args, id)
	}
	if domain := strings.TrimSpace(q.Get("domain")); domain != "" {
		if len(domain) > 253 {
			writeError(w, 400, "invalid_domain")
			return
		}
		where = append(where, "e.domain LIKE ?")
		args = append(args, "%"+domain+"%")
	}
	if start, end := q.Get("start"), q.Get("end"); start != "" || end != "" {
		if (start != "" && !validDate(start)) || (end != "" && !validDate(end)) || (start != "" && end != "" && start > end) {
			writeError(w, 400, "invalid_report_date")
			return
		}
		if start != "" {
			where = append(where, "e.report_date>=?")
			args = append(args, start)
		}
		if end != "" {
			// Unit windows carry HH:MM, while the inclusive filter ends on a calendar date.
			where = append(where, "SUBSTR(e.period_start,1,10)<=?")
			args = append(args, end)
		}
	}
	common := "id,soap_account_id,report_date,domain,channel_id,baseline_requests,baseline_matched,current_requests,current_matched,status,attempts,sent_at,created_at"
	source := "(SELECT " + common + ",report_hour,'hour' cadence,report_date period_start,report_date period_end,NULL baseline_start,NULL baseline_end,'' ad_unit_id,'' ad_unit FROM coverage_alerts UNION ALL SELECT " + common + ",-1 report_hour,cadence,period_start,report_date period_end,baseline_start,baseline_end,'' ad_unit_id,'' ad_unit FROM coverage_period_alerts UNION ALL SELECT " + common + ",-1 report_hour,cadence,period_start,period_end,baseline_start,baseline_end,ad_unit_id,ad_unit FROM coverage_unit_alerts)"
	rows, err := queryMaps(a.db, "SELECT e.id,e.cadence,e.period_start periodStart,e.period_end periodEnd,e.baseline_start baselineStart,e.baseline_end baselineEnd,e.report_date reportDate,e.report_hour reportHour,e.domain,e.ad_unit_id adUnitId,e.ad_unit adUnit,s.name accountName,s.network_code networkCode,s.rest_network_timezone timeZone,c.name channelName,e.baseline_requests baselineRequests,e.baseline_matched baselineMatched,e.current_requests currentRequests,e.current_matched currentMatched,e.status,e.attempts,e.sent_at sentAt,e.created_at createdAt FROM "+source+" e JOIN soap_accounts s ON s.id=e.soap_account_id LEFT JOIN channels c ON c.id=e.channel_id WHERE "+strings.Join(where, " AND ")+" ORDER BY e.created_at DESC,e.id DESC LIMIT 100", args...)
	if err != nil {
		writeError(w, 500, "coverage_alerts_unavailable")
		return
	}
	for _, row := range rows {
		row["eventKey"] = importString(row["cadence"]) + ":" + strconv.FormatInt(intMap(row, "id"), 10)
		row["baselineCoverage"] = coveragePercent(coverageCount{Requests: int64(numberValue(row["baselineRequests"])), Matched: int64(numberValue(row["baselineMatched"]))})
		row["currentCoverage"] = coveragePercent(coverageCount{Requests: int64(numberValue(row["currentRequests"])), Matched: int64(numberValue(row["currentMatched"]))})
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": rows})
}

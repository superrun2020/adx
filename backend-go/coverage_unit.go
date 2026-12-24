package main

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

type coverageUnitWindow struct {
	Cadence                                  string
	Start, End, BaselineStart, BaselineEnd time.Time
}

type coverageUnitKey struct {
	Domain, AdUnitID, AdUnit string
}

type coverageUnitPair struct {
	Before, After coverageCount
}

type coverageUnitNotice struct {
	ID                                             int64
	Domain, AdUnitID, AdUnit, ChannelName          string
	Before, After                                  coverageCount
}

func coverageUnitWindowAt(zone string, now time.Time, cadence string) (coverageUnitWindow, error) {
	hours := map[string]int{"two_hours": 2, "six_hours": 6, "twelve_hours": 12, "day": 24, "three_days": 72, "week": 168}[cadence]
	if hours == 0 {
		return coverageUnitWindow{}, fmt.Errorf("invalid_coverage_unit_cadence")
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return coverageUnitWindow{}, err
	}
	local := now.In(location)
	end := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, location).Add(-time.Hour)
	start := end.Add(-time.Duration(hours-1) * time.Hour)
	baselineEnd := start.Add(-time.Hour)
	baselineStart := baselineEnd.Add(-time.Duration(hours-1) * time.Hour)
	return coverageUnitWindow{Cadence: cadence, Start: start, End: end, BaselineStart: baselineStart, BaselineEnd: baselineEnd}, nil
}

func coverageUnitClock(date string, hour int, location *time.Location) (time.Time, error) {
	day, err := time.ParseInLocation(time.DateOnly, date, location)
	if err != nil || hour < 0 || hour > 23 {
		return time.Time{}, fmt.Errorf("invalid_coverage_unit_fact_time")
	}
	return day.Add(time.Duration(hour) * time.Hour), nil
}

func coverageUnitPercent(count coverageCount) float64 { return coveragePercent(count) }

func coverageUnitAlertMessage(account map[string]any, channel string, zone string, window coverageUnitWindow, notices []coverageUnitNotice, now time.Time) string {
	labels := map[string]string{"two_hours": "2小时", "six_hours": "6小时", "twelve_hours": "12小时", "day": "24小时", "three_days": "3天", "week": "一周"}
	lines := []string{
		"【AdX 广告单元覆盖率下降】",
		fmt.Sprintf("账号：%s（%s）", importString(account["name"]), importString(account["network_code"])),
		"渠道：" + channel,
		"周期：" + labels[window.Cadence],
		fmt.Sprintf("数据：%s 至 %s（%s）", window.Start.Format("2006-01-02 15:00"), window.End.Format("2006-01-02 15:00"), zone),
		fmt.Sprintf("对比：%s 至 %s", window.BaselineStart.Format("2006-01-02 15:00"), window.BaselineEnd.Format("2006-01-02 15:00")),
	}
	for _, item := range notices {
		before, after := coverageUnitPercent(item.Before), coverageUnitPercent(item.After)
		unit := item.AdUnit
		if unit == "" {
			unit = "未命名广告单元"
		}
		if item.AdUnitID != "" {
			unit += "（ID " + item.AdUnitID + "）"
		}
		lines = append(lines, fmt.Sprintf("子域名：%s\n  广告单元：%s\n  覆盖率：%.2f%% → %.2f%%（降 %.2f 个百分点；请求 %d → %d）", item.Domain, unit, before, after, before-after, item.Before.Requests, item.After.Requests))
	}
	lines = append(lines, "发现："+now.In(mustCoverageLocation(zone)).Format("2006-01-02 15:04"))
	return strings.Join(lines, "\n")
}

func (a *app) runAdUnitCoverageAlertsAt(ctx context.Context, account map[string]any, config regressionConfig, now time.Time, send func(context.Context, string, string, string) error) error {
	for _, cadence := range []string{"two_hours", "six_hours", "twelve_hours", "day", "three_days", "week"} {
		if err := a.runAdUnitCoverageCadence(ctx, account, config, cadence, now, send); err != nil {
			return fmt.Errorf("%s: %w", cadence, err)
		}
	}
	return nil
}

func (a *app) runAdUnitCoverageCadence(ctx context.Context, account map[string]any, config regressionConfig, cadence string, now time.Time, send func(context.Context, string, string, string) error) error {
	accountID := intMap(account, "id")
	zone := importString(account["rest_network_timezone"])
	window, err := coverageUnitWindowAt(zone, now, cadence)
	if err != nil {
		return err
	}
	_, accountKey, err := a.gamMapping(account)
	if err != nil {
		return err
	}
	network := importString(account["network_code"])
	location := mustCoverageLocation(zone)
	rows, err := a.db.QueryContext(ctx, "SELECT report_date,hour,domain,ad_unit_id,ad_unit,SUM(requests),SUM(matched_requests) FROM "+dbSQL("revenue_facts", "adx_report_daily")+" WHERE account=? AND report_date BETWEEN ? AND ? AND source_file LIKE ? AND domain<>'' GROUP BY report_date,hour,domain,ad_unit_id,ad_unit", accountKey, window.BaselineStart.Format(time.DateOnly), window.End.Format(time.DateOnly), "gam-rest:"+network+":%")
	if err != nil {
		return err
	}
	defer rows.Close()
	archived, err := a.coverageArchivedUnits(ctx, network, now)
	if err != nil {
		return err
	}
	pairs := make(map[coverageUnitKey]*coverageUnitPair)
	for rows.Next() {
		var date, domain, adUnitID, adUnit string
		var hour int
		var requests, matched int64
		if err := rows.Scan(&date, &hour, &domain, &adUnitID, &adUnit, &requests, &matched); err != nil {
			return err
		}
		if adUnitID != "" && archived[adUnitID] {
			continue
		}
		clock, err := coverageUnitClock(date, hour, location)
		if err != nil {
			continue
		}
		key := coverageUnitKey{Domain: normalizedDomain(domain), AdUnitID: adUnitID, AdUnit: adUnit}
		pair := pairs[key]
		if pair == nil {
			pair = &coverageUnitPair{}
			pairs[key] = pair
		}
		count := coverageCount{Requests: requests, Matched: matched}
		if !clock.Before(window.Start) && !clock.After(window.End) {
			pair.After.Requests += count.Requests
			pair.After.Matched += count.Matched
		} else if !clock.Before(window.BaselineStart) && !clock.After(window.BaselineEnd) {
			pair.Before.Requests += count.Requests
			pair.Before.Matched += count.Matched
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	baseAssignments, err := a.gamDomainChannelAssignments(window.BaselineEnd.Format(time.DateOnly), accountID)
	if err != nil {
		return err
	}
	currentAssignments, err := a.gamDomainChannelAssignments(window.End.Format(time.DateOnly), accountID)
	if err != nil {
		return err
	}
	baseFallback, err := a.gamChannelForDate(accountID, intMap(account, "rest_channel_id"), window.BaselineEnd.Format(time.DateOnly))
	if err != nil {
		return err
	}
	currentFallback, err := a.gamChannelForDate(accountID, intMap(account, "rest_channel_id"), window.End.Format(time.DateOnly))
	if err != nil {
		return err
	}
	byChannel := make(map[int64][]coverageUnitNotice)
	for key, pair := range pairs {
		if pair.Before.Requests < config.MinCoverageRequests || pair.After.Requests < config.MinCoverageRequests || coverageUnitPercent(pair.After) >= 70 || coverageUnitPercent(pair.Before)-coverageUnitPercent(pair.After) < config.MinCoverageDropPoints-1e-9 {
			continue
		}
		baseOwner := channelForGamDomainDate(baseAssignments, window.BaselineEnd.Format(time.DateOnly), key.Domain, baseFallback)
		currentOwner := channelForGamDomainDate(currentAssignments, window.End.Format(time.DateOnly), key.Domain, currentFallback)
		if currentOwner <= 0 || currentOwner != baseOwner || !a.exists("SELECT 1 FROM channels WHERE id=? AND status='active' AND internal_only=0", currentOwner) {
			continue
		}
		stamp := now.UTC().Format(time.DateTime)
		_, err := a.db.ExecContext(ctx, insertOnce("INSERT INTO coverage_unit_alerts(soap_account_id,cadence,period_start,period_end,report_date,baseline_start,baseline_end,domain,ad_unit_id,ad_unit,channel_id,baseline_requests,baseline_matched,current_requests,current_matched,status,last_attempt_at,error,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", "soap_account_id"), accountID, cadence, window.Start.Format("2006-01-02 15:04"), window.End.Format("2006-01-02 15:04"), window.End.Format(time.DateOnly), window.BaselineStart.Format("2006-01-02 15:04"), window.BaselineEnd.Format("2006-01-02 15:04"), key.Domain, key.AdUnitID, key.AdUnit, currentOwner, pair.Before.Requests, pair.Before.Matched, pair.After.Requests, pair.After.Matched, "pending", nil, "", stamp)
		if err != nil {
			return err
		}
		var id, attempts int64
		var status string
		var previous sql.NullString
		if err := a.db.QueryRowContext(ctx, "SELECT id,status,attempts,last_attempt_at FROM coverage_unit_alerts WHERE soap_account_id=? AND cadence=? AND period_end=? AND domain=? AND ad_unit_id=?", accountID, cadence, window.End.Format("2006-01-02 15:04"), key.Domain, key.AdUnitID).Scan(&id, &status, &attempts, &previous); err != nil {
			return err
		}
		if status == "sent" || attempts >= 5 {
			continue
		}
		// A newly queued record has not attempted delivery. Only retries need backoff.
		if attempts > 0 && previous.Valid {
			last, parseErr := time.Parse(time.DateTime, previous.String)
			if parseErr == nil && now.Sub(last) < 15*time.Minute {
				continue
			}
		}
		if _, err := a.db.ExecContext(ctx, "UPDATE coverage_unit_alerts SET channel_id=?,baseline_requests=?,baseline_matched=?,current_requests=?,current_matched=?,status='pending',error='' WHERE id=?", currentOwner, pair.Before.Requests, pair.Before.Matched, pair.After.Requests, pair.After.Matched, id); err != nil {
			return err
		}
		var channelName string
		if err := a.db.QueryRowContext(ctx, "SELECT name FROM channels WHERE id=?", currentOwner).Scan(&channelName); err != nil {
			return err
		}
		byChannel[currentOwner] = append(byChannel[currentOwner], coverageUnitNotice{ID: id, Domain: key.Domain, AdUnitID: key.AdUnitID, AdUnit: key.AdUnit, ChannelName: channelName, Before: pair.Before, After: pair.After})
	}
	if len(byChannel) == 0 {
		return nil
	}
	credential, err := a.decryptCredential(config.Ciphertext)
	if err != nil {
		return err
	}
	owners := make([]int64, 0, len(byChannel))
	for owner := range byChannel {
		owners = append(owners, owner)
	}
	sort.Slice(owners, func(i, j int) bool { return owners[i] < owners[j] })
	for _, owner := range owners {
		notices := byChannel[owner]
		sort.Slice(notices, func(i, j int) bool { if notices[i].Domain != notices[j].Domain { return notices[i].Domain < notices[j].Domain }; return notices[i].AdUnit < notices[j].AdUnit })
		for start := 0; start < len(notices); start += 20 {
			part := notices[start:min(start+20, len(notices))]
			state, detail := "sent", ""
			if sendErr := send(ctx, importString(credential["url"]), importString(credential["secret"]), coverageUnitAlertMessage(account, part[0].ChannelName, zone, window, part, now)); sendErr != nil {
				state, detail = "failed", sendErr.Error()
			}
			for _, item := range part {
				if _, err := a.db.ExecContext(ctx, "UPDATE coverage_unit_alerts SET status=?,error=?,attempts=attempts+1,last_attempt_at=?,sent_at=CASE WHEN ?='sent' THEN ? ELSE NULL END WHERE id=?", state, detail, now.UTC().Format(time.DateTime), state, now.UTC().Format(time.DateTime), item.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

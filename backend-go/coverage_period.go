package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

func coverageWindowAt(zone string, now time.Time, cadence, lastEnd, status string) (regressionWindow, bool, error) {
	days := map[string]int{"day": 1, "three_days": 3, "week": 7, "month": 30}[cadence]
	if days == 0 {
		return regressionWindow{}, false, errors.New("invalid_coverage_cadence")
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return regressionWindow{}, false, err
	}
	yesterday := now.In(location).AddDate(0, 0, -1).Format(time.DateOnly)
	end, err := time.Parse(time.DateOnly, yesterday)
	if lastEnd != "" {
		end, err = time.Parse(time.DateOnly, lastEnd)
		if err == nil && status == "success" {
			end = end.AddDate(0, 0, days)
		}
	}
	if err != nil {
		return regressionWindow{}, false, err
	}
	window := regressionWindow{Cadence: cadence, Start: end.AddDate(0, 0, 1-days).Format(time.DateOnly), End: end.Format(time.DateOnly),
		BaselineStart: end.AddDate(0, 0, 1-2*days).Format(time.DateOnly), BaselineEnd: end.AddDate(0, 0, -days).Format(time.DateOnly)}
	return window, window.End <= yesterday, nil
}

func (a *app) coveragePeriodPairs(ctx context.Context, account map[string]any, window regressionWindow, now time.Time) (map[string]coveragePair, error) {
	_, key, err := a.gamMapping(account)
	if err != nil {
		return nil, err
	}
	network := importString(account["network_code"])
	archived, err := a.coverageArchivedUnits(ctx, network, now)
	if err != nil {
		return nil, err
	}
	source := dbSQL("revenue_facts", "adx_report_daily")
	rows, err := a.db.QueryContext(ctx, "SELECT report_date,domain,ad_unit_id,SUM(requests),SUM(matched_requests) FROM "+source+" WHERE account=? AND report_date BETWEEN ? AND ? AND domain<>'' AND source_file LIKE ? GROUP BY report_date,domain,ad_unit_id", key, window.BaselineStart, window.End, "gam-rest:"+network+":%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pairs := map[string]coveragePair{}
	for rows.Next() {
		var date, domain, unit string
		var count coverageCount
		if err := rows.Scan(&date, &domain, &unit, &count.Requests, &count.Matched); err != nil {
			return nil, err
		}
		if archived[unit] {
			continue
		}
		pair := pairs[domain]
		if date >= window.Start {
			pair.After.Requests += count.Requests
			pair.After.Matched += count.Matched
		} else {
			pair.Before.Requests += count.Requests
			pair.Before.Matched += count.Matched
		}
		pairs[domain] = pair
	}
	return pairs, rows.Err()
}

func (a *app) runCoverageAlertsAt(ctx context.Context, account map[string]any, now time.Time, send func(context.Context, string, string, string) error) error {
	config, err := a.currentRegressionConfig()
	if err != nil || !config.CoverageEnabled || config.Ciphertext == "" {
		return err
	}
	if err := a.runAdUnitCoverageAlertsAt(ctx, account, config, now, send); err != nil {
		return err
	}
	if err := a.runRealtimeZeroMatchAlerts(ctx, account, config, now, send); err != nil {
		return err
	}
	return nil
}

// Send an immediate alert when a live website receives meaningful traffic but
// the match rate is below 70%. Completed-period alerts remain responsible for
// the 24-hour, 3-day, 7-day and 30-day comparisons.
func (a *app) runRealtimeZeroMatchAlerts(ctx context.Context, account map[string]any, config regressionConfig, now time.Time, send func(context.Context, string, string, string) error) error {
	zone := importString(account["rest_network_timezone"])
	for _, offset := range []int{0, -1} {
		date, err := localGamDateAt(zone, now, offset)
		if err != nil {
			return err
		}
		if err := a.runRealtimeLowMatchForDate(ctx, account, config, date, now, send); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) runRealtimeLowMatchForDate(ctx context.Context, account map[string]any, config regressionConfig, date string, now time.Time, send func(context.Context, string, string, string) error) error {
	zone := importString(account["rest_network_timezone"])
	network := importString(account["network_code"])
	_, accountKey, err := a.gamMapping(account)
	if err != nil {
		return nil
	}
	rows, err := queryMaps(a.db, "SELECT domain,ad_unit_id,SUM(requests) requests,SUM(matched_requests) matched FROM "+dbSQL("revenue_facts", "adx_report_daily")+" WHERE account=? AND report_date=? AND source_file LIKE ? AND domain<>'' GROUP BY domain,ad_unit_id", accountKey, date, "gam-rest:"+network+":%")
	if err != nil {
		return err
	}
	archived, err := a.coverageArchivedUnits(ctx, network, now)
	if err != nil {
		return err
	}
	assignments, err := a.gamDomainChannelAssignments(date, intMap(account, "id"))
	if err != nil {
		return err
	}
	fallback, err := a.gamChannelForDate(intMap(account, "id"), intMap(account, "rest_channel_id"), date)
	if err != nil {
		return err
	}
	type notice struct {
		domain  string
		count   coverageCount
		channel int64
	}
	byChannel := map[int64][]notice{}
	byDomain := map[string]coverageCount{}
	for _, row := range rows {
		if adUnitID := importString(row["ad_unit_id"]); adUnitID != "" && archived[adUnitID] {
			continue
		}
		count := coverageCount{Requests: int64(numberValue(row["requests"])), Matched: int64(numberValue(row["matched"]))}
		domain := importString(row["domain"])
		byDomain[domain] = coverageCount{Requests: byDomain[domain].Requests + count.Requests, Matched: byDomain[domain].Matched + count.Matched}
	}
	for domain, count := range byDomain {
		if count.Requests < config.MinCoverageRequests || coveragePercent(count) >= 70 {
			continue
		}
		owner := channelForGamDomainDate(assignments, date, domain, fallback)
		if owner <= 0 || !a.exists("SELECT 1 FROM channels WHERE id=? AND status='active' AND internal_only=0", owner) {
			continue
		}
		byChannel[owner] = append(byChannel[owner], notice{domain: domain, count: count, channel: owner})
	}
	if len(byChannel) == 0 {
		return nil
	}
	credential, err := a.decryptCredential(config.Ciphertext)
	if err != nil {
		return err
	}
	stamp := now.UTC().Format(time.DateTime)
	for channelID, notices := range byChannel {
		var channelName string
		if err := a.db.QueryRowContext(ctx, "SELECT name FROM channels WHERE id=?", channelID).Scan(&channelName); err != nil {
			return err
		}
		pending := make([]notice, 0, len(notices))
		for _, item := range notices {
			result, err := a.db.ExecContext(ctx, insertOnce("INSERT INTO coverage_alerts(soap_account_id,report_date,report_hour,domain,channel_id,baseline_requests,baseline_matched,current_requests,current_matched,status) VALUES(?,?,?,?,?,0,0,?,?,?)", "soap_account_id"), intMap(account, "id"), date, -1, item.domain, channelID, item.count.Requests, item.count.Matched, "pending")
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				continue
			}
			pending = append(pending, item)
		}
		if len(pending) == 0 {
			continue
		}
		lines := []string{"【AdX 匹配率异常】", fmt.Sprintf("账号：%s（%s）", importString(account["name"]), network), "数据日：" + date + "（" + zone + "）", "渠道：" + channelName}
		for _, item := range pending {
			lines = append(lines, fmt.Sprintf("%s：请求 %d，匹配 %d，匹配率 %.2f%%", item.domain, item.count.Requests, item.count.Matched, coveragePercent(item.count)))
		}
		if err := send(ctx, importString(credential["url"]), importString(credential["secret"]), strings.Join(lines, "\n")); err != nil {
			for _, item := range pending {
				_, _ = a.db.ExecContext(ctx, "UPDATE coverage_alerts SET status='failed',error=?,attempts=attempts+1,last_attempt_at=? WHERE soap_account_id=? AND report_date=? AND domain=?", err.Error(), stamp, intMap(account, "id"), date, item.domain)
			}
			return err
		}
		for _, item := range pending {
			_, _ = a.db.ExecContext(ctx, "UPDATE coverage_alerts SET status='sent',attempts=attempts+1,last_attempt_at=?,sent_at=? WHERE soap_account_id=? AND report_date=? AND domain=?", stamp, stamp, intMap(account, "id"), date, item.domain)
		}
	}
	return nil
}

func (a *app) runCoveragePeriod(ctx context.Context, account map[string]any, config regressionConfig, cadence string, now time.Time, send func(context.Context, string, string, string) error) (runErr error) {
	accountID := intMap(account, "id")
	var lastEnd, status, lastAttempt string
	err := a.db.QueryRowContext(ctx, "SELECT period_end,status,last_attempt_at FROM coverage_period_runs WHERE soap_account_id=? AND cadence=? ORDER BY period_end DESC LIMIT 1", accountID, cadence).Scan(&lastEnd, &status, &lastAttempt)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	zone := importString(account["rest_network_timezone"])
	window, due, err := coverageWindowAt(zone, now, cadence, lastEnd, status)
	if err != nil || !due {
		return err
	}
	if lastEnd == window.End {
		last, err := time.Parse(time.DateTime, lastAttempt)
		if err == nil && now.Sub(last) < 15*time.Minute {
			return nil
		}
	}
	stamp := now.UTC().Format(time.DateTime)
	_, err = a.db.ExecContext(ctx, insertOnce("INSERT INTO coverage_period_runs(soap_account_id,cadence,period_end,status,last_attempt_at,detail) VALUES(?,?,?,'waiting',?,'')", "period_end"), accountID, cadence, window.End, stamp)
	if err != nil {
		return err
	}
	claim, err := a.db.ExecContext(ctx, "UPDATE coverage_period_runs SET status='running',last_attempt_at=? WHERE soap_account_id=? AND cadence=? AND period_end=? AND status<>'success' AND (status<>'running' OR last_attempt_at<?)", stamp, accountID, cadence, window.End, now.UTC().Add(-10*time.Minute).Format(time.DateTime))
	if err != nil {
		return err
	}
	claimed, err := claim.RowsAffected()
	if err != nil || claimed != 1 {
		return err
	}
	finished, detail := "failed", ""
	defer func() {
		if runErr != nil {
			detail = runErr.Error()
		}
		if len(detail) > 500 {
			detail = detail[:500]
		}
		_, err := a.db.ExecContext(ctx, "UPDATE coverage_period_runs SET status=?,detail=? WHERE soap_account_id=? AND cadence=? AND period_end=?", finished, detail, accountID, cadence, window.End)
		if runErr == nil {
			runErr = err
		}
	}()
	missing, err := a.regressionMissingDays(ctx, account, window.BaselineStart, window.End)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		finished, detail = "waiting", "Awaiting complete synchronized dates"
		return nil
	}
	pairs, err := a.coveragePeriodPairs(ctx, account, window, now)
	if err != nil {
		return err
	}
	today, err := localGamDateAt(zone, now, 0)
	if err != nil {
		return err
	}
	assignments, err := a.gamDomainChannelAssignments(today, accountID)
	if err != nil {
		return err
	}
	base, err := a.gamChannelForDate(accountID, intMap(account, "rest_channel_id"), window.End)
	if err != nil {
		return err
	}
	current, err := a.gamChannelForDate(accountID, intMap(account, "rest_channel_id"), today)
	if err != nil {
		return err
	}
	notices := map[int64][]coverageNotice{}
	qualified := map[string]bool{}
	for domain, pair := range pairs {
		if !coverageQualified(pair, config) {
			continue
		}
		owner := channelForGamDomainDate(assignments, window.End, domain, base)
		if owner <= 0 || owner != channelForGamDomainDate(assignments, today, domain, current) {
			continue
		}
		if !a.exists("SELECT 1 FROM channels WHERE id=? AND status='active'", owner) {
			continue
		}
		qualified[domain] = true
		_, err := a.db.ExecContext(ctx, insertOnce("INSERT INTO coverage_period_alerts(soap_account_id,cadence,period_start,report_date,baseline_start,baseline_end,domain,channel_id,baseline_requests,baseline_matched,current_requests,current_matched,error,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,'',?)", "soap_account_id"), accountID, cadence, window.Start, window.End, window.BaselineStart, window.BaselineEnd, domain, owner, pair.Before.Requests, pair.Before.Matched, pair.After.Requests, pair.After.Matched, stamp)
		if err != nil {
			return err
		}
		var id, attempts int64
		var state string
		var previous sql.NullString
		if err := a.db.QueryRowContext(ctx, "SELECT id,status,attempts,last_attempt_at FROM coverage_period_alerts WHERE soap_account_id=? AND cadence=? AND report_date=? AND domain=?", accountID, cadence, window.End, domain).Scan(&id, &state, &attempts, &previous); err != nil {
			return err
		}
		if state == "sent" || attempts >= 5 {
			continue
		}
		if previous.Valid {
			last, err := time.Parse(time.DateTime, previous.String)
			if err == nil && now.Sub(last) < 15*time.Minute {
				continue
			}
		}
		if _, err := a.db.ExecContext(ctx, "UPDATE coverage_period_alerts SET channel_id=?,baseline_requests=?,baseline_matched=?,current_requests=?,current_matched=?,status='pending' WHERE id=?", owner, pair.Before.Requests, pair.Before.Matched, pair.After.Requests, pair.After.Matched, id); err != nil {
			return err
		}
		notices[owner] = append(notices[owner], coverageNotice{ID: id, Domain: domain, Before: pair.Before, After: pair.After})
	}
	pending, err := queryMaps(a.db, "SELECT id,domain FROM coverage_period_alerts WHERE soap_account_id=? AND cadence=? AND report_date=? AND status IN ('pending','failed')", accountID, cadence, window.End)
	if err != nil {
		return err
	}
	for _, row := range pending {
		if !qualified[importString(row["domain"])] {
			if _, err := a.db.ExecContext(ctx, "UPDATE coverage_period_alerts SET status='suppressed',error='No longer qualifies or ownership changed' WHERE id=?", intMap(row, "id")); err != nil {
				return err
			}
		}
	}
	if len(notices) > 0 {
		credential, err := a.decryptCredential(config.Ciphertext)
		if err != nil {
			return err
		}
		channels := make([]int64, 0, len(notices))
		for owner := range notices {
			channels = append(channels, owner)
		}
		sort.Slice(channels, func(i, j int) bool { return channels[i] < channels[j] })
		for _, owner := range channels {
			var name string
			if err := a.db.QueryRowContext(ctx, "SELECT name FROM channels WHERE id=?", owner).Scan(&name); err != nil {
				return err
			}
			batch := notices[owner]
			sort.Slice(batch, func(i, j int) bool { return batch[i].Domain < batch[j].Domain })
			for start := 0; start < len(batch); start += 20 {
				part := batch[start:min(start+20, len(batch))]
				sendErr := send(ctx, importString(credential["url"]), importString(credential["secret"]), coverageAlertMessage(account, name, zone, window, now, part))
				state, detail := "sent", ""
				if sendErr != nil {
					state, detail = "failed", sendErr.Error()
					if len(detail) > 500 {
						detail = detail[:500]
					}
					log.Printf("coverage_feishu_failed account=%d cadence=%s error=%v", accountID, cadence, sendErr)
				}
				for _, item := range part {
					if _, err := a.db.ExecContext(ctx, "UPDATE coverage_period_alerts SET status=?,error=?,attempts=attempts+1,last_attempt_at=?,sent_at=CASE WHEN ?='sent' THEN ? ELSE NULL END WHERE id=?", state, detail, stamp, state, stamp, item.ID); err != nil {
						return err
					}
				}
			}
		}
	}
	var remaining int
	if err := a.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM coverage_period_alerts WHERE soap_account_id=? AND cadence=? AND report_date=? AND status IN ('pending','failed') AND attempts<5", accountID, cadence, window.End).Scan(&remaining); err != nil {
		return err
	}
	if remaining == 0 {
		finished = "success"
	}
	return nil
}

package main

import (
	"context"
	"database/sql"
	"strconv"
	"time"
)

// Dispatch at the first successful sync in each Beijing hour. Keep this
// separate from the legacy Pacific schedule for period comparisons.
var checkpointHours = [...]int{10, 17}

func checkpointDue(now time.Time) bool {
	hour := now.UTC().Add(8 * time.Hour).Hour()
	for _, h := range checkpointHours {
		if hour == h {
			return true
		}
	}
	return false
}

// Tie delivery to a ledger ownership interval, even if a link later returns
// to the same channel. Legacy intraday events are retained for audit only.
func checkpointKeySQL(id, age string) string {
	return dbSQL("'ledger:'||"+id+"||':T+'||"+age, "CONCAT('ledger:',"+id+",':T+',"+age+")")
}

// The scheduled sync serializes account passes. Re-read the journal before
// every delivery attempt; a recovery must never replay a stale queued amount.
func (a *app) checkpointAlerts(ctx context.Context, account map[string]any, now time.Time, send func(context.Context, string, string, string) error) error {
	config, err := a.currentRegressionConfig()
	if err != nil {
		return err
	}
	id := intMap(account, "id")
	yesterday, err := localGamDateAt(importString(account["rest_network_timezone"]), now, -1)
	if err != nil {
		return err
	}
	query := checkpointRollbacksSQL([]string{"u.soap_account_id=?", "k.source_kind='G'", "k.channel_id>0",
		"NOT EXISTS (SELECT 1 FROM link_metadata m WHERE m.network_code=a.network_code AND m.domain=k.site_domain AND m.notes LIKE '" + deletedLinkMarker + "%')"}, false) + `
 SELECT v.* FROM reductions v WHERE v.latestDate>=? AND v.latestDate<=? AND v.day1>? AND v.revenueDelta<0
 AND -v.revenueDelta*100.0/v.day1>=? ORDER BY statDate,domain,id`
	today, err := localGamDateAt(importString(account["rest_network_timezone"]), now, 0)
	if err != nil {
		return err
	}
	rows, err := a.db.QueryContext(ctx, query, id, yesterday, today, config.MinRevenue, config.MinDropPercent-1e-9)
	if err != nil {
		return err
	}
	items, err := scanMaps(rows)
	if err != nil {
		return err
	}
	byDate := map[string][]regressionAlert{}
	for _, row := range items {
		domain, date := importString(row["domain"]), importString(row["statDate"])
		if !isInventorySubdomain(domain) {
			continue
		}
		before, after := numberValue(row["day1"]), numberValue(row["latest"])
		key := "ledger:" + strconv.FormatInt(intMap(row, "id"), 10) + ":T+" + strconv.FormatInt(intMap(row, "latestDay"), 10)
		var eventID, attempts int64
		var state string
		var previous float64
		var last sql.NullString
		err = a.db.QueryRowContext(ctx, `SELECT e.id,e.alert_status,e.new_revenue,e.send_attempts,e.last_attempt_at
   FROM regression_runs r JOIN regression_events e ON e.run_id=r.id
   WHERE r.soap_account_id=? AND r.cadence='checkpoint' AND r.detail=? ORDER BY e.id DESC LIMIT 1`, id, key).Scan(&eventID, &state, &previous, &attempts, &last)
		switch {
		case err == sql.ErrNoRows:
			// Only escalate a further loss. An unchanged amount on the
			// next checkpoint must not produce the same alert again.
			var alreadySent int
			err = a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM regression_runs r JOIN regression_events e ON e.run_id=r.id
            WHERE r.soap_account_id=? AND r.cadence='checkpoint' AND r.detail LIKE ? AND e.alert_status='sent' AND ROUND(e.new_revenue-?,9)<=0`, id, "ledger:"+strconv.FormatInt(intMap(row, "id"), 10)+":T+%", after).Scan(&alreadySent)
			if err != nil {
				return err
			}
			if alreadySent > 0 {
				continue
			}
			state = "pending"
			if !config.Enabled || config.Ciphertext == "" {
				state = "disabled"
			}
			eventID, err = a.queueCheckpoint(ctx, id, key, row, state)
			if err != nil {
				return err
			}
		case err != nil:
			return err
		case state != "pending" && state != "failed":
			continue
		case attempts >= 5 || last.String > now.UTC().Add(-15*time.Minute).Format(time.DateTime):
			continue
		case previous != after:
			if _, err = a.db.ExecContext(ctx, "UPDATE regression_events SET new_revenue=? WHERE id=? AND alert_status IN ('pending','failed')", after, eventID); err != nil {
				return err
			}
		}
		if state == "disabled" || !checkpointDue(now) {
			continue
		}
		byDate[date] = append(byDate[date], regressionAlert{ID: eventID, Domain: domain, DetectedAtUTC: importString(row["latestAt"]), Checkpoint: intMap(row, "latestDay"), ChannelID: intMap(row, "channel_id"), Old: regressionMeasure{Revenue: before}, New: regressionMeasure{Revenue: after}})
	}
	for date, alerts := range byDate {
		a.sendRegressionBatch(ctx, account, regressionWindow{Cadence: "checkpoint", Start: date, End: date}, alerts, now, send)
	}
	return nil
}

func (a *app) queueCheckpoint(ctx context.Context, accountID int64, key string, row map[string]any, state string) (int64, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	date := importString(row["statDate"])
	run, err := tx.ExecContext(ctx, `INSERT INTO regression_runs(soap_account_id,cadence,period_start,period_end,status,detail)
 VALUES(?,'checkpoint',?,?,'success',?)`, accountID, date, date, key)
	if err != nil {
		return 0, err
	}
	runID, err := run.LastInsertId()
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO regression_events(run_id,soap_account_id,cadence,period_start,period_end,domain,old_revenue,new_revenue,old_requests,new_requests,old_impressions,new_impressions,old_clicks,new_clicks,alert_status)
 SELECT ?,?,'checkpoint',?,?,?,b.raw_revenue,n.raw_revenue,b.requests,n.requests,b.impressions,n.impressions,b.clicks,n.clicks,?
 FROM revenue_raw_snapshots b JOIN revenue_raw_snapshots n ON n.id=? WHERE b.id=?`, runID, accountID, date, date, row["domain"], state, row["latestId"], row["baselineId"])
	if err != nil {
		return 0, err
	}
	eventID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if eventID <= 0 {
		return 0, sql.ErrNoRows
	}
	return eventID, tx.Commit()
}

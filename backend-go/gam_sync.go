package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
)

func (a *app) gamNetwork(ctx context.Context, account map[string]any) (map[string]any, error) {
	network := importString(account["network_code"])
	token, err := a.tokenFor(ctx, account)
	if err != nil {
		return nil, err
	}
	result, err := a.gamRequest(ctx, network, token, "networks/"+network, http.MethodGet, nil, nil)
	if err != nil {
		return nil, err
	}
	if result["name"] != "networks/"+network || importString(result["timeZone"]) == "" {
		return nil, errors.New("gam_network_mismatch")
	}
	return result, nil
}
func (a *app) configureGam(ctx context.Context, account map[string]any, channelID, upstreamID, divisor int64, actor string) (map[string]any, error) {
	id := intMap(account, "id")
	if !a.lockGam(id) {
		return nil, errors.New("gam_account_busy")
	}
	defer a.unlockGam(id)
	if (divisor != 1 && divisor != 1000000) || !a.exists("SELECT id FROM channels WHERE id=? AND (status='active' OR (status='sync_only' AND internal_only=1 AND email='pending-gam@internal.invalid'))", channelID) || !a.exists("SELECT id FROM upstream_accounts WHERE id=? AND status='active' AND soap_account_id=?", upstreamID, id) {
		return nil, errors.New("invalid_rest_report_mapping")
	}
	network, err := a.gamNetwork(ctx, account)
	if err != nil {
		return nil, err
	}
	code := importString(account["network_code"])
	token, err := a.tokenFor(ctx, account)
	if err != nil {
		return nil, err
	}
	timezone := importString(network["timeZone"])
	today, err := localGamDate(timezone, 0)
	if err != nil {
		return nil, err
	}
	yesterday, err := localGamDate(timezone, -1)
	if err != nil {
		return nil, err
	}
	reportName := importString(account["rest_report_name"])
	if reportName != "" {
		report, err := a.gamRequest(ctx, code, token, reportName, http.MethodGet, nil, nil)
		if err != nil {
			return nil, err
		}
		if _, err = validateGamReport(report, code, true); err != nil {
			return nil, err
		}
	} else {
		report, err := a.createRestReport(ctx, code, token, yesterday, today)
		if err != nil {
			return nil, err
		}
		reportName = importString(report["name"])
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	oldChannel := intMap(account, "rest_channel_id")
	if oldChannel > 0 {
		_, err = tx.ExecContext(ctx, "INSERT INTO gam_channel_assignments(soap_account_id,channel_id,effective_from,created_by) SELECT ?,?,'1900-01-01',? WHERE NOT EXISTS (SELECT 1 FROM gam_channel_assignments WHERE soap_account_id=?)", id, oldChannel, actor, id)
		if err != nil {
			return nil, err
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE soap_accounts SET rest_report_name=?,rest_channel_id=?,rest_upstream_account_id=?,rest_money_divisor=?,rest_sync_enabled=0,rest_last_preview_at=NULL,rest_last_preview_rows=0,rest_network_timezone=?,updated_at=CURRENT_TIMESTAMP WHERE id=?", reportName, channelID, upstreamID, divisor, timezone, id)
	if err != nil {
		return nil, err
	}
	if oldChannel == 0 {
		_, err = tx.ExecContext(ctx, insertOnce("INSERT INTO gam_channel_assignments(soap_account_id,channel_id,effective_from,created_by) VALUES(?,?,'1900-01-01',?)", "soap_account_id"), id, channelID, actor)
	} else if oldChannel != channelID {
		_, err = tx.ExecContext(ctx, "INSERT INTO gam_channel_assignments(soap_account_id,channel_id,effective_from,created_by) VALUES(?,?,?,?)"+onConflictUpdate("soap_account_id,effective_from", "channel_id=excluded.channel_id,created_by=excluded.created_by"), id, channelID, today, actor)
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	a.audit(actor, "gam.report_configure", "gam_account", id, marshalText(map[string]any{"reportName": reportName, "channelId": channelID, "upstreamAccountId": upstreamID, "moneyDivisor": divisor}), "")
	return map[string]any{"reportName": reportName, "channelId": channelID, "upstreamAccountId": upstreamID, "moneyDivisor": divisor, "timeZone": timezone}, nil
}
func (a *app) gamMapping(account map[string]any) (int64, string, error) {
	id, channelID, upstreamID, divisor := intMap(account, "id"), intMap(account, "rest_channel_id"), intMap(account, "rest_upstream_account_id"), intMap(account, "rest_money_divisor")
	if importString(account["rest_report_name"]) == "" || channelID == 0 || upstreamID == 0 || (divisor != 1 && divisor != 1000000) {
		return 0, "", errors.New("rest_report_not_configured")
	}
	if !a.exists("SELECT id FROM channels WHERE id=? AND (status='active' OR (status='sync_only' AND internal_only=1 AND email='pending-gam@internal.invalid'))", channelID) {
		return 0, "", errors.New("rest_report_mapping_inactive")
	}
	upstream, err := firstMap(a.db, "SELECT account_key accountKey FROM upstream_accounts WHERE id=? AND soap_account_id=? AND status='active'", upstreamID, id)
	if err != nil {
		return 0, "", errors.New("rest_report_mapping_inactive")
	}
	return channelID, importString(upstream["accountKey"]), nil
}
func (a *app) executeGam(ctx context.Context, account map[string]any, start, end string, write bool) (out map[string]any, failure error) {
	id := intMap(account, "id")
	if !a.lockGam(id) {
		return nil, errors.New("gam_account_busy")
	}
	defer a.unlockGam(id)
	account, err := a.gamAccount(id)
	if err != nil {
		return nil, err
	}
	begun := time.Now()
	timings := map[string]int64{}
	checkpoint := func(stage string) { timings[stage] = time.Since(begun).Milliseconds() }
	channelID, accountKey, err := a.gamMapping(account)
	if err != nil {
		return nil, err
	}
	timezone := importString(account["rest_network_timezone"])
	if timezone == "" {
		network, networkErr := a.gamNetwork(ctx, account)
		if networkErr != nil {
			return nil, networkErr
		}
		timezone = importString(network["timeZone"])
		if _, err = a.db.ExecContext(ctx, "UPDATE soap_accounts SET rest_network_timezone=?,updated_at=CURRENT_TIMESTAMP WHERE id=?", timezone, id); err != nil {
			return nil, err
		}
	}
	if start == "" {
		start, err = localGamDate(timezone, -1)
		if err != nil {
			return nil, err
		}
	}
	if end == "" {
		end, err = localGamDate(timezone, 0)
		if err != nil {
			return nil, err
		}
	}
	if !validDate(start) || !validDate(end) {
		return nil, errors.New("invalid_report_date")
	}
	first, _ := time.Parse("2006-01-02", start)
	last, _ := time.Parse("2006-01-02", end)
	if start > end || last.Sub(first) > 31*24*time.Hour {
		return nil, errors.New("invalid_report_range")
	}
	var runID int64
	if write {
		runID, err = execID(a.db, "INSERT INTO soap_sync_runs(soap_account_id,channel_id,window_start,window_end,status,stage) VALUES(?,?,?,?,'running','authorizing')", id, channelID, start, end)
		if err != nil {
			return nil, err
		}
		defer func() {
			if failure == nil {
				return
			}
			detail := failure.Error()
			if len(detail) > 1000 {
				detail = detail[:1000]
			}
			_, _ = a.db.Exec("UPDATE soap_sync_runs SET status='failed',stage='failed',error=?,timings_json=?,finished_at=CURRENT_TIMESTAMP WHERE id=? AND status='running'", detail, marshalText(timings), runID)
		}()
	}
	stage := func(value string) {
		if write {
			_, _ = a.db.ExecContext(ctx, "UPDATE soap_sync_runs SET stage=? WHERE id=?", value, runID)
		}
	}
	result, err := a.fetchAndNormalizeGam(ctx, account, channelID, accountKey, start, end, write, runID, stage, checkpoint)
	if err != nil {
		return nil, err
	}
	code := importString(account["network_code"])
	facts := result.facts
	assignments, err := a.gamChannelAssignments(id, channelID, end)
	if err != nil {
		return nil, err
	}
	domainAssignments, err := a.gamDomainChannelAssignments(end, id)
	if err != nil {
		return nil, err
	}
	affected := map[int64]bool{channelID: true}
	type assignmentKey struct{ date, domain string }
	resolved := make(map[assignmentKey]int64)
	for _, fact := range facts {
		key := assignmentKey{importString(fact["reportDate"]), importString(fact["domain"])}
		assigned, known := resolved[key]
		if !known {
			assigned = channelForGamDomainDate(domainAssignments, key.date, key.domain, channelForGamDate(assignments, key.date))
			resolved[key] = assigned
		}
		// The raw fact needs a valid source channel FK even while settlement is pending.
		if assigned == 0 {
			assigned = channelForGamDate(assignments, key.date)
		}
		fact["channelId"] = assigned
		affected[assigned] = true
	}
	if write {
		stage("writing")
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if err = lockUnitDays(ctx, tx); err != nil {
			return nil, err
		}
		previous, previousErr := tx.QueryContext(ctx, "SELECT DISTINCT channel_id FROM revenue_facts WHERE account=? AND report_date BETWEEN ? AND ? AND source_file LIKE ?", accountKey, start, end, "gam-rest:"+code+":%")
		if previousErr != nil {
			return nil, previousErr
		}
		hadFacts := false
		for previous.Next() {
			hadFacts = true
			var prior int64
			if err = previous.Scan(&prior); err != nil {
				break
			}
			affected[prior] = true
		}
		previousErr = previous.Err()
		previous.Close()
		if err != nil {
			return nil, err
		}
		if previousErr != nil {
			return nil, previousErr
		}
		pullDate, err := localGamDate(timezone, 0)
		if err != nil {
			return nil, err
		}
		pull := revenuePull{origin: "gam", run: runID, date: pullDate, start: start, end: end, account: accountKey, file: "gam-rest:" + code + ":" + start + "_" + end}
		if len(facts) == 0 {
			if hadFacts {
				return nil, errors.New("empty_report_would_remove_facts")
			}
			if err = recordRevenuePull(ctx, tx, pull); err != nil {
				return nil, err
			}
			if err = tx.Commit(); err != nil {
				return nil, err
			}
			if result.reportName != importString(account["rest_report_name"]) {
				if _, err = a.db.ExecContext(ctx, "UPDATE soap_accounts SET rest_report_name=?,updated_at=CURRENT_TIMESTAMP WHERE id=?", result.reportName, id); err != nil {
					return nil, err
				}
			}
			_, err = a.db.ExecContext(ctx, "UPDATE soap_sync_runs SET status='success',stage='complete',rows_written=0,timings_json=?,finished_at=CURRENT_TIMESTAMP WHERE id=?", marshalText(timings), runID)
			return map[string]any{"rows": 0, "start": start, "end": end, "revenue": 0, "moneyDivisor": intMap(account, "rest_money_divisor"), "timingsMs": timings}, err
		}
		if hadFacts && start != end {
			days, err := tx.QueryContext(ctx, "SELECT DISTINCT report_date FROM "+dbSQL("revenue_facts", "adx_unit_daily")+" WHERE account=? AND report_date BETWEEN ? AND ? AND source_file LIKE ?", accountKey, start, end, "gam-rest:"+code+":%")
			if err != nil {
				return nil, err
			}
			seen := map[string]bool{}
			for k := range resolved {
				seen[k.date] = true
			}
			for days.Next() {
				var day string
				if err = days.Scan(&day); err != nil {
					days.Close()
					return nil, err
				}
				if !seen[day] {
					days.Close()
					return nil, errors.New("incomplete_report_would_remove_day")
				}
			}
			days.Close()
			if err = days.Err(); err != nil {
				return nil, err
			}
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM revenue_facts WHERE account=? AND report_date BETWEEN ? AND ? AND source_file LIKE ?", accountKey, start, end, "gam-rest:"+code+":%")
		if err != nil {
			return nil, err
		}
		if err = writeGamFacts(ctx, tx, facts); err != nil {
			return nil, err
		}
		domains := make([]string, 0, len(resolved))
		seenDomains := make(map[string]bool)
		for key := range resolved {
			if !seenDomains[key.domain] && len(key.domain) <= 253 && hostnamePattern.MatchString(key.domain) {
				domains = append(domains, key.domain)
				seenDomains[key.domain] = true
			}
		}
		if err = storeGamDomains(ctx, tx, code, domains); err != nil {
			return nil, err
		}
		if result.reportName != importString(account["rest_report_name"]) {
			_, err = tx.ExecContext(ctx, "UPDATE soap_accounts SET rest_report_name=?,updated_at=CURRENT_TIMESTAMP WHERE id=?", result.reportName, id)
			if err != nil {
				return nil, err
			}
		}
		if err = refreshUnitDays(ctx, tx, start, end); err != nil {
			return nil, err
		}
		if err = recordRevenuePull(ctx, tx, pull); err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		for affectedChannel := range affected {
			a.refreshDailySafely(affectedChannel, start, end)
		}
		checkpoint("persist")
		_, err = a.db.ExecContext(ctx, "UPDATE soap_sync_runs SET status='success',stage='complete',rows_read=?,rows_written=?,timings_json=?,finished_at=CURRENT_TIMESTAMP WHERE id=?", result.rowsRead, len(facts), marshalText(timings), runID)
		if err != nil {
			return nil, err
		}
	} else {
		_, err = a.db.ExecContext(ctx, "UPDATE soap_accounts SET rest_last_preview_at=CURRENT_TIMESTAMP,rest_last_preview_rows=? WHERE id=?", len(facts), id)
		if err != nil {
			return nil, err
		}
		if result.reportName != importString(account["rest_report_name"]) {
			_, err = a.db.ExecContext(ctx, "UPDATE soap_accounts SET rest_report_name=?,updated_at=CURRENT_TIMESTAMP WHERE id=?", result.reportName, id)
			if err != nil {
				return nil, err
			}
		}
	}
	total := 0.0
	for _, f := range facts {
		total += numberValue(f["revenue"])
	}
	output := map[string]any{"start": start, "end": end, "rows": len(facts), "revenue": total, "moneyDivisor": intMap(account, "rest_money_divisor"), "timingsMs": timings}
	if !write {
		sample := make([]map[string]any, 0)
		for index, f := range facts {
			if index >= 10 {
				break
			}
			copy := make(map[string]any, len(f))
			for k, v := range f {
				if k != "rawJson" {
					copy[k] = v
				}
			}
			sample = append(sample, copy)
		}
		output["sample"] = sample
	}
	return output, nil
}

func storeGamDomains(ctx context.Context, tx *sql.Tx, network string, domains []string) error {
	if err := registerDiscoveredSubdomains(ctx, tx, network, domains); err != nil {
		return err
	}
	sort.Strings(domains)
	for len(domains) > 0 {
		n := min(len(domains), 250)
		args := make([]any, 0, n*2)
		for _, domain := range domains[:n] {
			args = append(args, network, domain)
		}
		statement := "INSERT INTO adx_gam_report_domains(network_code,domain) VALUES " + strings.TrimSuffix(strings.Repeat("(?,?),", n), ",")
		if _, err := tx.ExecContext(ctx, insertOnce(statement, "domain"), args...); err != nil {
			return err
		}
		domains = domains[n:]
	}
	return nil
}

// Only create missing inventory rows. A repeat discovery must preserve manual ownership.
func isInventorySubdomain(domain string) bool {
	if len(domain) > 253 || !hostnamePattern.MatchString(domain) || net.ParseIP(domain) != nil {
		return false
	}
	parts := strings.Split(domain, ".")
	if len(parts) < 3 {
		return false
	}
	suffix := strings.Join(parts[len(parts)-2:], ".")
	return len(parts) != 3 || !(strings.Contains(" github.io pages.dev vercel.app netlify.app blogspot.com appspot.com ", " "+suffix+" ") || (len(parts[2]) == 2 && strings.Contains(" co com net org edu gov ac or ne ", " "+parts[1]+" ")))
}

func registerDiscoveredSubdomains(ctx context.Context, tx *sql.Tx, network string, domains []string) error {
	args := make([]any, 0)
	for _, raw := range domains {
		domain := normalizedDomain(raw)
		if !isInventorySubdomain(domain) {
			continue
		}
		args = append(args, network, domain)
	}
	for len(args) > 0 {
		n := min(len(args)/2, 250)
		sqlText := "INSERT INTO link_metadata(network_code,domain,is_manual,channel_assigned,updated_by) VALUES " + strings.TrimSuffix(strings.Repeat("(?,?,1,1,'gam-discovery'),", n), ",")
		if _, err := tx.ExecContext(ctx, insertOnce(sqlText, "domain"), args[:n*2]...); err != nil {
			return err
		}
		args = args[n*2:]
	}
	return nil
}

// Preserve row order and the enclosing replacement transaction while amortizing SQL calls.
func writeGamFacts(ctx context.Context, tx *sql.Tx, facts []map[string]any) error {
	const batchSize = 50
	const insert = "INSERT INTO revenue_facts(channel_id,report_date,hour,url,domain,account,ad_unit,ad_unit_id,country,requests,matched_requests,impressions,clicks,revenue,source_file,raw_json) VALUES"
	const row = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	conflict := onConflictUpdate("channel_id,report_date,hour,url,account,ad_unit,ad_unit_id,country", "requests=excluded.requests,matched_requests=excluded.matched_requests,impressions=excluded.impressions,clicks=excluded.clicks,revenue=excluded.revenue,domain=excluded.domain,source_file=excluded.source_file,raw_json=excluded.raw_json,imported_at=CURRENT_TIMESTAMP")
	for len(facts) > 0 {
		count := min(len(facts), batchSize)
		args := make([]any, 0, count*16)
		for _, f := range facts[:count] {
			args = append(args, f["channelId"], f["reportDate"], f["hour"], f["url"], f["domain"], f["account"], f["adUnit"], f["adUnitId"], f["country"], f["requests"], f["matched"], f["impressions"], f["clicks"], f["revenue"], f["sourceFile"], f["rawJson"])
		}
		query := insert + row + strings.Repeat(","+row, count-1) + conflict
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		facts = facts[count:]
	}
	return nil
}

type gamNormalized struct {
	facts      []map[string]any
	rowsRead   int
	reportName string
}

func (a *app) fetchAndNormalizeGam(ctx context.Context, account map[string]any, channelID int64, accountKey, start, end string, write bool, runID int64, stage func(string), checkpoint func(string)) (gamNormalized, error) {
	network := importString(account["network_code"])
	token, err := a.tokenFor(ctx, account)
	if err != nil {
		return gamNormalized{}, err
	}
	checkpoint("oauth")
	stage("preparing_report")
	active, err := a.setRestReportRange(ctx, network, token, importString(account["rest_report_name"]), start, end)
	if err != nil {
		return gamNormalized{}, err
	}
	if _, err = validateGamReport(active, network, false); err != nil {
		return gamNormalized{}, err
	}
	checkpoint("report_setup")
	stage("fetching_report")
	fetched, err := a.fetchRestReport(ctx, network, token, importString(active["name"]))
	if err != nil {
		return gamNormalized{}, err
	}
	checkpoint("remote_report")
	if write {
		_, _ = a.db.ExecContext(ctx, "UPDATE soap_sync_runs SET rows_read=? WHERE id=?", len(fetched.rows), runID)
	}
	if !dateRangeMatches(fetched.dateRanges[0], start, end) {
		return gamNormalized{}, errors.New("rest_report_range_mismatch")
	}
	source := "gam-rest:" + network + ":" + start + "_" + end
	facts, err := normalizeRestRows(fetched.rows, channelID, accountKey, source, intMap(account, "rest_money_divisor"))
	if err != nil {
		return gamNormalized{}, err
	}
	for _, fact := range facts {
		date := importString(fact["reportDate"])
		if date < start || date > end {
			return gamNormalized{}, errors.New("rest_report_row_outside_range")
		}
		raw := importString(fact["url"])
		fact["url"] = raw
		fact["domain"] = normalizedDomain(raw)
	}
	checkpoint("normalize")
	return gamNormalized{facts: facts, rowsRead: len(fetched.rows), reportName: importString(active["name"])}, nil
}
func (a *app) activateGam(account map[string]any, actor string) error {
	id := intMap(account, "id")
	if intMap(account, "enabled") != 1 {
		return errors.New("invalid_gam_account_status")
	}
	if importString(account["rest_report_name"]) == "" || importString(account["rest_last_preview_at"]) == "" {
		return errors.New("rest_preview_required")
	}
	if intMap(account, "rest_last_preview_rows") < 1 {
		var hasHistory bool
		if err := a.db.QueryRow("SELECT EXISTS(SELECT 1 FROM soap_sync_runs WHERE soap_account_id=? AND rows_written>0)", id).Scan(&hasHistory); err != nil {
			return err
		}
		if hasHistory {
			return errors.New("rest_preview_required")
		}
	}
	if _, _, err := a.gamMapping(account); err != nil {
		return err
	}
	_, err := a.db.Exec("UPDATE soap_accounts SET rest_sync_enabled=1,updated_at=CURRENT_TIMESTAMP WHERE id=?", id)
	if err != nil {
		return err
	}
	a.audit(actor, "gam.sync_activate", "gam_account", id, marshalText(map[string]any{"reportName": account["rest_report_name"]}), "")
	return nil
}
func (a *app) pauseGam(account map[string]any, actor string) error {
	id := intMap(account, "id")
	_, err := a.db.Exec("UPDATE soap_accounts SET rest_sync_enabled=0,updated_at=CURRENT_TIMESTAMP WHERE id=?", id)
	if err == nil {
		a.audit(actor, "gam.sync_pause", "gam_account", id, "", "")
	}
	return err
}
func (a *app) runScheduledGamSync() {
	a.gamMu.Lock()
	if a.gamScheduled {
		a.gamMu.Unlock()
		return
	}
	a.gamScheduled = true
	a.gamMu.Unlock()
	defer func() { a.gamMu.Lock(); a.gamScheduled = false; a.gamMu.Unlock() }()
	accounts, err := queryMaps(a.db, "SELECT id FROM soap_accounts WHERE status='active' AND rest_sync_enabled=1 AND enabled=1 ORDER BY id")
	if err != nil {
		log.Printf("gam_rest_sync_accounts_failed: %v", err)
		return
	}
	var synced []int64
	for _, account := range accounts {
		id := intMap(account, "id")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		result, err := a.executeGam(ctx, account, "", "", true)
		cancel()
		if err != nil {
			log.Printf("gam_rest_sync_failed account=%d error=%v", id, err)
			continue
		}
		log.Printf("gam_rest_sync_complete account=%d timings=%s", id, marshalText(result["timingsMs"]))
		synced = append(synced, id)
	}
	for _, id := range synced {
		account, err := a.gamAccount(id)
		if err != nil {
			log.Printf("gam_alert_account_failed account=%d error=%v", id, err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		if err := a.runCoverageAlertsAt(ctx, account, time.Now(), postFeishu); err != nil {
			log.Printf("coverage_alert_check_failed account=%d error=%v", id, err)
		}
		a.runRegressionForAccount(ctx, account)
		cancel()
	}
	a.warmDefaultReports()
}

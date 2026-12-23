package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

type botReportSender func(context.Context, string, string, string) error

func botReportDate(now time.Time) (string, bool) {
	zone, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return "", false
	}
	local := now.In(zone)
	minutes := local.Hour()*60 + local.Minute()
	if minutes >= 23*60+45 {
		return local.Format("2006-01-02"), true
	}
	// A short catch-up window covers a restart shortly after midnight.
	if minutes < 6*60 {
		return local.AddDate(0, 0, -1).Format("2006-01-02"), true
	}
	return "", false
}

func botReportScheduledInstant(date string) time.Time {
	zone, _ := time.LoadLocation("Asia/Shanghai")
	instant, _ := time.ParseInLocation("2006-01-02 15:04", date+" 23:45", zone)
	return instant
}

func (a *app) botReportConfig() (bool, string, error) {
	var enabled int
	var ciphertext string
	err := a.db.QueryRow("SELECT enabled,webhook_ciphertext FROM bot_report_settings WHERE id=1").Scan(&enabled, &ciphertext)
	return enabled == 1, ciphertext, err
}

func (a *app) botReportSuppressedNetworks() map[string]bool {
	var raw string
	if err := a.db.QueryRow("SELECT suppressed_networks FROM bot_report_settings WHERE id=1").Scan(&raw); err != nil {
		return nil
	}
	result := map[string]bool{}
	for _, value := range strings.Split(raw, ",") {
		if network := strings.TrimSpace(value); network != "" {
			result[network] = true
		}
	}
	return result
}

func (a *app) botReportLast() any {
	rows, err := queryMaps(a.db, "SELECT report_date reportDate,status,attempts,last_attempt_at lastAttemptAt,sent_at sentAt,error FROM bot_report_deliveries ORDER BY report_date DESC LIMIT 1")
	if err != nil || len(rows) == 0 {
		return nil
	}
	return rows[0]
}

// Preserve every settlement key while combining hourly/country rows before
// evaluating effective share rules.
const botReportGroupedFacts = "(SELECT source_file,account,report_date,channel_id,ad_unit,domain,SUM(revenue) revenue,COUNT(*) factRows,MAX(imported_at) lastImport FROM revenue_facts WHERE report_date=? AND source_file LIKE ? AND domain<>'' AND (revenue<>0 OR requests<>0 OR matched_requests<>0 OR impressions<>0 OR clicks<>0) GROUP BY source_file,account,report_date,channel_id,ad_unit,domain) rf"

// Use the same precedence as link management. An explicit unassignment or
// future start blocks all inherited owners, even when a fact has a channel ID.
func (a *app) botReportAccountChannelTotals(date string, account map[string]any) ([]map[string]any, error) {
	code := fieldString(account, "network_code")
	id := intMap(account, "id")
	override := "(SELECT d.channel_id FROM gam_domain_channel_assignments d WHERE d.effective_from<=rf.report_date AND (d.root_domain=rf.domain OR rf.domain LIKE " + dbSQL("'%.'||d.root_domain", "CONCAT('%.',d.root_domain)") + ") ORDER BY LENGTH(d.root_domain) DESC,d.effective_from DESC LIMIT 1)"
	// Never substitute a network's import/default channel for a missing link.
	owner := "CASE WHEN m.notes LIKE '" + deletedLinkMarker + "%' THEN 0 WHEN m.channel_assigned=1 THEN CASE WHEN m.channel_start_date>rf.report_date THEN NULL ELSE m.channel_id END ELSE COALESCE(" + override + ",m.channel_id,(SELECT cd.channel_id FROM channel_domains cd WHERE cd.domain=rf.domain AND (cd.gam_account_id=? OR cd.gam_account_id IS NULL) ORDER BY cd.gam_account_id DESC LIMIT 1)) END"
	source := "(SELECT rf.*, " + owner + " AS owner_id FROM " + botReportGroupedFacts + " LEFT JOIN link_metadata m ON m.network_code=? AND m.domain=rf.domain) f"
	upstream := "f.revenue*(" + upstreamShareSQL("f") + ")/100.0"
	share := channelRuleShareWithFallbackSQL("f", "c.id", mappedDomainSQL("f"), "0")
	query := "SELECT c.id channelId,c.name channelName,f.domain,SUM(f.factRows) AS rowCount,MAX(f.lastImport) lastImport,SUM(f.revenue) grossRevenue,SUM(" + upstream + ") upstreamRevenue,SUM((" + upstream + ")*(" + share + ")/100.0) channelRevenue FROM " + source +
		" JOIN channels c ON c.id=f.owner_id AND c.status='active' AND c.internal_only=0 AND TRIM(c.name)<>'' GROUP BY c.id,c.name,f.domain ORDER BY c.id,f.domain"
	return queryMaps(a.db, query, id, date, "gam-rest:"+code+":%", code)
}

func botSubdomain(host string) bool {
	// The link catalog treats hosted subdomains such as x.pages.dev as links.
	if len(host) > 253 || !hostnamePattern.MatchString(host) || net.ParseIP(host) != nil {
		return false
	}
	parts := strings.Split(host, ".")
	if len(parts) < 3 {
		return false
	}
	switch strings.Join(parts[len(parts)-2:], ".") {
	case "co.uk", "com.cn", "com.au", "co.jp", "co.kr":
		return len(parts) > 3
	}
	return true
}

func (a *app) botReportTotalsAt(now time.Time) (map[string]any, error) {
	accounts, err := queryMaps(a.db, "SELECT id,name,network_code,status,rest_report_name,rest_last_preview_at,rest_sync_enabled,rest_channel_id,rest_network_timezone,channel_locked_to_account FROM soap_accounts WHERE enabled=1 AND status='active' ORDER BY id")
	if err != nil {
		return nil, err
	}
	result := map[string]any{"rows": float64(0), "grossRevenue": float64(0), "upstreamRevenue": float64(0), "channelRevenue": float64(0), "lastImport": nil}
	items := make([]map[string]any, 0)
	suppressedNetworks := a.botReportSuppressedNetworks()
	for _, account := range accounts {
		if suppressedNetworks[importString(account["network_code"])] {
			continue
		}
		zone := fieldString(account, "rest_network_timezone")
		if _, e := time.LoadLocation(zone); zone == "" || e != nil {
			zone = "UTC"
		}
		date, err := localGamDateAt(zone, now, 0)
		if err != nil {
			return nil, err
		}
		domains, err := a.botReportAccountChannelTotals(date, account)
		if err != nil {
			return nil, err
		}
		var item map[string]any
		var health map[string]any
		for _, d := range domains {
			if !botSubdomain(fieldString(d, "domain")) {
				continue
			}
			if health == nil {
				health, err = a.gamDailySyncHealth(account, date, now, numberValue(d["rowCount"]))
				if err != nil {
					return nil, err
				}
			}
			if item == nil || intMap(item, "channelId") != intMap(d, "channelId") {
				item = map[string]any{"name": account["name"], "networkCode": account["network_code"], "channelName": d["channelName"], "channelId": d["channelId"], "timeZone": zone, "date": date, "syncHealth": health}
				items = append(items, item)
			}
			item["linkCount"] = intMap(item, "linkCount") + 1
			item["rows"] = numberValue(item["rows"]) + numberValue(d["rowCount"])
			item["revenue"] = numberValue(item["revenue"]) + numberValue(d["grossRevenue"])
			item["upstreamSettlement"] = numberValue(item["upstreamSettlement"]) + numberValue(d["upstreamRevenue"])
			item["channelRevenue"] = numberValue(item["channelRevenue"]) + numberValue(d["channelRevenue"])
			if last := fieldString(d, "lastImport"); last > fieldString(result, "lastImport") {
				result["lastImport"] = last
			}
		}
	}
	for _, item := range items {
		gross, upstream, channel := numberValue(item["revenue"]), numberValue(item["upstreamSettlement"]), numberValue(item["channelRevenue"])
		item["profit"] = upstream - channel
		item["upstreamSharePercent"] = ratio(upstream, gross) * 100
		result["rows"] = numberValue(result["rows"]) + numberValue(item["rows"])
		result["grossRevenue"] = numberValue(result["grossRevenue"]) + gross
		result["upstreamRevenue"] = numberValue(result["upstreamRevenue"]) + upstream
		result["channelRevenue"] = numberValue(result["channelRevenue"]) + channel
	}
	result["upstreamSharePercent"] = ratio(numberValue(result["upstreamRevenue"]), numberValue(result["grossRevenue"])) * 100
	result["accounts"] = items
	return result, nil
}

func dailyDollars(amount float64) string {
	if amount != 0 && amount > -0.01 && amount < 0.01 {
		return fmt.Sprintf("$%.6f", amount)
	}
	return fmt.Sprintf("$%.2f", amount)
}

func botReportMessage(date string, now time.Time, totals map[string]any) string {
	if numberValue(totals["rows"]) == 0 {
		return ""
	}
	zone, _ := time.LoadLocation("Asia/Shanghai")
	stamp := now.In(zone).Format("2006-01-02 15:04")
	lines := []string{"【AdX 每日经营汇报】", "汇报批次：" + date + "（北京时间）",
		"统计时间：" + stamp + "（Asia/Shanghai）"}
	lines = append(lines, "仅统计已关联渠道且有投放数据的子域名")
	gross := numberValue(totals["grossRevenue"])
	upstream := numberValue(totals["upstreamRevenue"])
	channel := numberValue(totals["channelRevenue"])
	profit := upstream - channel
	lines = append(lines, "流水（GAM REST 原始收入）："+dailyDollars(gross),
		"上游应结算："+dailyDollars(upstream),
		fmt.Sprintf("上游结算比例（按流水加权）：%.2f%%", numberValue(totals["upstreamSharePercent"])),
		"平台留存（上游应结算 − 渠道结算）："+dailyDollars(profit),
		"渠道结算："+dailyDollars(channel))
	for index, account := range totals["accounts"].([]map[string]any) {
		lines = append(lines, "", fmt.Sprintf("账号明细 %d", index+1),
			fmt.Sprintf("账号：%s（Network %s）", importString(account["name"]), importString(account["networkCode"])),
			"渠道："+importString(account["channelName"]),
			fmt.Sprintf("数据日：%s（%s）", importString(account["date"]), importString(account["timeZone"])))
		lines = append(lines,
			"流水："+dailyDollars(numberValue(account["revenue"])),
			fmt.Sprintf("上游结算比例：%.2f%%", numberValue(account["upstreamSharePercent"])),
			"上游应结算："+dailyDollars(numberValue(account["upstreamSettlement"])),
			"平台留存："+dailyDollars(numberValue(account["profit"])),
			"渠道结算："+dailyDollars(numberValue(account["channelRevenue"])))
		lines = append(lines, fmt.Sprintf("有效子域名：%d 个", intMap(account, "linkCount")))
	}
	lines = append(lines, "结算额按配置测算，非实际到账；当天数据为发送时快照，GAM 后续修订以数据报告为准。")
	return strings.Join(lines, "\n")
}

func (a *app) botReportSettings(w http.ResponseWriter, _ *http.Request) {
	enabled, ciphertext, err := a.botReportConfig()
	if err != nil {
		writeError(w, 500, "bot_report_settings_unavailable")
		return
	}
	zone, _ := time.LoadLocation("Asia/Shanghai")
	date := time.Now().In(zone).Format("2006-01-02")
	totals, err := a.botReportTotalsAt(time.Now())
	if err != nil {
		writeError(w, 500, "bot_report_preview_unavailable")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "settings": map[string]any{
		"enabled": enabled, "webhookConfigured": ciphertext != "", "schedule": "23:45 Asia/Shanghai",
		"lastDelivery": a.botReportLast(),
	}, "preview": botReportPreview(date, totals)})
}

func botReportPreview(date string, totals map[string]any) map[string]any {
	rows := numberValue(totals["rows"])
	accounts := make([]map[string]any, 0)
	for _, original := range totals["accounts"].([]map[string]any) {
		item := make(map[string]any, len(original))
		for k, v := range original {
			item[k] = v
		}
		if numberValue(item["rows"]) == 0 {
			for _, k := range []string{"revenue", "upstreamSharePercent", "upstreamSettlement", "profit", "channelRevenue"} {
				item[k] = nil
			}
		}
		accounts = append(accounts, item)
	}
	result := map[string]any{"date": date, "rows": rows, "lastImport": totals["lastImport"], "accounts": accounts}
	if rows > 0 {
		result["revenue"] = numberValue(totals["grossRevenue"])
		result["upstreamSettlement"] = numberValue(totals["upstreamRevenue"])
		result["upstreamSharePercent"] = numberValue(totals["upstreamSharePercent"])
		result["channelRevenue"] = numberValue(totals["channelRevenue"])
		result["profit"] = numberValue(totals["upstreamRevenue"]) - numberValue(totals["channelRevenue"])
	}
	return result
}

func (a *app) updateBotReportSettings(w http.ResponseWriter, r *http.Request) error {
	input, ok := bodyMap(w, r)
	if !ok {
		return nil
	}
	enabled, ok := input["enabled"].(bool)
	if !ok {
		return errors.New("invalid_bot_report_enabled")
	}
	_, ciphertext, err := a.botReportConfig()
	if err != nil {
		return err
	}
	credential := map[string]any{"url": "", "secret": ""}
	if ciphertext != "" {
		credential, err = a.decryptCredential(ciphertext)
		if err != nil {
			return err
		}
	}
	if clear, _ := input["clearWebhook"].(bool); clear {
		credential["url"] = ""
	}
	if raw, exists := input["webhook"]; exists && raw != "" {
		url, valid := raw.(string)
		if !valid || !validFeishuWebhook(strings.TrimSpace(url)) {
			return errors.New("invalid_feishu_webhook")
		}
		credential["url"] = strings.TrimSpace(url)
	}
	url := importString(credential["url"])
	if enabled && url == "" {
		return errors.New("invalid_feishu_webhook_required")
	}
	ciphertext = ""
	if url != "" {
		ciphertext, err = a.encryptCredential(credential)
		if err != nil {
			return err
		}
	}
	flag := 0
	if enabled {
		flag = 1
	}
	_, err = a.db.ExecContext(r.Context(), "UPDATE bot_report_settings SET enabled=?,webhook_ciphertext=?,updated_at=CURRENT_TIMESTAMP WHERE id=1", flag, ciphertext)
	if err != nil {
		return err
	}
	a.audit(currentUser(r).Email, "bot_report.settings_update", "bot_report_settings", 1, marshalText(map[string]any{"enabled": enabled, "webhookConfigured": url != ""}), clientIP(r))
	a.botReportSettings(w, r)
	return nil
}

func (a *app) testBotReport(w http.ResponseWriter, r *http.Request) {
	_, ciphertext, err := a.botReportConfig()
	if err != nil || ciphertext == "" {
		writeError(w, 400, "bot_report_webhook_required")
		return
	}
	credential, err := a.decryptCredential(ciphertext)
	if err != nil {
		writeError(w, 500, "bot_report_credential_unavailable")
		return
	}
	zone, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Now()
	date := now.In(zone).Format("2006-01-02")
	totals, err := a.botReportTotalsAt(now)
	if err != nil {
		writeError(w, 500, "bot_report_preview_unavailable")
		return
	}
	if numberValue(totals["rows"]) == 0 {
		writeError(w, 409, "no_assigned_link_data")
		return
	}
	if err = postFeishu(r.Context(), importString(credential["url"]), importString(credential["secret"]), "【手动测试】\n"+botReportMessage(date, now, totals)); err != nil {
		log.Printf("bot_report_test_failed: %v", err)
		writeError(w, 502, "bot_report_send_failed")
		return
	}
	a.audit(currentUser(r).Email, "bot_report.test", "bot_report_settings", 1, "", clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}

// A successful empty import is valid. A stale or missing import must not
// silently turn into a partial delivery (or a permanently skipped day).
func (a *app) checkBotReportImports(ctx context.Context, scheduled time.Time) error {
	accounts, err := queryMaps(a.db, `SELECT s.id,s.network_code,s.rest_network_timezone FROM soap_accounts s
        WHERE s.enabled=1 AND s.status='active' AND s.rest_sync_enabled=1 AND
        (EXISTS (SELECT 1 FROM link_metadata m JOIN channels c ON c.id=m.channel_id WHERE m.network_code=s.network_code AND c.status='active' AND c.internal_only=0)
        OR EXISTS (SELECT 1 FROM channel_domains d WHERE d.gam_account_id=s.id OR d.gam_account_id IS NULL))`)
	if err != nil {
		return err
	}
	for _, acc := range accounts {
		day, err := localGamDateAt(fieldString(acc, "rest_network_timezone"), scheduled, 0)
		if err != nil {
			return err
		}
		var ok int
		err = a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM soap_sync_runs WHERE soap_account_id=? AND status='success' AND window_start<=? AND window_end>=? AND finished_at>=?)`,
			intMap(acc, "id"), day, day, scheduled.UTC().Add(-20*time.Minute).Format(time.DateTime)).Scan(&ok)
		if err != nil {
			return err
		}
		if ok != 1 {
			return fmt.Errorf("daily_report_waiting_for_import network=%s day=%s", fieldString(acc, "network_code"), day)
		}
	}
	return nil
}

func (a *app) runBotReportAt(ctx context.Context, now time.Time, send botReportSender) error {
	date, due := botReportDate(now)
	if !due {
		zone, err := time.LoadLocation("Asia/Shanghai")
		if err != nil {
			return err
		}
		// Retry a recorded missed report after the overnight recovery window.
		err = a.db.QueryRowContext(ctx, "SELECT report_date FROM bot_report_deliveries WHERE status NOT IN ('sent','skipped') AND report_date<? ORDER BY report_date LIMIT 1", now.In(zone).Format("2006-01-02")).Scan(&date)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
	}
	enabled, ciphertext, err := a.botReportConfig()
	if err != nil {
		return err
	}
	if !enabled || ciphertext == "" {
		return nil
	}
	clock := now.UTC().Format("2006-01-02 15:04:05")
	cutoff := now.Add(-15 * time.Minute).UTC().Format("2006-01-02 15:04:05")
	if _, err = a.db.ExecContext(ctx, insertOnce("INSERT INTO bot_report_deliveries(report_date) VALUES(?)", "report_date"), date); err != nil {
		return err
	}
	claim, err := a.db.ExecContext(ctx, "UPDATE bot_report_deliveries SET status='sending',attempts=attempts+1,last_attempt_at=?,error='' WHERE report_date=? AND status NOT IN ('sent','skipped') AND (last_attempt_at IS NULL OR last_attempt_at<=?)", clock, date, cutoff)
	if err != nil {
		return err
	}
	claimed, err := claim.RowsAffected()
	if err != nil || claimed == 0 {
		return err
	}
	status, detail, sentAt := "failed", "", any(nil)
	defer func() {
		_, _ = a.db.Exec("UPDATE bot_report_deliveries SET status=?,error=?,sent_at=? WHERE report_date=?", status, detail, sentAt, date)
	}()
	scheduled := botReportScheduledInstant(date)
	if err = a.checkBotReportImports(ctx, scheduled); err != nil {
		detail = err.Error()
		return err
	}
	totals, err := a.botReportTotalsAt(scheduled)
	if err == nil && numberValue(totals["rows"]) == 0 {
		status = "skipped"
		return nil
	}
	if err == nil {
		var credential map[string]any
		credential, err = a.decryptCredential(ciphertext)
		if err == nil {
			err = send(ctx, importString(credential["url"]), importString(credential["secret"]), botReportMessage(date, now, totals))
		}
	}
	if err != nil {
		detail = err.Error()
		if len(detail) > 500 {
			detail = detail[:500]
		}
		return err
	}
	status, sentAt = "sent", clock
	return nil
}

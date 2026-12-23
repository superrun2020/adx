package main

import (
	"database/sql"
	"time"
)

// A day with no local facts is only a confirmed empty GAM result when a
// successful run actually covered that day. Never infer this from a zero sum.
func (a *app) gamDailySyncHealth(account map[string]any, date string, now time.Time, factRows float64) (map[string]any, error) {
	result := map[string]any{"status": "pending", "message": "尚未完成该数据日的同步"}
	if fieldString(account, "status") != "active" {
		result["status"], result["message"] = "authorization_required", "账号授权尚未验证成功，请检查连接"
		return result, nil
	}
	if fieldString(account, "rest_report_name") == "" || (intMap(account, "rest_sync_enabled") != 1 && fieldString(account, "rest_last_preview_at") == "") {
		result["status"], result["message"] = "setup_required", "报表同步尚未配置完成，请重试连接验证"
		return result, nil
	}
	if intMap(account, "rest_sync_enabled") != 1 {
		result["status"], result["message"] = "paused", "自动同步已暂停"
		return result, nil
	}
	var status, started string
	var finished sql.NullString
	err := a.db.QueryRow("SELECT status,started_at,finished_at FROM soap_sync_runs WHERE soap_account_id=? AND window_start<=? AND window_end>=? ORDER BY id DESC LIMIT 1", intMap(account, "id"), date, date).Scan(&status, &started, &finished)
	if err == sql.ErrNoRows {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	result["lastAttemptAt"], result["finishedAt"] = started, finished.String
	switch status {
	case "failed":
		result["status"], result["message"] = "failed", "最近一次同步失败，请检查同步记录"
	case "running":
		result["status"], result["message"] = "syncing", "正在同步，暂未确认最新数据"
	case "success":
		result["status"], result["message"] = "ready", "同步成功"
		if factRows == 0 {
			result["status"], result["message"] = "empty", "当日无已同步投放明细（GAM 报表返回 0 行）。"
		}
		if stamp, parseErr := time.Parse(time.DateTime, finished.String); parseErr != nil || now.Sub(stamp) > 45*time.Minute {
			result["status"], result["message"] = "stale", "同步结果已超过 45 分钟，等待更新"
		}
	}
	return result, nil
}

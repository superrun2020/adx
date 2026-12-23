package main

import (
	"context"
	"database/sql"
	"errors"
)

// Complete first-time setup after a real network authorization check. A fully
// configured account can be manually paused and must remain paused on retest.
func (a *app) setupNewGamSync(ctx context.Context, id int64, actor string) (map[string]any, error) {
	a.gamSetupMu.Lock()
	defer a.gamSetupMu.Unlock()
	account, err := a.gamAccount(id)
	if err != nil {
		return nil, err
	}
	if account["status"] != "active" || intMap(account, "enabled") != 1 {
		return map[string]any{"status": "disabled"}, nil
	}
	if fieldString(account, "rest_report_name") != "" && fieldString(account, "rest_last_preview_at") != "" {
		if _, _, err := a.gamMapping(account); err != nil {
			return nil, err
		}
		return map[string]any{"status": "configured", "syncEnabled": intMap(account, "rest_sync_enabled") == 1}, nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = lockUnitDays(ctx, tx); err != nil {
		return nil, err
	}
	upstreamID := intMap(account, "rest_upstream_account_id")
	if upstreamID == 0 {
		err = tx.QueryRowContext(ctx, "SELECT id FROM upstream_accounts WHERE soap_account_id=? AND status='active' ORDER BY id LIMIT 1", id).Scan(&upstreamID)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if err == sql.ErrNoRows {
			share, referenceID := float64(85), int64(0)
			today := upstreamShareDate()
			err = tx.QueryRowContext(ctx, "SELECT u.id,"+upstreamShareAt+" FROM upstream_accounts u ORDER BY CASE WHEN u.status='active' THEN 0 ELSE 1 END,u.id LIMIT 1", today).Scan(&referenceID, &share)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
			result, createErr := tx.ExecContext(ctx, "INSERT INTO upstream_accounts(account_key,name,soap_account_id,share_percent,advertiser,bd,status) VALUES(?,?,?,?,?,?,'active')", account["network_code"], account["name"], id, share, account["advertiser"], account["bd"])
			if createErr != nil {
				return nil, createErr
			}
			upstreamID, err = result.LastInsertId()
			if err != nil {
				return nil, err
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO upstream_share_versions(upstream_account_id,share_percent,effective_from,created_by) VALUES(?,?,'1900-01-01',?)", upstreamID, share, actor); err != nil {
				return nil, err
			}
			if referenceID > 0 {
				if _, err = tx.ExecContext(ctx, "INSERT INTO upstream_share_versions(upstream_account_id,share_percent,effective_from,created_by) SELECT ?,share_percent,effective_from,? FROM upstream_share_versions WHERE upstream_account_id=? AND effective_from>?", upstreamID, actor, referenceID, today); err != nil {
					return nil, err
				}
			}
		}
	}
	channelID := intMap(account, "rest_channel_id")
	if channelID == 0 || !a.exists("SELECT id FROM channels WHERE id=? AND (status='active' OR (status='sync_only' AND internal_only=1 AND email='pending-gam@internal.invalid'))", channelID) {
		if _, err = tx.ExecContext(ctx, insertOnce("INSERT INTO channels(name,email,share_percent,status,internal_only) VALUES('Pending allocation','pending-gam@internal.invalid',0,'sync_only',1)", "email")); err != nil {
			return nil, err
		}
		if err = tx.QueryRowContext(ctx, "SELECT id FROM channels WHERE email='pending-gam@internal.invalid' AND status='sync_only' AND internal_only=1").Scan(&channelID); err != nil {
			return nil, errors.New("invalid_pending_channel")
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if fieldString(account, "rest_report_name") == "" || fieldString(account, "rest_last_preview_at") == "" {
		divisor := intMap(account, "rest_money_divisor")
		if divisor != 1 && divisor != 1_000_000 {
			divisor = 1
		}
		if _, err = a.configureGam(ctx, account, channelID, upstreamID, divisor, actor); err != nil {
			return nil, err
		}
	}
	account, err = a.gamAccount(id)
	if err != nil {
		return nil, err
	}
	end, err := localGamDate(fieldString(account, "rest_network_timezone"), 0)
	if err != nil {
		return nil, err
	}
	start := end[:7] + "-01"
	if _, err = a.executeGam(ctx, account, start, end, false); err != nil {
		return nil, err
	}
	account, err = a.gamAccount(id)
	if err != nil {
		return nil, err
	}
	if err = a.activateGam(account, actor); err != nil {
		return nil, err
	}
	result, err := a.executeGam(ctx, account, start, end, true)
	if err != nil {
		return nil, err
	}
	a.audit(actor, "gam.setup_complete", "gam_account", id, marshalText(map[string]any{"start": start, "end": end, "rows": result["rows"]}), "")
	return map[string]any{"status": "ready", "syncEnabled": true, "result": result}, nil
}

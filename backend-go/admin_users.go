package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

func (a *app) channels(w http.ResponseWriter, r *http.Request) {
	today := time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)
	activeShare := "(SELECT v.share_percent FROM channel_share_versions v WHERE v.channel_id=c.id AND v.effective_from<=? ORDER BY v.effective_from DESC,v.id DESC LIMIT 1)"
	a.sendItems(w, "SELECT c.id,c.name,CASE WHEN c.internal_only=1 THEN '' ELSE c.email END email,c.internal_only internalOnly,COALESCE("+activeShare+",c.share_percent) sharePercent,c.status,c.created_at createdAt,(SELECT u.id FROM users u WHERE u.channel_id=c.id AND u.role='channel' AND u.status='active' ORDER BY u.id LIMIT 1) userId,(SELECT COUNT(*) FROM channel_domains d WHERE d.channel_id=c.id) domainCount,COALESCE((SELECT "+dbSQL("json_group_array(s.id)", "JSON_ARRAYAGG(s.id)")+" FROM soap_accounts s WHERE s.rest_channel_id=c.id),'[]') gamAccountIds,CASE WHEN c.api_secret_hash IS NULL THEN 0 ELSE 1 END apiConfigured FROM channels c WHERE c.status NOT IN ('deleted','sync_only') ORDER BY c.id DESC", today)
}

func (a *app) createChannel(w http.ResponseWriter, r *http.Request) {
	input, ok := bodyMap(w, r)
	if !ok {
		return
	}
	name, email, password := fieldString(input, "name"), strings.ToLower(fieldString(input, "email")), fieldString(input, "password")
	share, valid := validShare(input, "sharePercent")
	if name == "" || !valid || (email == "" && password != "") || (email != "" && len(password) < 10) {
		writeError(w, 400, "invalid_channel")
		return
	}
	effective := fieldString(input, "effectiveFrom")
	if effective == "" {
		effective = dateToday()
	}
	if !validDate(effective) {
		writeError(w, 400, "invalid_effective_date")
		return
	}
	accountIDs, _, accountErr := selectedChannelAccounts(input)
	if accountErr != nil {
		writeError(w, 400, accountErr.Error())
		return
	}
	unlock, accountErr := a.lockChannelAccounts(accountIDs)
	if accountErr != nil {
		writeError(w, 409, accountErr.Error())
		return
	}
	defer unlock()
	internalOnly := email == ""
	if internalOnly {
		identifier, err := newSecret("internal-", 16)
		if err != nil {
			serverError(w, err)
			return
		}
		email = identifier + "@adx.invalid"
	}
	status := "active"
	if fieldString(input, "status") == "disabled" {
		status = "disabled"
	}
	var secret, cipher, hash string
	var err error
	if !internalOnly {
		secret, err = newSecret("adx_", 24)
		if err != nil {
			serverError(w, err)
			return
		}
		cipher, err = a.encryptCredential(map[string]string{"secret": secret})
		if err != nil {
			serverError(w, err)
			return
		}
		hash, err = passwordHash(password)
		if err != nil {
			serverError(w, err)
			return
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	if len(accountIDs) > 0 {
		if err = lockUnitDays(context.Background(), tx); err != nil {
			serverError(w, err)
			return
		}
	}
	var secretHash, secretCipher any
	if !internalOnly {
		secretHash, secretCipher = sha256Hex(secret), cipher
	}
	result, err := tx.Exec("INSERT INTO channels(name,email,share_percent,status,api_secret_hash,api_secret_ciphertext,internal_only) VALUES(?,?,?,?,?,?,?)", name, email, share, status, secretHash, secretCipher, internalOnly)
	if err != nil {
		if duplicateDatabaseKey(err) {
			writeError(w, 409, "email_exists")
		} else {
			serverError(w, err)
		}
		return
	}
	id, _ := result.LastInsertId()
	if _, err = tx.Exec("INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(?,?,?,?)", id, share, "1900-01-01", currentUser(r).Email); err != nil {
		serverError(w, err)
		return
	}
	if !internalOnly {
		if _, err = tx.Exec("INSERT INTO users(email,name,password_hash,role,channel_id,status) VALUES(?,?,?,'channel',?,?)", email, name, hash, id, status); err != nil {
			serverError(w, err)
			return
		}
	}
	affected, err := assignChannelAccounts(tx, id, accountIDs, effective, currentUser(r).Email)
	if err != nil {
		if errors.Is(err, errInvalidChannelAccount) {
			writeError(w, 400, err.Error())
		} else if errors.Is(err, errConflictingChannelFacts) {
			writeError(w, 409, err.Error())
		} else {
			serverError(w, err)
		}
		return
	}
	if err = tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	a.audit(currentUser(r).Email, "channel.create", "channel", id, marshalText(map[string]any{"name": name, "internalOnly": internalOnly, "share": share}), clientIP(r))
	if len(accountIDs) > 0 {
		a.refreshChannelAssignments(affected, effective)
	}
	item, _ := a.one("SELECT id,name,CASE WHEN internal_only=1 THEN '' ELSE email END email,internal_only internalOnly,share_percent sharePercent,status FROM channels WHERE id=?", id)
	response := map[string]any{"ok": true, "channel": item}
	if !internalOnly {
		response["secret"] = secret
	}
	writeJSON(w, 201, response)
}

func (a *app) updateChannel(w http.ResponseWriter, r *http.Request) {
	input, ok := bodyMap(w, r)
	if !ok {
		return
	}
	id := pathID(r)
	name := fieldString(input, "name")
	share, valid := validShare(input, "sharePercent")
	if id == 0 || name == "" || !valid {
		writeError(w, 400, "invalid_channel")
		return
	}
	status := "active"
	if fieldString(input, "status") == "disabled" {
		status = "disabled"
	}
	effective := fieldString(input, "effectiveFrom")
	if effective == "" {
		effective = dateToday()
	}
	if !validDate(effective) {
		writeError(w, 400, "invalid_effective_date")
		return
	}
	before, found := a.one("SELECT id,name,CASE WHEN internal_only=1 THEN '' ELSE email END email,internal_only internalOnly,share_percent sharePercent,status FROM channels WHERE id=? AND status<>'deleted'", id)
	if !found {
		writeError(w, 404, "channel_not_found")
		return
	}
	accountIDs, _, accountErr := selectedChannelAccounts(input)
	if accountErr != nil {
		writeError(w, 400, accountErr.Error())
		return
	}
	unlock, accountErr := a.lockChannelAccounts(accountIDs)
	if accountErr != nil {
		writeError(w, 409, accountErr.Error())
		return
	}
	defer unlock()
	tx, err := a.db.Begin()
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	if len(accountIDs) > 0 {
		if err = lockUnitDays(context.Background(), tx); err != nil {
			serverError(w, err)
			return
		}
	}
	result, err := tx.Exec("UPDATE channels SET name=?,share_percent=?,status=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND status<>'deleted'", name, share, status, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if count, err := result.RowsAffected(); err != nil {
		serverError(w, err)
		return
	} else if count == 0 {
		writeError(w, 404, "channel_not_found")
		return
	}
	if _, err = tx.Exec("UPDATE users SET name=?,status=?,updated_at=CURRENT_TIMESTAMP WHERE channel_id=? AND role='channel'", name, status, id); err != nil {
		serverError(w, err)
		return
	}
	if _, err = tx.Exec("INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(?,?,?,?)"+onConflictUpdate("channel_id,effective_from", "share_percent=excluded.share_percent,created_by=excluded.created_by"), id, share, effective, currentUser(r).Email); err != nil {
		serverError(w, err)
		return
	}
	affected, err := assignChannelAccounts(tx, id, accountIDs, effective, currentUser(r).Email)
	if err != nil {
		if errors.Is(err, errInvalidChannelAccount) {
			writeError(w, 400, err.Error())
		} else if errors.Is(err, errConflictingChannelFacts) {
			writeError(w, 409, err.Error())
		} else {
			serverError(w, err)
		}
		return
	}
	if err = tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	after, _ := a.one("SELECT id,name,CASE WHEN internal_only=1 THEN '' ELSE email END email,internal_only internalOnly,share_percent sharePercent,status FROM channels WHERE id=?", id)
	a.audit(currentUser(r).Email, "channel.update", "channel", id, marshalText(map[string]any{"before": before, "after": after}), clientIP(r))
	if len(accountIDs) > 0 {
		a.refreshChannelAssignments(affected, effective)
	}
	var lastDate sql.NullString
	if err = a.db.QueryRow("SELECT MAX(report_date) FROM revenue_facts WHERE channel_id=? AND report_date>=?", id, effective).Scan(&lastDate); err == nil && lastDate.Valid {
		a.refreshDailySafely(id, effective, lastDate.String)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "channel": after})
}

func (a *app) resetChannelPassword(w http.ResponseWriter, r *http.Request) {
	input, ok := bodyMap(w, r)
	if !ok {
		return
	}
	id := pathID(r)
	password, _ := input["password"].(string)
	if password == "" || len(password) > 72 {
		writeError(w, 400, "invalid_password")
		return
	}
	hash, err := passwordHash(password)
	if err != nil {
		serverError(w, err)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), "UPDATE users SET password_hash=?,updated_at=CURRENT_TIMESTAMP WHERE channel_id=? AND role='channel' AND EXISTS(SELECT 1 FROM channels c WHERE c.id=users.channel_id AND c.status<>'deleted')", hash, id)
	if err != nil {
		serverError(w, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		serverError(w, err)
		return
	}
	if count == 0 {
		writeError(w, 404, "channel_not_found")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id IN(SELECT id FROM users WHERE channel_id=? AND role='channel')", id); err != nil {
		serverError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	a.audit(currentUser(r).Email, "channel.password_reset", "channel", id, "", clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *app) rotateChannelSecret(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	secret, err := newSecret("adx_", 24)
	if err != nil {
		serverError(w, err)
		return
	}
	cipher, err := a.encryptCredential(map[string]string{"secret": secret})
	if err != nil {
		serverError(w, err)
		return
	}
	changed, err := updated(a.db, "UPDATE channels SET api_secret_hash=?,api_secret_ciphertext=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND status<>'deleted'", sha256Hex(secret), cipher, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if !changed {
		writeError(w, 404, "channel_not_found")
		return
	}
	a.audit(currentUser(r).Email, "channel.api_secret_rotate", "channel", id, "", clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true, "secret": secret})
}

func (a *app) channelAPISecret(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u.Role != "channel" || !u.ChannelID.Valid {
		writeError(w, 403, "channel_only")
		return
	}
	row, found := a.one("SELECT api_secret_ciphertext FROM channels WHERE id=?", u.ChannelID.Int64)
	if !found || row["api_secret_ciphertext"] == nil || row["api_secret_ciphertext"] == "" {
		writeError(w, 404, "api_secret_not_generated")
		return
	}
	value, err := a.decryptCredential(fieldString(row, "api_secret_ciphertext"))
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "secret": value["secret"]})
}

func (a *app) admins(w http.ResponseWriter, r *http.Request) {
	rows, err := queryMaps(a.db, "SELECT id,email,name,status,is_super_admin,sidebar_permissions,created_at createdAt FROM users WHERE role='admin' ORDER BY id")
	if err != nil {
		serverError(w, err)
		return
	}
	for _, row := range rows {
		u := user{Role: "admin", IsSuperAdmin: intMap(row, "is_super_admin") == 1, SidebarPermissions: adminPermissionsFromRow(row)}
		row["isSuperAdmin"] = u.IsSuperAdmin
		row["sidebarPermissions"] = u.sidebarViews()
		delete(row, "is_super_admin")
		delete(row, "sidebar_permissions")
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": rows})
}
func (a *app) createAdmin(w http.ResponseWriter, r *http.Request) {
	input, ok := bodyMap(w, r)
	if !ok {
		return
	}
	email, name, password := strings.ToLower(fieldString(input, "email")), fieldString(input, "name"), fieldString(input, "password")
	if email == "" || name == "" || len(password) < 10 {
		writeError(w, 400, "invalid_admin")
		return
	}
	super := false
	if value, exists := input["isSuperAdmin"]; exists {
		var valid bool
		super, valid = value.(bool)
		if !valid {
			writeError(w, 400, "invalid_admin")
			return
		}
	}
	views := []string{"dashboard", "reports"}
	if value, exists := input["sidebarPermissions"]; exists {
		var err error
		views, err = validSidebarPermissions(value)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
	}
	hash, err := passwordHash(password)
	if err != nil {
		serverError(w, err)
		return
	}
	var permissions any = adminPermissionsJSON(views)
	if super {
		permissions = nil
	}
	id, err := execID(a.db, "INSERT INTO users(email,name,password_hash,role,status,is_super_admin,sidebar_permissions) VALUES(?,?,?,'admin','active',?,?)", email, name, hash, super, permissions)
	if err != nil {
		writeError(w, 409, "email_exists")
		return
	}
	a.audit(currentUser(r).Email, "admin.create", "user", id, marshalText(map[string]any{"email": email, "super": super, "views": views}), clientIP(r))
	writeJSON(w, 201, map[string]any{"ok": true})
}
func (a *app) updateAdmin(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	target, found := a.one("SELECT id,email,name,status,is_super_admin,sidebar_permissions FROM users WHERE id=? AND role='admin'", id)
	if !found {
		writeError(w, 404, "admin_not_found")
		return
	}
	input, ok := bodyMap(w, r)
	if !ok {
		return
	}
	name, status := fieldString(input, "name"), fieldString(input, "status")
	if name == "" || len(name) > 200 || (status != "active" && status != "disabled") {
		writeError(w, 400, "invalid_admin")
		return
	}
	super := intMap(target, "is_super_admin") == 1
	if value, exists := input["isSuperAdmin"]; exists {
		var valid bool
		super, valid = value.(bool)
		if !valid {
			writeError(w, 400, "invalid_admin")
			return
		}
	}
	views := []string{"dashboard", "reports"}
	if value, exists := input["sidebarPermissions"]; exists {
		var err error
		views, err = validSidebarPermissions(value)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
	} else if existing := adminPermissionsFromRow(target); existing.Valid {
		_ = json.Unmarshal([]byte(existing.String), &views)
	} else if !super {
		views = append([]string(nil), adminSidebarViews...)
	}
	if id == currentUser(r).ID && (!super || status != "active") {
		writeError(w, 400, "cannot_remove_own_super_access")
		return
	}
	if intMap(target, "is_super_admin") == 1 && (!super || status != "active") &&
		!a.exists("SELECT id FROM users WHERE role='admin' AND is_super_admin=1 AND status='active' AND id<>?", id) {
		writeError(w, 400, "last_super_admin")
		return
	}
	var permissions any = adminPermissionsJSON(views)
	if super {
		permissions = nil
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE users SET name=?,status=?,is_super_admin=?,sidebar_permissions=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND (is_super_admin<>1 OR (?=1 AND ?='active') OR EXISTS (SELECT 1 FROM users keeper WHERE keeper.role='admin' AND keeper.is_super_admin=1 AND keeper.status='active' AND keeper.id<>users.id))", name, status, super, permissions, id, super, status)
	if err == nil {
		var changed int64
		changed, err = result.RowsAffected()
		if err == nil && changed == 0 {
			writeError(w, 400, "last_super_admin")
			return
		}
	}
	if err == nil && id != currentUser(r).ID {
		_, err = tx.Exec("DELETE FROM sessions WHERE user_id=?", id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		serverError(w, err)
		return
	}
	a.audit(currentUser(r).Email, "admin.update", "user", id, marshalText(map[string]any{"email": target["email"], "super": super, "status": status, "views": views}), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}
func (a *app) deleteAdmin(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id == currentUser(r).ID {
		writeError(w, 400, "cannot_delete_self")
		return
	}
	target, found := a.one("SELECT email,is_super_admin FROM users WHERE id=? AND role='admin'", id)
	if !found {
		writeError(w, 404, "admin_not_found")
		return
	}
	if intMap(target, "is_super_admin") == 1 && !a.exists("SELECT id FROM users WHERE role='admin' AND is_super_admin=1 AND status='active' AND id<>?", id) {
		writeError(w, 400, "last_super_admin")
		return
	}
	result, err := a.db.ExecContext(r.Context(), "DELETE FROM users WHERE id=? AND role='admin' AND (is_super_admin<>1 OR EXISTS (SELECT 1 FROM users keeper WHERE keeper.role='admin' AND keeper.is_super_admin=1 AND keeper.status='active' AND keeper.id<>users.id))", id)
	if err != nil {
		serverError(w, err)
		return
	}
	if changed, err := result.RowsAffected(); err == nil && changed == 0 {
		writeError(w, 400, "last_super_admin")
		return
	} else if err != nil {
		serverError(w, err)
		return
	}
	a.audit(currentUser(r).Email, "admin.delete", "user", id, fieldString(target, "email"), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}
func (a *app) resetAdminPassword(w http.ResponseWriter, r *http.Request) {
	input, ok := bodyMap(w, r)
	if !ok {
		return
	}
	id, password := pathID(r), fieldString(input, "password")
	if len(password) < 10 {
		writeError(w, 400, "weak_password")
		return
	}
	target, found := a.one("SELECT email FROM users WHERE id=? AND role='admin'", id)
	if !found {
		writeError(w, 404, "admin_not_found")
		return
	}
	hash, err := passwordHash(password)
	if err != nil {
		serverError(w, err)
		return
	}
	if _, err = a.db.Exec("UPDATE users SET password_hash=?,updated_at=CURRENT_TIMESTAMP WHERE id=?", hash, id); err != nil {
		serverError(w, err)
		return
	}
	if _, err = a.db.Exec("DELETE FROM sessions WHERE user_id=?", id); err != nil {
		serverError(w, err)
		return
	}
	a.audit(currentUser(r).Email, "admin.password_reset", "user", id, fieldString(target, "email"), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}

// Retain financial facts and signed contracts when removing a channel.
func (a *app) deleteChannel(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id < 1 {
		writeError(w, 400, "invalid_channel")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, err)
		return
	}
	defer tx.Rollback()
	var name, status string
	if err = tx.QueryRowContext(r.Context(), "SELECT name,status FROM channels WHERE id=?", id).Scan(&name, &status); err == sql.ErrNoRows {
		writeError(w, 404, "channel_not_found")
		return
	} else if err != nil {
		serverError(w, err)
		return
	}
	if status == "deleted" {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	var accounts int
	if err = tx.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM soap_accounts WHERE rest_channel_id=?", id).Scan(&accounts); err != nil {
		serverError(w, err)
		return
	}
	if accounts > 0 {
		writeError(w, 409, "channel_has_gam_accounts")
		return
	}
	statements := []string{
		"UPDATE channels SET status='deleted',api_secret_hash=NULL,api_secret_ciphertext=NULL,updated_at=CURRENT_TIMESTAMP WHERE id=?",
		"UPDATE users SET status='disabled',updated_at=CURRENT_TIMESTAMP WHERE channel_id=? AND role='channel'",
		"DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE channel_id=? AND role='channel')",
		"DELETE FROM channel_contract_email_codes WHERE user_id IN (SELECT id FROM users WHERE channel_id=? AND role='channel')",
	}
	for _, query := range statements {
		if _, err = tx.ExecContext(r.Context(), query, id); err != nil {
			serverError(w, err)
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO audit_logs(actor_email,action,target_type,target_id,detail,ip) VALUES(?,'channel.delete','channel',?,?,?)", currentUser(r).Email, id, marshalText(map[string]any{"name": name, "historyRetained": true}), clientIP(r)); err != nil {
		serverError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		serverError(w, err)
		return
	}
	a.invalidateReportCache()
	writeJSON(w, 200, map[string]any{"ok": true})
}

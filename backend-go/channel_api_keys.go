package main

import (
	"fmt"
	"net/http"
)

func (a *app) newChannelAPIKey() (string, string, string, error) {
	secret, err := newSecret("adx_", 24)
	if err != nil {
		return "", "", "", err
	}
	cipher, err := a.encryptCredential(map[string]string{"secret": secret})
	if err != nil {
		return "", "", "", err
	}
	return secret, sha256Hex(secret), cipher, nil
}

// Approved registration accounts created before the channel API existed may
// have no key. Generate one without changing existing, configured keys.
func (a *app) ensureChannelAPIKeys() error {
	rows, err := a.db.Query("SELECT id FROM channels WHERE internal_only=0 AND status<>'deleted' AND (api_secret_hash IS NULL OR api_secret_ciphertext IS NULL)")
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		_, hash, cipher, err := a.newChannelAPIKey()
		if err != nil {
			return err
		}
		_, err = a.db.Exec("UPDATE channels SET api_secret_hash=?,api_secret_ciphertext=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND internal_only=0 AND status<>'deleted' AND (api_secret_hash IS NULL OR api_secret_ciphertext IS NULL)", hash, cipher, id)
		if err != nil {
			return fmt.Errorf("channel_api_key_%d: %w", id, err)
		}
	}
	return nil
}

func (a *app) rotateOwnChannelAPISecret(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if !u.ChannelID.Valid || u.ChannelID.Int64 < 1 {
		writeError(w, http.StatusForbidden, "channel_required")
		return
	}
	secret, hash, cipher, err := a.newChannelAPIKey()
	if err != nil {
		serverError(w, err)
		return
	}
	result, err := a.db.ExecContext(r.Context(), "UPDATE channels SET api_secret_hash=?,api_secret_ciphertext=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND status='active' AND internal_only=0", hash, cipher, u.ChannelID.Int64)
	if err != nil {
		serverError(w, err)
		return
	}
	changed, err := result.RowsAffected()
	if err != nil {
		serverError(w, err)
		return
	}
	if changed != 1 {
		writeError(w, http.StatusForbidden, "channel_inactive")
		return
	}
	a.invalidateReportCache()
	a.audit(u.Email, "channel.api_secret_rotate", "channel", u.ChannelID.Int64, "", clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "secret": secret})
}

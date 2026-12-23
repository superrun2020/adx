package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

func (a *app) ensureLinkDeletionTable() error {
	return nil
}

func (a *app) deletedLinkSet(ctx context.Context, network string) (map[string]bool, error) {
	rows, err := a.db.QueryContext(ctx, "SELECT domain FROM link_metadata WHERE network_code=? AND notes LIKE ?", network, deletedLinkMarker+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]bool{}
	for rows.Next() {
		var domain string
		if err := rows.Scan(&domain); err != nil {
			return nil, err
		}
		set[strings.ToLower(domain)] = true
	}
	return set, rows.Err()
}

func (a *app) deleteLinkMetadata(w http.ResponseWriter, r *http.Request) error {
	input, ok := bodyMap(w, r)
	if !ok {
		return nil
	}
	network := fieldString(input, "networkCode")
	domain, err := gamSiteDomain(fieldString(input, "domain"))
	if err != nil || network == "" {
		return errors.New("invalid_link_domain")
	}
	if !a.exists("SELECT 1 FROM link_metadata WHERE network_code=? AND domain=?", network, domain) {
		return errors.New("link_not_found")
	}
	actor := currentUser(r).Email
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(r.Context(), "UPDATE link_metadata SET channel_id=NULL,channel_assigned=0,monitor_domains_json='[]',notes=?,updated_by=?,updated_at=CURRENT_TIMESTAMP WHERE network_code=? AND domain=?", deletedLinkMarker+actor, actor, network, domain); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	a.audit(actor, "gam.link_delete", "link", network+":"+domain, "{}", clientIP(r))
	a.invalidateReportCache()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

func (a *app) clearDeletedLink(ctx context.Context, network, domain string) error {
	_, err := a.db.ExecContext(ctx, "UPDATE link_metadata SET notes=CASE WHEN notes LIKE ? THEN '' ELSE notes END,updated_at=CURRENT_TIMESTAMP WHERE network_code=? AND domain=?", deletedLinkMarker+"%", network, domain)
	return err
}

const deletedLinkMarker = "__ADX_LINK_DELETED__"

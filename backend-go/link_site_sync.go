package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// syncGamSiteRows persists standalone GAM Sites in the local link catalog.
// Existing manual metadata, channel assignments, TXT values and notes are
// preserved on conflict. This makes a site created directly in GAM visible in
// LinkManager after the next catalog refresh or scheduled sync.
func (a *app) syncGamSiteRows(ctx context.Context, account map[string]any, sites []any) (int, error) {
	network := importString(account["network_code"])
	if network == "" {
		return 0, errors.New("gam_network_missing")
	}
	domains := make([]string, 0, len(sites))
	for _, entry := range sites {
		site := object(entry)
		if fieldString(site, "childNetworkCode") != "" || resourceForNetwork(sitePattern, fieldString(site, "name"), network, "invalid_gam_site") != nil {
			continue
		}
		if domain, err := gamSiteDomain(fieldString(site, "url")); err == nil {
			domains = append(domains, domain)
		}
	}
	if len(domains) == 0 {
		return 0, nil
	}
	deleted, err := a.deletedLinkSet(ctx, network)
	if err != nil {
		return 0, err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for start := 0; start < len(domains); start += 250 {
		batch := domains[start:min(start+250, len(domains))]
		filtered := batch[:0]
		for _, domain := range batch {
			if !deleted[strings.ToLower(domain)] {
				filtered = append(filtered, domain)
			}
		}
		batch = filtered
		if len(batch) == 0 {
			continue
		}
		args := make([]any, 0, len(batch)*2)
		for _, domain := range batch {
			args = append(args, network, domain)
		}
		query := "INSERT INTO link_metadata(network_code,domain,is_manual,channel_assigned,updated_by) VALUES " + strings.TrimSuffix(strings.Repeat("(?,?,0,1,'system:gam-site-sync'),", len(batch)), ",")
		// A direct registration in GAM Sites supersedes a traffic-only observation.
		statement := query + onConflictUpdate("network_code,domain", "updated_by=CASE WHEN link_metadata.updated_by='gam-discovery' AND link_metadata.channel_id IS NULL THEN 'system:gam-site-sync' ELSE link_metadata.updated_by END")
		if _, err = tx.ExecContext(ctx, statement, args...); err != nil {
			return 0, err
		}
	}
	return len(domains), tx.Commit()
}

// Only the Sites service is affected by this AdSense restriction. Keep
// reporting live, retry periodically, and allow a manual refresh at any time.
var errSitesRestricted = errors.New("gam_http_400: gam_sites_adsense_invalid")

func (a *app) sitesRestricted(account map[string]any) bool {
	c := &a.catalogCache
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.sitesRetry[catalogKey(account, "sites", nil)])
}

func (a *app) recordSitesResult(account map[string]any, err error) error {
	restricted := err != nil && strings.HasPrefix(err.Error(), "gam_http_400:") && strings.Contains(strings.ToLower(err.Error()), "adsense account is invalid")
	if err != nil && !restricted {
		return err
	}
	c := &a.catalogCache
	c.mu.Lock()
	defer c.mu.Unlock()
	key := catalogKey(account, "sites", nil)
	if !restricted {
		delete(c.sitesRetry, key)
		return nil
	}
	if c.sitesRetry == nil {
		c.sitesRetry = make(map[string]time.Time)
	}
	for k, t := range c.sitesRetry {
		if time.Now().After(t) {
			delete(c.sitesRetry, k)
		}
	}
	c.sitesRetry[key] = time.Now().Add(30 * time.Minute)
	return errSitesRestricted
}

func (a *app) syncGamSitesForAccount(ctx context.Context, account map[string]any) (int, error) {
	// Listing sites does not mutate the GAM report configuration.
	token, err := a.tokenFor(ctx, account)
	if err != nil {
		return 0, err
	}
	network := importString(account["network_code"])
	query := url.Values{"pageSize": {"1000"}}
	seen := map[string]bool{}
	total := 0
	for {
		started := time.Now()
		result, requestErr := a.gamRequest(ctx, network, token, "networks/"+network+"/sites", http.MethodGet, query, nil)
		if err := a.recordSitesResult(account, requestErr); err != nil {
			return total, err
		}
		rows := array(result["sites"])
		written, writeErr := a.syncGamSiteRows(ctx, account, rows)
		if writeErr != nil {
			return total, writeErr
		}
		a.warmSitesPage(account, query.Get("pageToken"), publicSitePage(result), started)
		total += written
		next := fieldString(result, "nextPageToken")
		if next == "" {
			return total, nil
		}
		if seen[next] {
			return total, errors.New("gam_site_repeated_page")
		}
		seen[next] = true
		query.Set("pageToken", next)
	}
}

// Only an exact URL in the selected publisher network confirms a standalone Site.
func (a *app) findLinkSite(ctx context.Context, network, token, domain string) (exact, parent map[string]any, err error) {
	query := url.Values{"pageSize": {"1000"}}
	seen := map[string]bool{}
	for {
		result, err := a.gamRequest(ctx, network, token, "networks/"+network+"/sites", http.MethodGet, query, nil)
		if err != nil {
			return nil, nil, err
		}
		for _, entry := range array(result["sites"]) {
			site, ok := entry.(map[string]any)
			if !ok || fieldString(site, "childNetworkCode") != "" || resourceForNetwork(sitePattern, fieldString(site, "name"), network, "invalid_gam_site") != nil {
				continue
			}
			host := normalizedDomain(fieldString(site, "url"))
			if host == domain {
				return site, parent, nil
			}
			if strings.HasSuffix(domain, "."+host) && len(host) > len(normalizedDomain(fieldString(parent, "url"))) {
				parent = site
			}
		}
		next := fieldString(result, "nextPageToken")
		if next == "" {
			return nil, parent, nil
		}
		if seen[next] {
			return nil, nil, errors.New("gam_site_repeated_page")
		}
		seen[next] = true
		query.Set("pageToken", next)
	}
}

func (a *app) syncLinkSite(r *http.Request, fields linkFields) (map[string]any, error) {
	ctx := r.Context()
	token, err := a.tokenFor(ctx, fields.account)
	if err != nil {
		return nil, err
	}
	exact, _, err := a.findLinkSite(ctx, fields.network, token, fields.domain)
	if err != nil {
		return nil, err
	}
	if exact != nil {
		return map[string]any{"status": "verified", "site": exact}, nil
	}
	created, createErr := a.gamRequest(ctx, fields.network, token, "networks/"+fields.network+"/sites", http.MethodPost, nil, map[string]any{"url": fields.domain})
	if createErr == nil && normalizedDomain(fieldString(created, "url")) == fields.domain && fieldString(created, "childNetworkCode") == "" && resourceForNetwork(sitePattern, fieldString(created, "name"), fields.network, "invalid_gam_site") == nil {
		return map[string]any{"status": "created", "site": created}, nil
	}
	exact, parent, err := a.findLinkSite(ctx, fields.network, token, fields.domain)
	if err != nil {
		return nil, err
	}
	if exact != nil {
		return map[string]any{"status": "verified", "site": exact}, nil
	}
	if parent != nil && (createErr == nil || strings.Contains(strings.ToLower(createErr.Error()), "already exists")) {
		return map[string]any{"status": "parent_only", "site": parent}, nil
	}
	if createErr != nil {
		return nil, createErr
	}
	return nil, errors.New("gam_site_exact_url_unconfirmed")
}

func (a *app) linkSiteSyncResult(r *http.Request, fields linkFields) map[string]any {
	result, err := a.syncLinkSite(r, fields)
	if err == nil {
		a.invalidateSites(intMap(fields.account, "id"))
	}
	if err != nil {
		result = map[string]any{"status": "failed", "error": err.Error()}
	}
	a.audit(currentUser(r).Email, "gam.link_site_sync", "link", fields.network+":"+fields.domain, fieldString(result, "status"), clientIP(r))
	return result
}

func (a *app) retryLinkSiteSync(w http.ResponseWriter, r *http.Request) error {
	input, ok := bodyMap(w, r)
	if !ok {
		return nil
	}
	fields, err := a.parseLinkFields(input)
	if err != nil {
		return err
	}
	if !a.exists("SELECT 1 FROM link_metadata WHERE network_code=? AND domain=?", fields.network, fields.domain) {
		return errors.New("invalid_link_domain")
	}
	writeJSON(w, 200, map[string]any{"ok": true, "sync": a.linkSiteSyncResult(r, fields)})
	return nil
}

// runScheduledGamSiteSync keeps the local link catalog in step with sites
// created in any active, enabled GAM account. It deliberately does not assign
// a channel, so new sites remain available for manual allocation.
func (a *app) runScheduledGamSiteSync() {
	accounts, err := queryMaps(a.db, "SELECT * FROM soap_accounts WHERE status='active' AND enabled=1 AND operation_status<>'unavailable'")
	if err != nil {
		log.Printf("gam_site_sync_accounts_failed: %v", err)
		return
	}
	for _, account := range accounts {
		if a.sitesRestricted(account) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		count, syncErr := a.syncGamSitesForAccount(ctx, account)
		cancel()
		if syncErr != nil {
			log.Printf("gam_site_sync_failed account=%d error=%v", intMap(account, "id"), syncErr)
			continue
		}
		log.Printf("gam_site_sync_complete account=%d sites=%d", intMap(account, "id"), count)
	}
}

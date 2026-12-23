package main

import "context"

// A reported SITE is not a second registration. Keep its unassigned metadata
// to prevent inheritance of the old network's default settlement channel.
const shadowLinksSQL = `SELECT obs.network_code,obs.domain FROM link_metadata obs
 WHERE obs.updated_by='gam-discovery' AND obs.channel_assigned=1 AND obs.channel_id IS NULL
 AND EXISTS (SELECT 1 FROM link_metadata b JOIN soap_accounts sa ON sa.network_code=b.network_code
 WHERE b.domain=obs.domain AND b.network_code<>obs.network_code AND sa.status='active'
 AND b.channel_assigned=1 AND b.channel_id IS NOT NULL)
 AND NOT EXISTS (SELECT 1 FROM channel_domains d JOIN soap_accounts a ON d.gam_account_id=a.id
 WHERE a.network_code=obs.network_code AND d.domain=obs.domain)`

func currentLinkSQL(network, domain string) string {
	return "NOT EXISTS (SELECT 1 FROM (" + shadowLinksSQL + ") shadows WHERE shadows.network_code=" + network + " AND shadows.domain=" + domain + ")"
}

func (a *app) observedElsewhere(ctx context.Context, network string) (map[string]bool, error) {
	rows, err := a.db.QueryContext(ctx, "SELECT domain FROM ("+shadowLinksSQL+") hidden WHERE network_code=?", network)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var domain string
		if err = rows.Scan(&domain); err != nil {
			return nil, err
		}
		out[domain] = true
	}
	return out, rows.Err()
}

package main

import (
	"context"
	"database/sql"
	"strings"
)

// An imported statement has an explicit channel. For GAM the fact's channel
// may instead be a synchronization placeholder. Authorize those rows using
// only exact, current network + subdomain assignments.
type channelAPIScope struct {
	sites []channelAPISite
}
type channelAPISite struct {
	Account                int64
	Network, Domain, Start string
}

type scopeReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadChannelAPIScope(ctx context.Context, db scopeReader, channelID int64) (channelAPIScope, error) {
	var scope channelAPIScope
	today := dbSQL("date('now','+8 hours')", "DATE(UTC_TIMESTAMP()+INTERVAL 8 HOUR)")
	rows, err := db.QueryContext(ctx, `SELECT s.id,s.network_code,m.domain,m.channel_start_date
 FROM link_metadata m JOIN soap_accounts s ON s.network_code=m.network_code
 WHERE m.channel_id=? AND m.notes NOT LIKE ? AND (m.channel_start_date IS NULL OR m.channel_start_date<=`+today+`)
 UNION ALL
 SELECT s.id,s.network_code,d.domain,NULL FROM channel_domains d JOIN soap_accounts s ON s.id=d.gam_account_id
 WHERE d.channel_id=? AND NOT EXISTS (SELECT 1 FROM link_metadata m WHERE m.network_code=s.network_code AND m.domain=d.domain)
 ORDER BY 1,2,4,3`, channelID, deletedLinkMarker+"%", channelID)
	if err != nil {
		return scope, err
	}
	defer rows.Close()
	for rows.Next() {
		var site channelAPISite
		var start sql.NullString
		if err := rows.Scan(&site.Account, &site.Network, &site.Domain, &start); err != nil {
			return scope, err
		}
		site.Domain = strings.ToLower(site.Domain)
		if site.Network == "" || !isInventorySubdomain(site.Domain) {
			continue
		}
		site.Start = start.String
		scope.sites = append(scope.sites, site)
	}
	return scope, rows.Err()
}

// The same inventory drives the domain directory, row filters and sync metadata.
// Use one bind variable even for channels with thousands of assigned links.
func (scope channelAPIScope) inventorySQL() (string, string) {
	rows := marshalText(scope.sites)
	if len(scope.sites) == 0 {
		rows = "[]"
	}
	return dbSQL(`WITH owned AS MATERIALIZED (SELECT json_extract(value,'$.Account') account_id,json_extract(value,'$.Network') network_code,
 json_extract(value,'$.Domain') domain,json_extract(value,'$.Start') start_day FROM json_each(?))`,
		`WITH owned AS (SELECT * FROM JSON_TABLE(?, '$[*]' COLUMNS(
 account_id BIGINT PATH '$.Account', network_code VARCHAR(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin PATH '$.Network',
 domain VARCHAR(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin PATH '$.Domain',
 start_day VARCHAR(10) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin PATH '$.Start')) AS sites)`), rows
}

func channelAPIFactScope() string {
	return `((rf.source_file LIKE 'gam-rest:%' AND sa.network_code=` + factNetworkSQL("rf") + `
 AND rf.domain=` + mappedDomainSQL("rf") + `
 AND EXISTS (SELECT 1 FROM owned o WHERE o.account_id=sa.id AND o.network_code=sa.network_code
 AND o.domain=rf.domain AND o.start_day<=rf.report_date))
 OR (rf.source_file NOT LIKE 'gam-rest:%' AND rf.channel_id=?))`
}

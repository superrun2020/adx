package main

import (
	"context"
	"encoding/json"
	"strings"
)

type archivedReportUnit struct {
	IDs   map[string]bool
	Names map[string]bool
}

func reportUnitID(provider string) string {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return ""
	}
	if index := strings.LastIndex(provider, "/"); index >= 0 {
		provider = provider[index+1:]
	}
	return provider
}

func (a *app) reportArchivedUnits(ctx context.Context) (map[string]archivedReportUnit, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT ua.account_key,g.provider_id,g.ad_unit_code,g.display_name
		FROM gam_ad_unit_creations g
		JOIN soap_accounts sa ON sa.network_code=g.network_code
		JOIN upstream_accounts ua ON ua.soap_account_id=sa.id
		WHERE LOWER(g.status)='archived'
		UNION ALL
		SELECT ua.account_key,m.provider_id,m.code,m.name
		FROM managed_ad_units m
		JOIN soap_accounts sa ON sa.network_code=m.gam_network_code
		JOIN upstream_accounts ua ON ua.soap_account_id=sa.id
		WHERE LOWER(m.status)='archived'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]archivedReportUnit)
	for rows.Next() {
		var account, provider, code, name string
		if err := rows.Scan(&account, &provider, &code, &name); err != nil {
			return nil, err
		}
		item := result[account]
		if item.IDs == nil {
			item.IDs, item.Names = map[string]bool{}, map[string]bool{}
		}
		if id := reportUnitID(provider); id != "" {
			item.IDs[id] = true
		}
		if strings.TrimSpace(code) != "" {
			item.Names[strings.ToLower(strings.TrimSpace(code))] = true
		}
		if strings.TrimSpace(name) != "" {
			item.Names[strings.ToLower(strings.TrimSpace(name))] = true
		}
		result[account] = item
	}
	auditRows, err := a.db.QueryContext(ctx, `SELECT ua.account_key,l.detail
		FROM audit_logs l
		JOIN soap_accounts sa ON sa.network_code=l.target_id
		JOIN upstream_accounts ua ON ua.soap_account_id=sa.id
		WHERE l.action='gam.ad_unit_archive'`)
	if err != nil {
		return nil, err
	}
	defer auditRows.Close()
	for auditRows.Next() {
		var account, detail string
		if err := auditRows.Scan(&account, &detail); err != nil {
			return nil, err
		}
		var record struct{ Names []string `json:"names"` }
		if json.Unmarshal([]byte(detail), &record) != nil {
			continue
		}
		item := result[account]
		if item.IDs == nil {
			item.IDs, item.Names = map[string]bool{}, map[string]bool{}
		}
		for _, name := range record.Names {
			if id := reportUnitID(name); id != "" {
				item.IDs[id] = true
			}
		}
		result[account] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, auditRows.Err()
}

func isArchivedReportUnit(item map[string]any, archived map[string]archivedReportUnit) bool {
	account := importString(item["account"])
	unitID := importString(item["adUnitId"])
	unit := strings.ToLower(strings.TrimSpace(importString(item["adUnit"])))
	entry, ok := archived[account]
	if ok && ((unitID != "" && entry.IDs[unitID]) || (unit != "" && entry.Names[unit])) {
		return true
	}
	if account != "" {
		return false
	}
	for _, entry := range archived {
		if (unitID != "" && entry.IDs[unitID]) || (unit != "" && entry.Names[unit]) {
			return true
		}
	}
	return false
}

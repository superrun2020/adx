package main

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"time"
)

type currentBillingLink struct {
	Domain      string `json:"domain"`
	NetworkCode string `json:"networkCode"`
	AccountName string `json:"accountName"`
	ChannelName string `json:"channelName,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
	Status      string `json:"status"`
}

func (a *app) listCurrentBillingLinks(w http.ResponseWriter, r *http.Request) {
	month, items, err := a.currentBillingLinks(r.Context(), time.Now())
	if err != nil {
		a.billingError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "month": month, "items": items})
}

// Use the latest local link catalog for reconciliation before the next monthly
// GAM report is available. These rows do not affect saved bills or payouts.
func (a *app) currentBillingLinks(ctx context.Context, now time.Time) (string, []currentBillingLink, error) {
	beijing := now.UTC().Add(8 * time.Hour)
	month := beijing.Format("2006-01")
	nextMonth := time.Date(beijing.Year(), beijing.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return month, nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT id,network_code,COALESCE(NULLIF(account_email,''),name) name,enabled,rest_sync_enabled,rest_network_timezone FROM soap_accounts WHERE status='active' ORDER BY network_code")
	if err != nil {
		return month, nil, err
	}
	accounts, err := scanMaps(rows)
	if err != nil {
		return month, nil, err
	}
	rows, err = tx.QueryContext(ctx, "SELECT id,name FROM channels WHERE status='active' AND internal_only=0")
	if err != nil {
		return month, nil, err
	}
	channels, err := scanMaps(rows)
	if err != nil {
		return month, nil, err
	}
	channelNames := make(map[int64]string, len(channels))
	for _, row := range channels {
		channelNames[intMap(row, "id")] = fieldString(row, "name")
	}

	facts := dbSQL("revenue_facts", "adx_unit_daily")
	query := `WITH revenue AS (
		SELECT domain, MAX(report_date) AS last_revenue_date
		FROM ` + facts + ` WHERE source_file>=? AND source_file<? AND report_date BETWEEN ? AND ?
		AND report_date<? AND domain<>'' AND revenue<>0 GROUP BY domain
	), catalog AS (
		SELECT domain FROM link_metadata WHERE network_code=? AND notes NOT LIKE '"+deletedLinkMarker+"%'
		UNION SELECT domain FROM adx_gam_report_domains WHERE network_code=? AND domain<>''
		UNION SELECT domain FROM channel_domains WHERE gam_account_id=?
		UNION SELECT domain FROM revenue
	)
	SELECT c.domain,m.updated_at,r.last_revenue_date FROM catalog c
	LEFT JOIN link_metadata m ON m.network_code=? AND m.domain=c.domain
	LEFT JOIN revenue r ON r.domain=c.domain WHERE r.last_revenue_date IS NOT NULL OR ` + currentLinkSQL("m.network_code", "c.domain")
	items := []currentBillingLink{}
	for _, account := range accounts {
		network := fieldString(account, "network_code")
		zone := fieldString(account, "rest_network_timezone")
		if _, err := time.LoadLocation(zone); err != nil || zone == "" {
			zone = "Asia/Shanghai"
		}
		through, err := localGamDateAt(zone, now, 0)
		if err != nil {
			return month, nil, err
		}
		owners, err := readBillingOwners(ctx, tx, network)
		if err != nil {
			return month, nil, err
		}
		prefix := "gam-rest:" + network
		rows, err := tx.QueryContext(ctx, query,
			prefix+":", prefix+";", month+"-01", through, nextMonth, network, network, intMap(account, "id"), network)
		if err != nil {
			return month, nil, err
		}
		links, err := scanMaps(rows)
		if err != nil {
			return month, nil, err
		}
		for _, row := range links {
			domain := fieldString(row, "domain")
			if !hostnamePattern.MatchString(domain) || net.ParseIP(domain) != nil {
				continue
			}
			channelID := owners.ownerAt(domain, through)
			item := currentBillingLink{Domain: domain, NetworkCode: network, AccountName: fieldString(account, "name"),
				ChannelName: channelNames[channelID], UpdatedAt: fieldString(row, "updated_at")}
			lastRevenueDate := fieldString(row, "last_revenue_date")
			switch {
			case item.ChannelName == "":
				item.Status = "unassigned"
			case intMap(account, "enabled") != 1 || intMap(account, "rest_sync_enabled") != 1:
				item.Status = "sync_inactive"
			case lastRevenueDate == "" || owners.ownerAt(domain, lastRevenueDate) != channelID:
				item.Status = "no_revenue"
			default:
				item.Status = "awaiting_billing"
			}
			items = append(items, item)
		}
	}
	return month, items, nil
}

package main

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

func (a *app) reportRollbackAmount(ctx context.Context, start, end string, q url.Values, u user, isAdmin bool) (float64, error) {
	where, args, err := a.reportRollbackFilter(ctx, start, end, q, u, isAdmin)
	if err != nil {
		return 0, err
	}
	query := "SELECT COALESCE(SUM(CASE WHEN e.old_revenue>e.new_revenue THEN e.old_revenue-e.new_revenue ELSE 0 END),0) FROM regression_events e JOIN soap_accounts s ON s.id=e.soap_account_id LEFT JOIN upstream_accounts ua ON ua.soap_account_id=e.soap_account_id WHERE " + strings.Join(where, " AND ")
	var value float64
	if err := a.db.QueryRowContext(ctx, query, args...).Scan(&value); err != nil {
		return 0, err
	}
	return value, nil
}

func (a *app) reportRollbackFilter(ctx context.Context, start, end string, q url.Values, u user, isAdmin bool) ([]string, []any, error) {
	where := []string{"e.cadence='day'", "e.period_end>=?", "e.period_start<=?"}
	args := []any{start, end}
	if account := strings.TrimSpace(q.Get("upstreamAccount")); account != "" {
		where = append(where, "ua.account_key=?")
		args = append(args, account)
	}
	if domain := strings.TrimSpace(q.Get("domain")); domain != "" {
		where = append(where, "e.domain LIKE ?")
		args = append(args, "%"+domain+"%")
	}
	if isAdmin {
		if raw := q.Get("channelId"); raw != "" {
			filter, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || filter < 1 {
				return nil, nil, nil
			}
			where = append(where, regressionEventChannelExpr()+"=?")
			args = append(args, filter)
		}
	} else if u.ChannelID.Valid && u.ChannelID.Int64 > 0 {
		scope, scopeArgs, err := a.channelAssignedScope(ctx, u.ChannelID.Int64, "e.soap_account_id", "e.domain", "e.period_end")
		if err != nil {
			return nil, nil, err
		}
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	return where, args, nil
}

func (a *app) reportRollbackByDomain(ctx context.Context, start, end string, q url.Values, u user, isAdmin bool) (map[string]float64, error) {
	where, args, err := a.reportRollbackFilter(ctx, start, end, q, u, isAdmin)
	if err != nil {
		return nil, err
	}
	if where == nil {
		return map[string]float64{}, nil
	}
	rows, err := a.db.QueryContext(ctx, `SELECT COALESCE(ua.account_key,''),e.domain,
		SUM(CASE WHEN e.old_revenue>e.new_revenue THEN e.old_revenue-e.new_revenue ELSE 0 END)
		FROM regression_events e
		JOIN soap_accounts s ON s.id=e.soap_account_id
		LEFT JOIN upstream_accounts ua ON ua.soap_account_id=e.soap_account_id
		WHERE `+strings.Join(where, " AND ")+`
		GROUP BY ua.account_key,e.domain`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]float64{}
	for rows.Next() {
		var account, domain string
		var value float64
		if err := rows.Scan(&account, &domain, &value); err != nil {
			return nil, err
		}
		account = strings.ToLower(account)
		domain = strings.ToLower(domain)
		result[account+"\x00"+domain] = value
		result["\x00"+domain] += value
	}
	return result, rows.Err()
}

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type billingOwners struct {
	account                        int64
	locked                         bool
	explicit, roots, links, legacy map[string]int64
	starts                         map[string]string
}

// Keep this order in sync with resolveChannelAssignment in channel-domain-catalog.mjs.
func (o billingOwners) owner(domain string) int64 {
	if !hostnamePattern.MatchString(domain) || net.ParseIP(domain) != nil {
		return 0
	}
	if id, ok := o.explicit[domain]; ok {
		return id
	}
	for suffix := domain; suffix != ""; {
		if id := o.roots[suffix]; id != 0 {
			return id
		}
		_, tail, ok := strings.Cut(suffix, ".")
		if !ok {
			break
		}
		suffix = tail
	}
	if o.locked && o.account != 0 {
		return o.account
	}
	if id := o.links[domain]; id != 0 {
		return id
	}
	if id := o.legacy[domain]; id != 0 {
		return id
	}
	return o.account
}

func (o billingOwners) ownerAt(domain, date string) int64 {
	if o.starts[domain] > date {
		return 0
	}
	return o.owner(domain)
}

func readBillingOwners(ctx context.Context, tx *sql.Tx, network string) (billingOwners, error) {
	o := billingOwners{explicit: map[string]int64{}, roots: map[string]int64{}, links: map[string]int64{}, legacy: map[string]int64{}}
	err := tx.QueryRowContext(ctx, "SELECT COALESCE(rest_channel_id,0),channel_locked_to_account FROM soap_accounts WHERE network_code=? AND status='active'", network).Scan(&o.account, &o.locked)
	if err != nil {
		return o, err
	}
	today := time.Now().UTC().Add(8 * time.Hour).Format(time.DateOnly)
	queries := []struct {
		mapping map[string]int64
		query   string
		args    []any
	}{
		{o.roots, "SELECT LOWER(d.root_domain),d.channel_id FROM gam_domain_channel_assignments d JOIN channels c ON c.id=d.channel_id WHERE c.status='active' AND d.effective_from<=? ORDER BY d.effective_from", []any{today}},
		{o.explicit, "SELECT LOWER(domain),COALESCE(channel_id,0) FROM link_metadata WHERE network_code=? AND channel_assigned=1", []any{network}},
		{o.links, "SELECT LOWER(domain),channel_id FROM link_metadata WHERE network_code=? AND channel_id IS NOT NULL", []any{network}},
		{o.legacy, "SELECT LOWER(cd.domain),cd.channel_id FROM channel_domains cd JOIN channels c ON c.id=cd.channel_id LEFT JOIN soap_accounts s ON s.id=cd.gam_account_id WHERE c.status='active' AND (cd.gam_account_id IS NULL OR s.network_code=?) ORDER BY cd.domain,cd.id", []any{network}},
	}
	for _, q := range queries {
		rows, err := tx.QueryContext(ctx, q.query, q.args...)
		if err != nil {
			return o, err
		}
		for rows.Next() {
			var domain string
			var id int64
			if err := rows.Scan(&domain, &id); err != nil {
				rows.Close()
				return o, err
			}
			q.mapping[domain] = id
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return o, err
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT LOWER(domain),channel_start_date FROM link_metadata WHERE network_code=? AND channel_assigned=1 AND channel_start_date IS NOT NULL", network)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	o.starts = map[string]string{}
	for rows.Next() {
		var domain, date string
		if err := rows.Scan(&domain, &date); err != nil {
			return o, err
		}
		o.starts[domain] = date
	}
	return o, rows.Err()
}

type billFactSnapshot struct {
	Date, Domain, Unit string
	USD                decimal.Decimal
}

func encodeBillSnapshot(facts []monthlyRevenueFact) ([]byte, error) {
	rows := make([]billFactSnapshot, len(facts))
	for i, f := range facts {
		rows[i] = billFactSnapshot{f.date, f.domain, f.unit, f.revenue}
	}
	return json.Marshal(rows)
}
func billOwnerStamp(o billingOwners) string {
	keys := []any{o.account, o.locked, o.explicit, o.roots, o.links, o.legacy}
	if len(o.starts) > 0 {
		keys = append(keys, o.starts)
	}
	raw, _ := json.Marshal(keys)
	return sha256Hex(string(raw))
}

// Lock the bill headers in a stable order for both refresh and dispatch.
func refreshBillMonthTx(ctx context.Context, tx *sql.Tx, month string) error {
	lockedMonth, err := monthLocked(ctx, tx, month)
	if err != nil || lockedMonth {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT b.id,b.network_code,b.fx_rate,s.account_key,s.owner_stamp
 FROM adx_monthly_bills b JOIN adx_bill_source_snapshots s ON s.bill_id=b.id
 WHERE b.bill_month=? AND b.updated_by='gam-monthly-billing' ORDER BY b.id`+dbSQL("", " FOR UPDATE"), month)
	if err != nil {
		return err
	}
	type header struct {
		id             int64
		network        string
		rate           decimal.Decimal
		account, stamp string
	}
	var bills []header
	for rows.Next() {
		var b header
		if err := rows.Scan(&b.id, &b.network, &b.rate, &b.account, &b.stamp); err != nil {
			rows.Close()
			return err
		}
		bills = append(bills, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var policy string
	if len(bills) > 0 && month >= "2026-12" {
		for _, q := range []string{"SELECT id,share_percent,status,internal_only,name FROM channels ORDER BY id", "SELECT id,share_percent,status,account_key FROM upstream_accounts ORDER BY id", "SELECT * FROM channel_share_versions ORDER BY id", "SELECT * FROM channel_share_rules ORDER BY id", "SELECT * FROM channel_domain_share_rules ORDER BY id", "SELECT * FROM upstream_share_versions ORDER BY id"} {
			values, e := queryMaps(tx, q)
			if e != nil {
				return e
			}
			policy += marshalText(values)
		}
	}
	for _, b := range bills {
		owners, err := readBillingOwners(ctx, tx, b.network)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		revised, version, err := revisedBillDays(ctx, tx, b.id, b.account, month)
		if err != nil {
			return err
		}
		stamp := billOwnerStamp(owners)
		if policy != "" {
			stamp = sha256Hex(stamp + policy)
		}
		if version > 0 {
			stamp = sha256Hex(fmt.Sprintf("%s:%d", stamp, version))
		}
		if b.stamp == stamp {
			continue
		}
		var payload []byte
		if err := tx.QueryRowContext(ctx, "SELECT facts FROM adx_bill_source_snapshots WHERE bill_id=?", b.id).Scan(&payload); err != nil {
			return err
		}
		var stored []billFactSnapshot
		if err := json.Unmarshal(payload, &stored); err != nil {
			return err
		}
		facts := make([]monthlyRevenueFact, 0, len(stored))
		for _, v := range stored {
			if _, ok := revised[v.Date]; !ok {
				facts = append(facts, monthlyRevenueFact{v.Date, v.Domain, v.Unit, v.USD})
			}
		}
		for _, changes := range revised {
			facts = append(facts, changes...)
		}
		totals, byOwner, err := monthlyBillAllocations(ctx, tx, facts, b.account, owners)
		if err != nil {
			return err
		}
		bill := monthlyBill{Month: month, FXRate: b.rate}
		populateMonthlyBill(&bill, totals, byOwner)
		var gross, upstream decimal.Decimal
		if err := tx.QueryRowContext(ctx, "SELECT gross,upstream FROM adx_monthly_bills WHERE id=?", b.id).Scan(&gross, &upstream); err != nil {
			return err
		}
		if !gross.Equal(bill.Gross) || !upstream.Equal(bill.Upstream) {
			if len(revised) == 0 && (!gross.Equal(bill.Gross) || policy == "") {
				return fmt.Errorf("bill %d source totals changed", b.id)
			}
			if _, err = tx.ExecContext(ctx, "UPDATE adx_monthly_bills SET gross=?,upstream=?,upstream_percent=? WHERE id=?", bill.Gross, bill.Upstream, bill.UpstreamPercent, b.id); err != nil {
				return err
			}
		}
		lockedRows, err := tx.QueryContext(ctx, "SELECT channel_id FROM adx_channel_monthly_bills WHERE bill_month=?", month)
		if err != nil {
			return err
		}
		locked := map[int64]bool{}
		for lockedRows.Next() {
			var id int64
			if err := lockedRows.Scan(&id); err != nil {
				lockedRows.Close()
				return err
			}
			locked[id] = true
		}
		err = lockedRows.Err()
		lockedRows.Close()
		if err != nil {
			return err
		}
		old, err := tx.QueryContext(ctx, "SELECT domain,channel_id FROM adx_monthly_bill_links WHERE bill_id=?", b.id)
		if err != nil {
			return err
		}
		original := map[string]int64{}
		for old.Next() {
			var domain string
			var id int64
			if err := old.Scan(&domain, &id); err != nil {
				old.Close()
				return err
			}
			original[domain] = id
		}
		err = old.Err()
		old.Close()
		if err != nil {
			return err
		}
		next := map[string]billLink{}
		for _, line := range bill.Links {
			next[line.Domain] = line
		}
		// Freeze a domain if either side of a transfer already has an issued bill.
		var added []billLink
		for domain, previous := range original {
			line := next[domain]
			if locked[previous] || locked[line.ChannelID] {
				delete(next, domain)
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM adx_monthly_bill_links WHERE bill_id=? AND domain=?", b.id, domain); err != nil {
				return err
			}
		}
		for _, line := range next {
			if !locked[line.ChannelID] {
				added = append(added, line)
			}
		}
		if err := insertMonthlyBillLinks(ctx, tx, b.id, added); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE adx_bill_source_snapshots SET owner_stamp=? WHERE bill_id=?", stamp, b.id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE adx_monthly_bills SET revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE id=?", b.id); err != nil {
			return err
		}
	}
	return nil
}
func (a *app) refreshBillMonth(ctx context.Context, month string) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockUnitDays(ctx, tx); err != nil {
		return err
	}
	if err := refreshBillMonthTx(ctx, tx, month); err != nil {
		return err
	}
	return tx.Commit()
}

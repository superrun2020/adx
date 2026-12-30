package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const monthlyFXURL = "https://api.frankfurter.dev/v2/rates"

type monthlyFXQuote struct {
	Date  string
	Base  string
	Quote string
	Rate  decimal.Decimal
}

func fetchMonthlyFX(ctx context.Context, endpoint string, end time.Time) (monthlyFXQuote, error) {
	query := url.Values{"base": {"USD"}, "quotes": {"IDR"}, "providers": {"ECB"},
		"from": {end.AddDate(0, 0, -7).Format(time.DateOnly)}, "to": {end.Format(time.DateOnly)}}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return monthlyFXQuote{}, err
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return monthlyFXQuote{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return monthlyFXQuote{}, fmt.Errorf("monthly_fx_http_%d", response.StatusCode)
	}
	var quotes []monthlyFXQuote
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&quotes); err != nil {
		return monthlyFXQuote{}, err
	}
	var selected monthlyFXQuote
	for _, item := range quotes {
		date, err := time.Parse(time.DateOnly, item.Date)
		if err != nil || date.After(end) || date.Before(end.AddDate(0, 0, -7)) || item.Base != "USD" || item.Quote != "IDR" ||
			item.Rate.LessThan(decimal.NewFromInt(1)) || item.Rate.GreaterThan(decimal.NewFromInt(1000000)) {
			continue
		}
		if item.Date > selected.Date {
			selected = item
		}
	}
	if selected.Date == "" {
		return monthlyFXQuote{}, errors.New("monthly_fx_unavailable")
	}
	selected.Rate = selected.Rate.Round(8)
	return selected, nil
}

var monthlyBillDimensions = []string{"DATE", "SITE", "AD_UNIT_NAME"}
var monthlyBillMetrics = []string{"AD_EXCHANGE_REVENUE"}

func validateMonthlyBillReport(report map[string]any, network string) error {
	if err := resourceForNetwork(reportPattern, importString(report["name"]), network, "invalid_billing_report_name"); err != nil {
		return err
	}
	d := object(report["reportDefinition"])
	if !reflect.DeepEqual(stringSlice(d["dimensions"]), monthlyBillDimensions) || !reflect.DeepEqual(stringSlice(d["metrics"]), monthlyBillMetrics) ||
		d["currencyCode"] != "USD" || d["timeZoneSource"] != "PUBLISHER" || d["reportType"] != "HISTORICAL" ||
		d["comparisonDateRange"] != nil || d["timePeriodColumn"] != nil || len(array(d["filters"])) > 0 {
		return errors.New("monthly_billing_report_definition_mismatch")
	}
	return nil
}

func (a *app) monthlyBillReport(ctx context.Context, network, token, start, end string) (string, error) {
	definition, err := reportDefinition(start, end)
	if err != nil {
		return "", err
	}
	definition["dimensions"], definition["metrics"] = monthlyBillDimensions, monthlyBillMetrics
	var name string
	err = a.db.QueryRowContext(ctx, "SELECT report_name FROM adx_monthly_bill_reports WHERE network_code=?", network).Scan(&name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if name != "" {
		if err := resourceForNetwork(reportPattern, name, network, "invalid_billing_report_name"); err != nil {
			return "", err
		}
		report, err := a.gamRequest(ctx, network, token, name, http.MethodGet, nil, nil)
		if err == nil {
			if err = validateMonthlyBillReport(report, network); err != nil {
				return "", err
			}
			if object(report["reportDefinition"])["dateRange"] != nil {
				fixed := object(object(object(report["reportDefinition"])["dateRange"])["fixed"])
				if dateRangeMatches(fixed, start, end) {
					return name, nil
				}
			}
			body := map[string]any{"name": name, "reportDefinition": map[string]any{"dateRange": definition["dateRange"]}}
			report, err = a.gamRequest(ctx, network, token, name, http.MethodPatch, url.Values{"updateMask": {"reportDefinition.dateRange"}}, body)
			if err != nil {
				return "", err
			}
			return name, validateMonthlyBillReport(report, network)
		}
		if !strings.HasPrefix(err.Error(), "gam_http_404:") {
			return "", err
		}
	}
	body := map[string]any{"displayName": "AdX Control monthly billing " + network, "visibility": "HIDDEN", "reportDefinition": definition}
	report, err := a.gamRequest(ctx, network, token, "networks/"+network+"/reports", http.MethodPost, nil, body)
	if err != nil {
		return "", err
	}
	if err = validateMonthlyBillReport(report, network); err != nil {
		return "", err
	}
	name = importString(report["name"])
	_, err = a.db.ExecContext(ctx, "INSERT INTO adx_monthly_bill_reports(network_code,report_name) VALUES(?,?)"+
		onConflictUpdate("network_code", "report_name=excluded.report_name"), network, name)
	return name, err
}

type monthlyRevenueFact struct {
	date, domain, unit string
	revenue            decimal.Decimal
}

func monthlyRevenueFacts(rows []any, start, end string, divisor int64) ([]monthlyRevenueFact, error) {
	if divisor != 1 && divisor != 1000000 {
		return nil, errors.New("invalid_billing_money_unit")
	}
	shift := int32(0)
	if divisor == 1000000 {
		shift = -6
	}
	facts := make([]monthlyRevenueFact, 0, len(rows))
	for _, value := range rows {
		row := object(value)
		dims, groups := array(row["dimensionValues"]), array(row["metricValueGroups"])
		if len(dims) != 3 || len(groups) != 1 {
			return nil, errors.New("monthly_billing_report_columns_mismatch")
		}
		metrics := array(object(groups[0])["primaryValues"])
		if len(metrics) != 1 {
			return nil, errors.New("monthly_billing_report_columns_mismatch")
		}
		date, dateErr := restDate(dims[0])
		domain, domainErr := restString(dims[1])
		unit, unitErr := restString(dims[2])
		scalar, scalarErr := restScalar(metrics[0])
		revenue, moneyErr := decimal.NewFromString(importString(scalar))
		if dateErr != nil || date < start || date > end || domainErr != nil || unitErr != nil || scalarErr != nil || moneyErr != nil {
			return nil, errors.New("invalid_monthly_billing_report_row")
		}
		if !revenue.IsZero() {
			facts = append(facts, monthlyRevenueFact{date: date, domain: normalizedDomain(domain), unit: unit, revenue: revenue.Shift(shift)})
		}
	}
	return facts, nil
}

type monthlyBillAmounts struct{ gross, upstream, payout decimal.Decimal }
type monthlyBillOwner struct {
	domain, name string
	channelID    int64
}

func monthlyBillAllocations(ctx context.Context, tx *sql.Tx, facts []monthlyRevenueFact, account string, owners billingOwners) (monthlyBillAmounts, map[monthlyBillOwner]monthlyBillAmounts, error) {
	var total monthlyBillAmounts
	lines := make(map[monthlyBillOwner]monthlyBillAmounts)
	textParam := dbSQL("CAST(? AS TEXT)", "CAST(? AS CHAR CHARACTER SET utf8mb4) COLLATE utf8mb4_0900_bin")
	row := "SELECT ?," + textParam + "," + textParam + "," + textParam + ",?"
	querySuffix := "), scoped AS (SELECT input.*," + textParam + " account FROM input) " +
		"SELECT rf.idx,rf.domain,COALESCE(c.id,0),COALESCE(c.name,'')," + upstreamShareSQL("rf") + "," + channelRuleShareForDomainSQL("rf", "rf.channel_id", "rf.domain") +
		" FROM scoped rf LEFT JOIN channels c ON c.id=rf.channel_id AND c.internal_only=0 AND c.status<>'deleted'"
	for start := 0; start < len(facts); start += 150 {
		batch := facts[start:min(start+150, len(facts))]
		args := make([]any, 0, len(batch)*5+2)
		for idx, fact := range batch {
			args = append(args, idx, fact.date, fact.domain, fact.unit, owners.ownerAt(fact.domain, fact.date))
		}
		args = append(args, account)
		query := "WITH input(idx,report_date,domain,ad_unit,channel_id) AS (" + row + strings.Repeat(" UNION ALL "+row, len(batch)-1) + querySuffix
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return total, nil, err
		}
		for rows.Next() {
			var idx int
			var owner monthlyBillOwner
			var upstreamShare, channelShare decimal.Decimal
			if err = rows.Scan(&idx, &owner.domain, &owner.channelID, &owner.name, &upstreamShare, &channelShare); err != nil {
				break
			}
			gross := batch[idx].revenue
			upstream := gross.Mul(upstreamShare).Shift(-2)
			total.gross, total.upstream = total.gross.Add(gross), total.upstream.Add(upstream)
			if owner.channelID == 0 || owner.domain == "" {
				continue
			}
			line := lines[owner]
			line.gross, line.upstream = line.gross.Add(gross), line.upstream.Add(upstream)
			line.payout = line.payout.Add(upstream.Mul(channelShare).Shift(-2))
			lines[owner] = line
		}
		rowsErr := rows.Err()
		rows.Close()
		if err != nil {
			return total, nil, err
		}
		if rowsErr != nil {
			return total, nil, rowsErr
		}
	}
	return total, lines, nil
}

func billShare(part, whole decimal.Decimal) decimal.Decimal {
	if whole.IsZero() {
		return decimal.Zero
	}
	return part.Mul(billHundred).DivRound(whole, 6)
}

func populateMonthlyBill(bill *monthlyBill, totals monthlyBillAmounts, lines map[monthlyBillOwner]monthlyBillAmounts) {
	// From December 2026 the additional settlement factor applies once,
	// after the configured upstream share, only to automatic monthly bills.
	factor := decimal.NewFromInt(1)
	if bill.Month >= "2026-12" {
		factor = decimal.New(999, -3)
	}
	totals.upstream = totals.upstream.Mul(factor)
	toIDR := func(value decimal.Decimal) decimal.Decimal { return value.Mul(bill.FXRate).Round(2) }
	bill.Gross, bill.Upstream = toIDR(totals.gross.Round(2)), toIDR(totals.upstream.Round(2))
	bill.UpstreamPercent = billShare(totals.upstream, totals.gross)
	owners := make([]monthlyBillOwner, 0, len(lines))
	for owner := range lines {
		owners = append(owners, owner)
	}
	sort.Slice(owners, func(i, j int) bool {
		if owners[i].domain == owners[j].domain {
			return owners[i].channelID < owners[j].channelID
		}
		return owners[i].domain < owners[j].domain
	})
	for _, owner := range owners {
		line := lines[owner]
		line.payout = line.payout.Mul(factor)
		line.upstream = line.upstream.Mul(factor)
		payoutUSD := line.payout.Round(2)
		localPayout := toIDR(payoutUSD)
		if bill.Month >= "2026-12" {
			localPayout = toIDR(line.payout)
		}
		bill.Links = append(bill.Links, billLink{Domain: owner.domain, ChannelID: owner.channelID, ChannelName: owner.name,
			SharePercent: billShare(line.payout, line.upstream), Gross: toIDR(line.gross), Upstream: toIDR(line.upstream),
			Payout: localPayout, PayoutUSD: payoutUSD})
	}
}

func (a *app) generateMonthlyBill(ctx context.Context, account map[string]any, month, end time.Time, quote monthlyFXQuote) error {
	start, through := month.Format(time.DateOnly), end.Format(time.DateOnly)
	network, accountID := importString(account["network_code"]), intMap(account, "id")
	_, accountKey, err := a.gamMapping(account)
	if err != nil {
		return err
	}
	token, err := a.tokenFor(ctx, account)
	if err != nil {
		return err
	}
	name, err := a.monthlyBillReport(ctx, network, token, start, through)
	if err != nil {
		return err
	}
	result, err := a.fetchRestReport(ctx, network, token, name)
	if err != nil {
		return err
	}
	if !dateRangeMatches(result.dateRanges[0], start, through) {
		return errors.New("monthly_billing_report_range_mismatch")
	}
	if len(result.rows) == 0 {
		return nil
	}
	facts, err := monthlyRevenueFacts(result.rows, start, through, intMap(account, "rest_money_divisor"))
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockUnitDays(ctx, tx); err != nil {
		return err
	}
	locked, err := monthLocked(ctx, tx, month.Format("2006-01"))
	if err != nil || locked {
		return err
	}
	owners, err := readBillingOwners(ctx, tx, network)
	if err != nil {
		return err
	}
	totals, lines, err := monthlyBillAllocations(ctx, tx, facts, accountKey, owners)
	if err != nil {
		return err
	}
	if len(result.rows) == 0 || totals.gross.IsZero() && len(lines) == 0 {
		return nil
	}
	bill := monthlyBill{Month: month.Format("2006-01"), GAMAccountID: accountID, NetworkCode: network,
		GAMAccountName: importString(account["name"]), SettlementAccount: importString(account["name"]),
		Currency: "IDR", SettlementDate: through, FXDate: quote.Date, FXRate: quote.Rate}
	populateMonthlyBill(&bill, totals, lines)
	const actor = "gam-monthly-billing"
	id, err := insertMonthlyBill(ctx, tx, bill, actor)
	if err != nil || id == 0 {
		return err
	}
	if err = insertMonthlyBillLinks(ctx, tx, id, bill.Links); err != nil {
		return err
	}
	payload, err := encodeBillSnapshot(facts)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO adx_bill_source_snapshots(bill_id,account_key,owner_stamp,facts) VALUES(?,?,?,?)", id, accountKey, billOwnerStamp(owners), payload); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO revenue_bill_basis(bill_id,batch_cutoff) SELECT ?,COALESCE(MAX(id),0) FROM revenue_pull_batches", id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	a.audit(actor, "billing.monthly_bill_generated", "monthly_bill", id, marshalText(map[string]any{"month": bill.Month, "networkCode": network, "reportResult": result.name, "fxDate": quote.Date}), "")
	log.Printf("monthly_bill_generated account=%d month=%s gam_rows=%d line_count=%d", accountID, bill.Month, len(result.rows), len(bill.Links))
	return nil
}

func (a *app) runMonthlyBilling(ctx context.Context, now time.Time, loadFX func(context.Context, string, time.Time) (monthlyFXQuote, error)) error {
	accounts, err := queryMaps(a.db, "SELECT * FROM soap_accounts WHERE status='active' AND enabled=1 AND rest_sync_enabled=1 ORDER BY id")
	if err != nil {
		return err
	}
	quotes := map[string]monthlyFXQuote{}
	var failures error
	for _, account := range accounts {
		zone, err := time.LoadLocation(importString(account["rest_network_timezone"]))
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		local := now.In(zone)
		current := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, zone)
		if local.Before(current.AddDate(0, 0, 2)) {
			current = current.AddDate(0, -1, 0)
		}
		// Retry the most recent eligible month, leaving any already issued bill intact.
		month := current.AddDate(0, -1, 0)
		label := month.Format("2006-01")
		network := importString(account["network_code"])
		var existing int64
		err = a.db.QueryRowContext(ctx, "SELECT id FROM adx_monthly_bills WHERE bill_month=? AND network_code=?", label, network).Scan(&existing)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		end := current.AddDate(0, 0, -1)
		// FX days are ISO dates, independent of a GAM network's timezone.
		fxDay, _ := time.Parse(time.DateOnly, end.Format(time.DateOnly))
		quote, cached := quotes[label]
		if !cached {
			quote, err = loadFX(ctx, monthlyFXURL, fxDay)
			if err != nil {
				return errors.Join(failures, err)
			}
			quotes[label] = quote
		}
		accountCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		err = a.generateMonthlyBill(accountCtx, account, month, end, quote)
		cancel()
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("network=%s month=%s: %w", network, label, err))
		}
	}
	return failures
}

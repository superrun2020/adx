package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type billLinkInput struct {
	Domain       string `json:"domain"`
	ChannelID    int64  `json:"channelId"`
	SharePercent string `json:"sharePercent"`
	Gross        string `json:"gross"`
}

type billInput struct {
	Month             string          `json:"month"`
	GAMAccountID      int64           `json:"gamAccountId"`
	SettlementAccount string          `json:"settlementAccount"`
	Currency          string          `json:"currency"`
	SettlementDate    string          `json:"settlementDate"`
	FXRate            string          `json:"fxRate"`
	Gross             string          `json:"gross"`
	Upstream          string          `json:"upstream"`
	UpstreamPercent   string          `json:"upstreamPercent"`
	Revision          int64           `json:"revision"`
	Links             []billLinkInput `json:"links"`
}

type billLink struct {
	Domain       string          `json:"domain"`
	ChannelID    int64           `json:"channelId"`
	ChannelName  string          `json:"channelName"`
	SharePercent decimal.Decimal `json:"sharePercent"`
	Gross        decimal.Decimal `json:"gross"`
	Upstream     decimal.Decimal `json:"upstream"`
	Payout       decimal.Decimal `json:"payout"`
	PayoutUSD    decimal.Decimal `json:"payoutUsd"`
}

type monthlyBill struct {
	GrossUSD          decimal.Decimal `json:"grossUsd"`
	UpstreamUSD       decimal.Decimal `json:"upstreamUsd"`
	RetainedUSD       decimal.Decimal `json:"retainedUsd"`
	ID                int64           `json:"id"`
	Month             string          `json:"month"`
	GAMAccountID      int64           `json:"gamAccountId"`
	NetworkCode       string          `json:"networkCode"`
	GAMAccountName    string          `json:"gamAccountName"`
	SettlementAccount string          `json:"settlementAccount"`
	Currency          string          `json:"currency"`
	SettlementDate    string          `json:"settlementDate"`
	FXRate            decimal.Decimal `json:"fxRate"`
	FXDate            string          `json:"fxDate,omitempty"`
	Gross             decimal.Decimal `json:"gross"`
	Upstream          decimal.Decimal `json:"upstream"`
	UpstreamPercent   decimal.Decimal `json:"upstreamPercent"`
	Revision          int64           `json:"revision"`
	Links             []billLink      `json:"links"`
}

var billNumber = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,8})?$`)
var billCurrency = regexp.MustCompile(`^[A-Z]{3}$`)
var billHundred = decimal.NewFromInt(100)

func billDecimal(raw string, scale int32) (decimal.Decimal, error) {
	if !billNumber.MatchString(raw) {
		return decimal.Zero, errors.New("invalid billing number")
	}
	value, err := decimal.NewFromString(raw)
	if err != nil || !value.Equal(value.Round(scale)) {
		return decimal.Zero, errors.New("invalid billing precision")
	}
	return value, nil
}

func calculateBill(input billInput) (monthlyBill, error) {
	bill := monthlyBill{
		Month: input.Month, GAMAccountID: input.GAMAccountID, SettlementAccount: strings.TrimSpace(input.SettlementAccount),
		Currency: strings.ToUpper(strings.TrimSpace(input.Currency)), SettlementDate: input.SettlementDate,
		Revision: input.Revision, Links: []billLink{},
	}
	if _, err := time.Parse("2006-01", bill.Month); err != nil || !validDate(bill.SettlementDate) ||
		bill.GAMAccountID < 1 || bill.SettlementAccount == "" || len([]rune(bill.SettlementAccount)) > 200 ||
		!billCurrency.MatchString(bill.Currency) || len(input.Links) > 500 {
		return bill, errors.New("invalid_bill_details")
	}
	gross, grossErr := billDecimal(input.Gross, 2)
	rate, rateErr := billDecimal(input.FXRate, 8)
	percent := decimal.Zero
	var percentErr error
	if strings.TrimSpace(input.UpstreamPercent) != "" {
		percent, percentErr = billDecimal(input.UpstreamPercent, 6)
	}
	if input.Upstream == "" && input.UpstreamPercent == "" {
		return bill, errors.New("invalid_bill_amounts")
	}
	if grossErr != nil || rateErr != nil || rate.LessThan(decimal.New(1, -6)) || (bill.Currency == "USD" && !rate.Equal(decimal.NewFromInt(1))) ||
		percentErr != nil || percent.GreaterThan(billHundred) {
		return bill, errors.New("invalid_bill_amounts")
	}
	bill.Gross, bill.FXRate = gross, rate
	bill.Upstream = gross.Mul(percent).DivRound(billHundred, 2)
	if strings.TrimSpace(input.Upstream) != "" {
		actual, err := billDecimal(input.Upstream, 2)
		if err != nil || actual.GreaterThan(gross) || (gross.IsZero() && !actual.IsZero()) {
			return bill, errors.New("invalid_bill_amounts")
		}
		bill.Upstream = actual
		if !gross.IsZero() {
			percent = actual.Mul(billHundred).DivRound(gross, 6)
		}
	}
	bill.UpstreamPercent = percent
	if gross.GreaterThan(decimal.Zero) && len(input.Links) == 0 {
		return bill, errors.New("bill_links_required")
	}
	seen := make(map[string]bool)
	sort.SliceStable(input.Links, func(i, j int) bool {
		return normalizedDomain(input.Links[i].Domain) < normalizedDomain(input.Links[j].Domain)
	})
	allocated, allocatedUpstream := decimal.Zero, decimal.Zero
	for _, entry := range input.Links {
		domain := ""
		if strings.TrimSpace(entry.Domain) != "" {
			var err error
			domain, err = gamSiteDomain(entry.Domain)
			if err != nil {
				return bill, errors.New("invalid_bill_domain")
			}
		}
		if domain == "" || seen[strings.ToLower(domain)] || entry.ChannelID < 1 {
			return bill, errors.New("invalid_bill_links")
		}
		seen[strings.ToLower(domain)] = true
		amount, amountErr := billDecimal(entry.Gross, 2)
		share, shareErr := billDecimal(entry.SharePercent, 6)
		if amountErr != nil || shareErr != nil || share.GreaterThan(billHundred) {
			return bill, errors.New("invalid_bill_amounts")
		}
		allocated = allocated.Add(amount)
		if allocated.GreaterThan(gross) {
			return bill, errors.New("bill_links_exceed_gross")
		}
		cumulative := decimal.Zero
		if !gross.IsZero() {
			cumulative = bill.Upstream.Mul(allocated).DivRound(gross, 2)
		}
		upstream := cumulative.Sub(allocatedUpstream)
		allocatedUpstream = cumulative
		payout := upstream.Mul(share).DivRound(billHundred, 2)
		bill.Links = append(bill.Links, billLink{
			Domain: domain, ChannelID: entry.ChannelID, SharePercent: share, Gross: amount, Upstream: upstream,
			Payout: payout, PayoutUSD: payout.DivRound(rate, 2),
		})
	}
	if !allocated.Equal(gross) {
		return bill, errors.New("bill_links_must_match_gross")
	}
	bill.convertTotals()
	return bill, nil
}

func (b *monthlyBill) convertTotals() {
	b.GrossUSD = b.Gross.DivRound(b.FXRate, 2)
	b.UpstreamUSD = b.Upstream.DivRound(b.FXRate, 2)
	b.RetainedUSD = b.UpstreamUSD
	for _, link := range b.Links {
		b.RetainedUSD = b.RetainedUSD.Sub(link.PayoutUSD)
	}
}

const billSelect = "id,bill_month,gam_account_id,network_code,gam_account_name,settlement_account,currency,CAST(settlement_date AS CHAR),fx_rate,fx_date,gross,upstream,upstream_percent,revision"

func insertMonthlyBill(ctx context.Context, tx *sql.Tx, bill monthlyBill, actor string) (int64, error) {
	result, err := tx.ExecContext(ctx, insertOnce(`INSERT INTO adx_monthly_bills
		(bill_month,gam_account_id,network_code,gam_account_name,settlement_account,currency,settlement_date,fx_rate,fx_date,gross,upstream,upstream_percent,updated_by)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, "bill_month"), bill.Month, bill.GAMAccountID, bill.NetworkCode, bill.GAMAccountName, bill.SettlementAccount, bill.Currency,
		bill.SettlementDate, bill.FXRate, bill.FXDate, bill.Gross, bill.Upstream, bill.UpstreamPercent, actor)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return 0, err
	}
	return result.LastInsertId()
}

func insertMonthlyBillLinks(ctx context.Context, tx *sql.Tx, id int64, links []billLink) error {
	if len(links) == 0 {
		return nil
	}
	statement, err := tx.PrepareContext(ctx, `INSERT INTO adx_monthly_bill_links
		(bill_id,domain,channel_id,channel_name,share_percent,gross,upstream,payout,payout_usd) VALUES(?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer statement.Close()
	for _, link := range links {
		if _, err := statement.ExecContext(ctx, id, link.Domain, link.ChannelID, link.ChannelName, link.SharePercent, link.Gross, link.Upstream, link.Payout, link.PayoutUSD); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) listMonthlyBills(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if _, err := time.Parse("2006-01", month); err != nil {
		writeError(w, 400, "invalid_bill_month")
		return
	}

	u := currentUser(r)
	if u.Role == "channel" && (!u.ChannelID.Valid || u.ChannelID.Int64 < 1) {
		writeError(w, 403, "channel_required")
		return
	}
	ctx := r.Context()
	if u.Role == "channel" {
		query := `SELECT b.id,b.bill_month,b.network_code,b.gam_account_name,b.currency,
			b.settlement_date,b.fx_rate,b.fx_date,l.domain,l.channel_name,l.share_percent,l.gross,l.upstream,l.payout,l.payout_usd
			FROM adx_monthly_bill_links l JOIN adx_monthly_bills b ON b.id=l.bill_id
			WHERE l.channel_id=? AND b.bill_month=? ORDER BY b.network_code,l.domain`
		rows, err := a.db.QueryContext(ctx, query, u.ChannelID.Int64, month)
		if err != nil {
			a.billingError(w, err)
			return
		}
		defer rows.Close()
		type channelBillLine struct {
			ID             int64           `json:"billId"`
			Month          string          `json:"month"`
			NetworkCode    string          `json:"networkCode"`
			GAMAccountName string          `json:"gamAccountName"`
			Currency       string          `json:"currency"`
			SettlementDate string          `json:"settlementDate"`
			FXRate         decimal.Decimal `json:"fxRate"`
			FXDate         string          `json:"fxDate,omitempty"`
			Domain         string          `json:"domain"`
			ChannelName    string          `json:"channelName"`
			SharePercent   decimal.Decimal `json:"sharePercent"`
			SiteGross      decimal.Decimal `json:"siteGross"`
			SiteUpstream   decimal.Decimal `json:"siteUpstream"`
			Payout         decimal.Decimal `json:"payout"`
			PayoutUSD      decimal.Decimal `json:"payoutUsd"`
		}
		items := []channelBillLine{}
		currencyTotals := map[string]decimal.Decimal{}
		usdTotal := decimal.Zero
		for rows.Next() {
			var item channelBillLine
			if err = rows.Scan(&item.ID, &item.Month, &item.NetworkCode, &item.GAMAccountName, &item.Currency, &item.SettlementDate, &item.FXRate, &item.FXDate,
				&item.Domain, &item.ChannelName, &item.SharePercent, &item.SiteGross, &item.SiteUpstream, &item.Payout, &item.PayoutUSD); err != nil {
				a.billingError(w, err)
				return
			}
			currencyTotals[item.Currency] = currencyTotals[item.Currency].Add(item.Payout)
			usdTotal = usdTotal.Add(item.PayoutUSD)
			items = append(items, item)
		}
		if err = rows.Err(); err != nil {
			a.billingError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "items": items, "totals": map[string]any{"byCurrency": currencyTotals, "usd": usdTotal.Round(2)}})
		return
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT "+billSelect+" FROM adx_monthly_bills WHERE bill_month=? ORDER BY network_code", month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	items := []monthlyBill{}
	for rows.Next() {
		var item monthlyBill
		if err = rows.Scan(&item.ID, &item.Month, &item.GAMAccountID, &item.NetworkCode, &item.GAMAccountName, &item.SettlementAccount,
			&item.Currency, &item.SettlementDate, &item.FXRate, &item.FXDate, &item.Gross, &item.Upstream, &item.UpstreamPercent, &item.Revision); err != nil {
			rows.Close()
			a.billingError(w, err)
			return
		}
		item.Links = []billLink{}
		items = append(items, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		a.billingError(w, err)
		return
	}
	byID := make(map[int64]*monthlyBill, len(items))
	for i := range items {
		byID[items[i].ID] = &items[i]
	}
	if len(byID) > 0 {
		links, err := tx.QueryContext(ctx, `SELECT l.bill_id,l.domain,l.channel_id,l.channel_name,l.share_percent,l.gross,l.upstream,l.payout,l.payout_usd
			FROM adx_monthly_bill_links l JOIN adx_monthly_bills b ON b.id=l.bill_id WHERE b.bill_month=? ORDER BY l.bill_id,l.domain`, month)
		if err != nil {
			a.billingError(w, err)
			return
		}
		defer links.Close()
		for links.Next() {
			var id int64
			var item billLink
			if err = links.Scan(&id, &item.Domain, &item.ChannelID, &item.ChannelName, &item.SharePercent, &item.Gross, &item.Upstream, &item.Payout, &item.PayoutUSD); err != nil {
				a.billingError(w, err)
				return
			}
			bill := byID[id]
			bill.Links = append(bill.Links, item)
		}
		if err = links.Err(); err != nil {
			a.billingError(w, err)
			return
		}
	}
	for i := range items {
		items[i].convertTotals()
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items})
}

func (a *app) billingError(w http.ResponseWriter, err error) {
	serverError(w, fmt.Errorf("monthly billing: %w", err))
}

func (a *app) saveMonthlyBill(w http.ResponseWriter, r *http.Request) {

	var input billInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, 400, "invalid_bill_details")
		return
	}
	bill, err := calculateBill(input)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	ctx := r.Context()
	err = a.db.QueryRowContext(ctx, "SELECT network_code,name FROM soap_accounts WHERE id=?", bill.GAMAccountID).Scan(&bill.NetworkCode, &bill.GAMAccountName)
	if err == sql.ErrNoRows {
		writeError(w, 400, "bill_gam_account_unknown")
		return
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	catalog, err := a.billDomains(bill.NetworkCode, bill.Month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	allowedDomains := make(map[string]bool, len(catalog))
	for _, row := range catalog {
		allowedDomains[normalizedDomain(importString(row["domain"]))] = true
	}
	channelNames := map[int64]string{}
	for i := range bill.Links {
		link := &bill.Links[i]
		if !allowedDomains[link.Domain] {
			if r.Method != http.MethodPut || !a.exists("SELECT 1 FROM adx_monthly_bill_links WHERE bill_id=? AND domain=?", pathID(r), link.Domain) {
				writeError(w, 400, "invalid_bill_domain")
				return
			}
		}
		name, ok := channelNames[link.ChannelID]
		if !ok {
			err = a.db.QueryRowContext(ctx, "SELECT name FROM channels WHERE id=?", link.ChannelID).Scan(&name)
			if err == sql.ErrNoRows {
				writeError(w, 400, "bill_channel_unknown")
				return
			}
			if err != nil {
				a.billingError(w, err)
				return
			}
			channelNames[link.ChannelID] = name
		}
		link.ChannelName = name
	}
	id := pathID(r)
	actor := currentUser(r).Email
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer tx.Rollback()
	if r.Method == http.MethodPost {
		id, err = insertMonthlyBill(ctx, tx, bill, actor)
		if err != nil {
			a.billingError(w, err)
			return
		}
		if id == 0 {
			writeError(w, 409, "bill_already_exists")
			return
		}
		bill.Revision = 1
	} else {
		result, err := tx.ExecContext(ctx, `UPDATE adx_monthly_bills SET settlement_account=?,currency=?,settlement_date=?,fx_rate=?,gross=?,upstream=?,
			upstream_percent=?,updated_by=?,updated_at=CURRENT_TIMESTAMP,revision=revision+1 WHERE id=? AND bill_month=? AND gam_account_id=? AND revision=? AND fx_date=''`,
			bill.SettlementAccount, bill.Currency, bill.SettlementDate, bill.FXRate, bill.Gross, bill.Upstream, bill.UpstreamPercent, actor,
			id, bill.Month, bill.GAMAccountID, bill.Revision)
		if err != nil {
			a.billingError(w, err)
			return
		}
		count, err := result.RowsAffected()
		if err != nil {
			a.billingError(w, err)
			return
		}
		if count != 1 {
			writeError(w, 409, "bill_changed")
			return
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM adx_monthly_bill_links WHERE bill_id=?", id); err != nil {
			a.billingError(w, err)
			return
		}
		bill.Revision++
	}
	if err = insertMonthlyBillLinks(ctx, tx, id, bill.Links); err != nil {
		a.billingError(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		a.billingError(w, err)
		return
	}
	bill.ID = id
	a.audit(actor, "billing.monthly_bill_saved", "monthly_bill", id, marshalText(map[string]any{"month": bill.Month, "networkCode": bill.NetworkCode, "revision": bill.Revision}), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true, "item": bill})
}

func (a *app) billingLinkOptions(w http.ResponseWriter, r *http.Request) {
	account, err := firstMap(a.db, "SELECT network_code,rest_channel_id FROM soap_accounts WHERE id=?", pathID(r))
	if err == sql.ErrNoRows {
		writeError(w, 404, "bill_gam_account_unknown")
		return
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	network := importString(account["network_code"])
	date, err := time.Parse("2006-01", r.URL.Query().Get("month"))
	if err != nil {
		writeError(w, 400, "invalid_bill_month")
		return
	}
	end := date.AddDate(0, 1, -1).Format("2006-01-02")
	rows, err := a.billDomains(network, date.Format("2006-01"))
	if err != nil {
		a.billingError(w, err)
		return
	}
	rules, err := a.gamDomainChannelAssignments(end, pathID(r))
	if err != nil {
		a.billingError(w, err)
		return
	}
	fallback, err := a.gamChannelForDate(pathID(r), intMap(account, "rest_channel_id"), end)
	if err != nil {
		a.billingError(w, err)
		return
	}
	for _, row := range rows {
		resolved := channelForGamDomainDate(rules, end, importString(row["domain"]), fallback)
		if resolved > 0 {
			row["channelId"] = resolved
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": rows})
}

func (a *app) billDomains(network, month string) ([]map[string]any, error) {
	date, err := time.Parse("2006-01", month)
	if err != nil {
		return nil, err
	}
	prefix := "gam-rest:" + network
	return queryMaps(a.db, "SELECT domain FROM link_metadata WHERE network_code=? UNION SELECT cd.domain FROM channel_domains cd JOIN soap_accounts s ON s.id=cd.gam_account_id WHERE s.network_code=? UNION SELECT "+mappedDomainSQL("rf")+" domain FROM revenue_facts rf WHERE rf.report_date>=? AND rf.report_date<? AND rf.source_file>=? AND rf.source_file<? AND rf.domain<>'' ORDER BY domain", network, network, date.Format("2006-01-02"), date.AddDate(0, 1, 0).Format("2006-01-02"), prefix+":", prefix+";")
}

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
	"strconv"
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
	NetPayout    *decimal.Decimal `json:"netPayout,omitempty"`
	Ledger       *ledgerAmounts   `json:"ledger,omitempty"`
	Domain       string           `json:"domain"`
	ChannelID    int64            `json:"channelId"`
	ChannelName  string           `json:"channelName"`
	SharePercent decimal.Decimal  `json:"sharePercent"`
	Gross        decimal.Decimal  `json:"gross"`
	Upstream     decimal.Decimal  `json:"upstream"`
	Payout       decimal.Decimal  `json:"payout"`
	PayoutUSD    decimal.Decimal  `json:"payoutUsd"`
}

type monthlyBill struct {
	Cash          map[int64]cashRecord `json:"cash,omitempty"`
	Allocation    []settlementRow      `json:"allocation,omitempty"`
	AccountStatus string               `json:"accountStatus,omitempty"`

	HasSource         bool              `json:"hasSource"`
	Ledger            *ledgerAmounts    `json:"ledger,omitempty"`
	AfterDeduction    *afterDeduction   `json:"afterDeduction,omitempty"`
	PaymentStatement  *paymentStatement `json:"paymentStatement,omitempty"`
	GrossUSD          decimal.Decimal   `json:"grossUsd"`
	UpstreamUSD       decimal.Decimal   `json:"upstreamUsd"`
	RetainedUSD       decimal.Decimal   `json:"retainedUsd"`
	ID                int64             `json:"id"`
	Month             string            `json:"month"`
	GAMAccountID      int64             `json:"gamAccountId"`
	NetworkCode       string            `json:"networkCode"`
	GAMAccountName    string            `json:"gamAccountName"`
	SettlementAccount string            `json:"settlementAccount"`
	Currency          string            `json:"currency"`
	SettlementDate    string            `json:"settlementDate"`
	FXRate            decimal.Decimal   `json:"fxRate"`
	FXDate            string            `json:"fxDate,omitempty"`
	Gross             decimal.Decimal   `json:"gross"`
	Upstream          decimal.Decimal   `json:"upstream"`
	UpstreamPercent   decimal.Decimal   `json:"upstreamPercent"`
	Revision          int64             `json:"revision"`
	Links             []billLink        `json:"links"`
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
		w.Header().Set("Cache-Control", "no-store")
		workflow, exists, err := a.channelBillWorkflow(ctx, u.ChannelID.Int64, month)
		if err != nil {
			a.billingError(w, err)
			return
		}
		var published any
		if workflow != nil {
			if workflow.Status == billPendingDispatch || workflow.Amount == nil {
				published = map[string]any{"status": workflow.Status, "month": workflow.Month}
			} else {
				published = map[string]any{"status": workflow.Status, "month": workflow.Month, "amount": workflow.Amount, "amountUsd": workflow.AmountUSD, "invoiceFileName": workflow.InvoiceFileName, "proofFileName": workflow.ProofFileName, "paidAt": workflow.PaidAt, "dispatchedAt": workflow.DispatchedAt, "invoiceUploadedAt": workflow.InvoiceUploaded, "proofUploadedAt": workflow.ProofUploaded}
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "workflow": published, "hasBill": exists})
		return
	}
	if err := a.refreshBillMonth(ctx, month); err != nil {
		a.billingError(w, err)
		return
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT "+billSelect+",EXISTS(SELECT 1 FROM adx_bill_source_snapshots s WHERE s.bill_id=b.id) FROM adx_monthly_bills b WHERE bill_month=? ORDER BY network_code", month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	items := []monthlyBill{}
	for rows.Next() {
		var item monthlyBill
		if err = rows.Scan(&item.ID, &item.Month, &item.GAMAccountID, &item.NetworkCode, &item.GAMAccountName, &item.SettlementAccount,
			&item.Currency, &item.SettlementDate, &item.FXRate, &item.FXDate, &item.Gross, &item.Upstream, &item.UpstreamPercent, &item.Revision, &item.HasSource); err != nil {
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
			FROM adx_monthly_bill_links l JOIN adx_monthly_bills b ON b.id=l.bill_id WHERE b.bill_month=? ORDER BY l.bill_id,l.channel_id,l.domain`, month)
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
		if !items[i].FXRate.IsPositive() {
			a.billingError(w, errors.New("invalid_bill_fx_rate"))
			return
		}
		items[i].convertTotals()
		if err = readBillLedger(ctx, tx, &items[i]); err != nil {
			a.billingError(w, err)
			return
		}
	}
	stmts, err := tx.QueryContext(ctx, "SELECT network_code,currency,gross,early_deduction,monthly_deduction FROM adx_payment_statements WHERE bill_month=?", month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer stmts.Close()
	for stmts.Next() {
		var network, currency string
		var statement paymentStatement
		if err := stmts.Scan(&network, &currency, &statement.Gross, &statement.Early, &statement.Monthly); err != nil {
			a.billingError(w, err)
			return
		}
		for i := range items {
			if items[i].NetworkCode == network && items[i].Currency == currency {
				items[i].PaymentStatement = &statement
				items[i].AfterDeduction = items[i].afterDeduction(statement)
				items[i].allocateNetPayouts()
			}
		}
	}
	if err := stmts.Err(); err != nil {
		a.billingError(w, err)
		return
	}
	if err = readSettlementCash(ctx, tx, month, byID); err != nil {
		a.billingError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items})
}

type paymentStatement struct {
	Gross   string `json:"gross"`
	Early   string `json:"early"`
	Monthly string `json:"monthly"`
}

type afterDeduction struct {
	Upstream decimal.Decimal `json:"upstream"`
	Retained decimal.Decimal `json:"retained"`
	Channel  decimal.Decimal `json:"channel"`
}

func (bill monthlyBill) afterDeduction(statement paymentStatement) *afterDeduction {
	gross, err := decimal.NewFromString(statement.Gross)
	if err != nil || !gross.IsPositive() {
		return nil
	}
	deduction, err := decimal.NewFromString(statement.Monthly)
	if err != nil || deduction.IsNegative() || deduction.GreaterThan(gross) {
		return nil
	}
	net := gross.Sub(deduction)
	upstream := net.Mul(bill.UpstreamPercent).DivRound(billHundred, 2)
	channel := decimal.Zero
	if bill.Upstream.IsPositive() {
		for _, link := range bill.Links {
			channel = channel.Add(link.Payout)
		}
		channel = upstream.Mul(channel).DivRound(bill.Upstream, 2)
	} else if upstream.IsPositive() {
		return nil
	}
	return &afterDeduction{Upstream: upstream, Channel: channel, Retained: upstream.Sub(channel)}
}

// Same ordering and cumulative rounding as monthWorkflows.
func (bill *monthlyBill) allocateNetPayouts() {
	if bill.AfterDeduction == nil || !bill.Upstream.IsPositive() {
		return
	}
	var running, previous decimal.Decimal
	for i := range bill.Links {
		line := &bill.Links[i]
		running = running.Add(line.Payout)
		total := bill.AfterDeduction.Upstream.Mul(running).DivRound(bill.Upstream, 2)
		net := total.Sub(previous)
		line.NetPayout = &net
		previous = total
	}
}

func (a *app) savePaymentStatement(w http.ResponseWriter, r *http.Request) {
	var input paymentStatement
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&input); err != nil {
		writeError(w, 400, "invalid_payment_statement")
		return
	}
	gross, gerr := billDecimal(input.Gross, 2)
	early, eerr := billDecimal(input.Early, 2)
	monthly, merr := billDecimal(input.Monthly, 2)
	if gerr != nil || eerr != nil || merr != nil || gross.IsZero() || monthly.GreaterThan(gross) {
		writeError(w, 400, "invalid_payment_statement")
		return
	}
	var network, month, currency string
	err := a.db.QueryRowContext(r.Context(), "SELECT network_code,bill_month,currency FROM adx_monthly_bills WHERE id=?", pathID(r)).Scan(&network, &month, &currency)
	if err == sql.ErrNoRows {
		writeError(w, 404, "bill_not_found")
		return
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer tx.Rollback()
	if !a.editableBillMonth(w, r, tx, month) {
		return
	}
	_, err = tx.ExecContext(r.Context(), "INSERT INTO adx_payment_statements(network_code,bill_month,currency,gross,early_deduction,monthly_deduction) VALUES(?,?,?,?,?,?)"+onConflictUpdate("network_code,bill_month", "currency=excluded.currency,gross=excluded.gross,early_deduction=excluded.early_deduction,monthly_deduction=excluded.monthly_deduction"), network, month, currency, gross, early, monthly)
	if err != nil {
		a.billingError(w, err)
		return
	}
	if mysqlBackend {
		if _, err = tx.ExecContext(r.Context(), "UPDATE adx_storage_state SET revision=revision+1 WHERE id=2"); err != nil {
			a.billingError(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		a.billingError(w, err)
		return
	}
	a.audit(currentUser(r).Email, "billing.payment_statement", "bill", strconv.FormatInt(pathID(r), 10), marshalText(input), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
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
	if !a.editableBillMonth(w, r, tx, bill.Month) {
		return
	}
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
	return queryMaps(a.db, "SELECT m.domain FROM link_metadata m WHERE m.network_code=? AND m.notes NOT LIKE '"+deletedLinkMarker+"%' AND "+currentLinkSQL("m.network_code", "m.domain")+" UNION SELECT cd.domain FROM channel_domains cd JOIN soap_accounts s ON s.id=cd.gam_account_id WHERE s.network_code=? UNION SELECT "+mappedDomainSQL("rf")+" domain FROM revenue_facts rf WHERE rf.report_date>=? AND rf.report_date<? AND rf.source_file>=? AND rf.source_file<? AND rf.domain<>'' AND (rf.revenue<>0 OR "+currentLinkSQL(factNetworkSQL("rf"), "rf.domain")+") ORDER BY domain", network, network, date.Format("2006-01-02"), date.AddDate(0, 1, 0).Format("2006-01-02"), prefix+":", prefix+";")
}

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/shopspring/decimal"
	"net/http"
	"strings"
)

type cashRecord struct {
	Amount decimal.Decimal `json:"amount"`
	Memo   string          `json:"memo"`
}
type settlementRow struct {
	ChannelID  int64           `json:"channelId"`
	Name       string          `json:"name"`
	Gross      decimal.Decimal `json:"gross"`
	Deduction  decimal.Decimal `json:"deduction"`
	Net        decimal.Decimal `json:"net"`
	Upstream   decimal.Decimal `json:"upstream"`
	Share      decimal.Decimal `json:"share"`
	Due        decimal.Decimal `json:"due"`
	Unassigned bool            `json:"unassigned"`
}

// Derive allocations from the same ordered bill lines and cumulative cents
// used for dispatch. A residual without a payee is visible, never paid out.
func settlementRows(b *monthlyBill) []settlementRow {
	if b.AfterDeduction == nil || b.PaymentStatement == nil || !b.Gross.IsPositive() {
		return nil
	}
	gross, _ := decimal.NewFromString(b.PaymentStatement.Gross)
	loss, _ := decimal.NewFromString(b.PaymentStatement.Monthly)
	rows := []settlementRow{}
	index := map[int64]int{}
	for _, l := range b.Links {
		i, exists := index[l.ChannelID]
		if !exists {
			i = len(rows)
			index[l.ChannelID] = i
			rows = append(rows, settlementRow{ChannelID: l.ChannelID, Name: l.ChannelName})
		}
		r := &rows[i]
		r.Gross = r.Gross.Add(l.Gross)
		r.Upstream = r.Upstream.Add(l.Upstream)
		r.Share = r.Share.Add(l.Payout)
		if l.NetPayout != nil {
			r.Due = r.Due.Add(*l.NetPayout)
		}
	}
	var cumGross, cumUp, prevGross, prevLoss, prevUp decimal.Decimal
	for i := range rows {
		r := &rows[i]
		r.Share = billShare(r.Share, r.Upstream)
		cumGross = cumGross.Add(r.Gross)
		cumUp = cumUp.Add(r.Upstream)
		g := gross.Mul(cumGross).DivRound(b.Gross, 2)
		d := loss.Mul(cumGross).DivRound(b.Gross, 2)
		up := decimal.Zero
		if b.Upstream.IsPositive() {
			up = b.AfterDeduction.Upstream.Mul(cumUp).DivRound(b.Upstream, 2)
		}
		r.Gross = g.Sub(prevGross)
		r.Deduction = d.Sub(prevLoss)
		r.Net = r.Gross.Sub(r.Deduction)
		r.Upstream = up.Sub(prevUp)
		prevGross, prevLoss, prevUp = g, d, up
	}
	if !gross.Equal(prevGross) || !loss.Equal(prevLoss) || !b.AfterDeduction.Upstream.Equal(prevUp) {
		g, d := gross.Sub(prevGross), loss.Sub(prevLoss)
		rows = append(rows, settlementRow{Name: "未分配 / 舍入差额", Unassigned: true, Gross: g, Deduction: d, Net: g.Sub(d), Upstream: b.AfterDeduction.Upstream.Sub(prevUp)})
	}
	return rows
}

func readSettlementCash(ctx context.Context, tx *sql.Tx, month string, bills map[int64]*monthlyBill) error {
	if len(bills) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT b.id,COALESCE(s.status,'removed'),c.channel_id,c.amount,COALESCE(c.memo,'')
 FROM adx_monthly_bills b LEFT JOIN soap_accounts s ON s.id=b.gam_account_id
 LEFT JOIN adx_bill_cash c ON c.bill_id=b.id WHERE b.bill_month=?`, month)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var status, memo string
		var channel sql.NullInt64
		var amount decimal.NullDecimal
		if err = rows.Scan(&id, &status, &channel, &amount, &memo); err != nil {
			return err
		}
		b := bills[id]
		if b == nil {
			continue
		}
		b.AccountStatus = status
		if channel.Valid && amount.Valid {
			if b.Cash == nil {
				b.Cash = map[int64]cashRecord{}
			}
			b.Cash[channel.Int64] = cashRecord{amount.Decimal, memo}
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, b := range bills {
		b.Allocation = settlementRows(b)
	}
	return nil
}

// A separate operational register. Zero channel ID means Google receipt
// in bill currency. Per-channel entries are cumulative paid amounts in USD.
func (a *app) saveBillCash(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Month, Amount, Memo string
		ChannelID           int64
	}
	id := pathID(r)
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || id < 1 || !validBillMonth(in.Month) || in.ChannelID < 0 || len([]rune(strings.TrimSpace(in.Memo))) < 1 || len([]rune(in.Memo)) > 240 {
		writeError(w, 400, "invalid_cash_record")
		return
	}
	value, err := billDecimal(in.Amount, 2)
	if err != nil || value.IsNegative() {
		writeError(w, 400, "invalid_cash_amount")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer tx.Rollback()
	var found int64
	err = tx.QueryRowContext(r.Context(), `SELECT b.id FROM adx_monthly_bills b WHERE b.id=? AND b.bill_month=? AND (?=0 OR EXISTS(SELECT 1 FROM adx_monthly_bill_links l WHERE l.bill_id=b.id AND l.channel_id=?))`+dbSQL("", " FOR UPDATE"), id, in.Month, in.ChannelID, in.ChannelID).Scan(&found)
	if err == sql.ErrNoRows {
		writeError(w, 404, "missing_bill_line")
		return
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	actor := currentUser(r).Email
	_, err = tx.ExecContext(r.Context(), "INSERT INTO adx_bill_cash(bill_id,channel_id,amount,memo,updated_by) VALUES(?,?,?,?,?)"+onConflictUpdate("bill_id,channel_id", "amount=excluded.amount,memo=excluded.memo,updated_by=excluded.updated_by,updated_at=CURRENT_TIMESTAMP"), id, in.ChannelID, value, in.Memo, actor)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	a.audit(actor, "billing.cash", "bill", id, marshalText(in), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}

package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/shopspring/decimal"
)

// Read the stored bill allocation. Historical bills belong to the channel
// recorded on each line, even if the website is later reassigned.
func (a *app) publicChannelBills(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	channel, ok := a.channelAPIIdentity(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	channelID := intMap(channel, "id")
	if q.Has("channel_id") || q.Has("channelId") {
		channelAPIError(w, http.StatusForbidden, "channel_scope_forbidden")
		return
	}
	month := q.Get("month")
	if _, err := time.Parse("2006-01", month); err != nil {
		channelAPIError(w, http.StatusBadRequest, "invalid_bill_month")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	data, totals, err := a.channelBillPayouts(ctx, channelID, month)
	if err != nil {
		if ctx.Err() != nil {
			channelAPIError(w, http.StatusGatewayTimeout, "bill_query_timeout")
			return
		}
		log.Printf("channel_api_bills_failed: %v", err)
		channelAPIError(w, http.StatusServiceUnavailable, "bills_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code": 0, "msg": "ok", "data": data, "summary": totals,
		"meta": map[string]any{"month": month, "total": len(data), "revenue_basis": "monthly_bill"},
	})
}

type channelBillPayout struct {
	BillID    int64           `json:"-"`
	Currency  string          `json:"currency"`
	FXDate    string          `json:"fx_date,omitempty"`
	FXRate    decimal.Decimal `json:"fx_rate"`
	Domain    string          `json:"domain"`
	Payout    decimal.Decimal `json:"payout"`
	PayoutUSD decimal.Decimal `json:"payout_usd"`
}

type channelBillPayoutTotals struct {
	ByCurrency map[string]decimal.Decimal `json:"by_currency"`
	PayoutUSD  decimal.Decimal            `json:"payout_usd"`
}

func (a *app) channelBillPayouts(ctx context.Context, channelID int64, month string) ([]channelBillPayout, channelBillPayoutTotals, error) {
	items := []channelBillPayout{}
	totals := channelBillPayoutTotals{ByCurrency: map[string]decimal.Decimal{}, PayoutUSD: decimal.Zero}
	const query = `SELECT b.id,b.currency,b.fx_date,b.fx_rate,l.domain,l.payout,l.payout_usd
		FROM adx_monthly_bill_links l JOIN adx_monthly_bills b ON b.id=l.bill_id
		WHERE l.channel_id=? AND b.bill_month=? ORDER BY l.domain,b.id`
	rows, err := a.db.QueryContext(ctx, query, channelID, month)
	if err != nil {
		return nil, totals, err
	}
	defer rows.Close()
	for rows.Next() {
		var item channelBillPayout
		if err := rows.Scan(&item.BillID, &item.Currency, &item.FXDate, &item.FXRate, &item.Domain, &item.Payout, &item.PayoutUSD); err != nil {
			return nil, totals, err
		}
		items = append(items, item)
		totals.ByCurrency[item.Currency] = totals.ByCurrency[item.Currency].Add(item.Payout)
		totals.PayoutUSD = totals.PayoutUSD.Add(item.PayoutUSD)
	}
	return items, totals, rows.Err()
}

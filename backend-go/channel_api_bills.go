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
	workflow, _, err := a.channelBillWorkflow(ctx, channelID, month)
	if err != nil {
		if ctx.Err() != nil {
			channelAPIError(w, http.StatusGatewayTimeout, "bill_query_timeout")
			return
		}
		log.Printf("channel_api_bills_failed: %v", err)
		channelAPIError(w, http.StatusServiceUnavailable, "bills_unavailable")
		return
	}
	type publishedBill struct {
		billAmount
		AmountUSD *decimal.Decimal `json:"amountUsd,omitempty"`
		Status    string           `json:"status"`
	}
	data := []publishedBill{}
	if workflow != nil && workflow.Amount != nil {
		data = append(data, publishedBill{billAmount: *workflow.Amount, AmountUSD: workflow.AmountUSD, Status: workflow.Status})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code": 0, "msg": "ok", "data": data,
		"meta": map[string]any{"month": month, "total": len(data), "revenue_basis": "monthly_bill"},
	})
}

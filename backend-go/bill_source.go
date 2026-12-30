package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

type sourceSite struct {
	Domain  string          `json:"domain"`
	Revenue decimal.Decimal `json:"revenue"`
}

// Read the original non-zero monthly GAM rows, including sites without a
// settlement owner. Later corrections and share rules belong to the bill only.
func (a *app) monthlySource(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	month := r.URL.Query().Get("month")
	if _, err := time.Parse("2006-01", month); err != nil || pathID(r) == 0 {
		writeError(w, 400, "invalid_bill_month")
		return
	}
	var network string
	var raw []byte
	err := a.db.QueryRowContext(r.Context(), `SELECT b.network_code,s.facts FROM adx_monthly_bills b
 JOIN adx_bill_source_snapshots s ON s.bill_id=b.id WHERE b.id=? AND b.bill_month=?`, pathID(r), month).Scan(&network, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "bill_source_unavailable")
		return
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	var facts []billFactSnapshot
	if err = json.Unmarshal(raw, &facts); err != nil || facts == nil {
		a.billingError(w, errors.New("invalid_bill_snapshot"))
		return
	}
	amounts := map[string]decimal.Decimal{}
	var total decimal.Decimal
	for _, f := range facts {
		if _, err := time.Parse(time.DateOnly, f.Date); err != nil || f.Date[:7] != month {
			a.billingError(w, errors.New("invalid_bill_snapshot_date"))
			return
		}
		amounts[f.Domain] = amounts[f.Domain].Add(f.USD)
		total = total.Add(f.USD)
	}
	items := make([]sourceSite, 0, len(amounts))
	for domain, value := range amounts {
		items = append(items, sourceSite{domain, value})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Revenue.Equal(items[j].Revenue) {
			return items[i].Domain < items[j].Domain
		}
		return items[i].Revenue.GreaterThan(items[j].Revenue)
	})
	writeJSON(w, 200, map[string]any{"ok": true, "month": month, "networkCode": network, "totalUsd": total, "items": items})
}

package main

import (
	"context"
	"github.com/shopspring/decimal"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewStatementAllocation(t *testing.T) {
	d := decimal.NewFromInt
	b := monthlyBill{Month: "2026-12", FXRate: d(100)}
	populateMonthlyBill(&b, monthlyBillAmounts{gross: d(1000), upstream: d(850)}, map[monthlyBillOwner]monthlyBillAmounts{{channelID: 1, name: "A", domain: "a.test"}: {gross: d(1000), upstream: d(850), payout: d(595)}})
	b.PaymentStatement = &paymentStatement{Gross: "100000", Monthly: "10000"}
	b.AfterDeduction = b.afterDeduction(*b.PaymentStatement)
	b.allocateNetPayouts()
	rows := settlementRows(&b)
	if len(rows) != 1 || rows[0].Share.String() != "70" || rows[0].Due.String() != "53496.45" || rows[0].Upstream.String() != "76423.5" || !rows[0].Due.Equal(b.AfterDeduction.Channel) {
		t.Fatal(rows)
	}
}
func TestBillCashRegister(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO adx_monthly_bills(id,bill_month,gam_account_id,network_code,gam_account_name,settlement_account,currency,settlement_date,fx_rate,gross,upstream,upstream_percent,updated_by) VALUES(1,'2026-12',1,'123','x','x','IDR','2026-12-31','15000','150000','127500','85','test')"); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"0", "300.24"} {
		r := httptest.NewRequest("PUT", "/api/admin/billing/1/cash", strings.NewReader(`{"month":"2026-12","channelId":0,"memo":"verified","amount":"`+value+`"}`))
		r.SetPathValue("id", "1")
		w := httptest.NewRecorder()
		a.saveBillCash(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user{Role: "admin", Email: "test"})))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	b := &monthlyBill{}
	if err = readSettlementCash(context.Background(), tx, "2026-12", map[int64]*monthlyBill{1: b}); err != nil || b.Cash[0].Amount.String() != "300.24" {
		t.Fatal(err, b.Cash)
	}
}

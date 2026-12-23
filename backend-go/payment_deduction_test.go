package main

import (
	"github.com/shopspring/decimal"
	"testing"
)

func TestStatementAllocationUsesNetAndBalances(t *testing.T) {
	d := decimal.RequireFromString
	bill := monthlyBill{UpstreamPercent: d("85"), Upstream: d("85"), Links: []billLink{{Payout: d("50")}, {Payout: d("20")}}}
	got := bill.afterDeduction(paymentStatement{Gross: "201156843", Early: "537853", Monthly: "23768345"})
	if got == nil || !got.Upstream.Equal(d("150780223.30")) || !got.Channel.Equal(d("124171948.60")) || !got.Channel.Add(got.Retained).Equal(got.Upstream) {
		t.Fatalf("allocation: %+v", got)
	}
}

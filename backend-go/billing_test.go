package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMonthlyBillFigures(t *testing.T) {
	for _, tc := range []struct{ gross, upstream, share, payout, retained string }{
		{"56186121", "47710444.65", "70", "1815.76", "778.19"},
		{"436224915", "370420386.60", "90", "18125.28", "2013.92"},
	} {
		in := billInput{Month: "2026-10", GAMAccountID: 1, SettlementAccount: "Test", Currency: "IDR", SettlementDate: "2026-11-20", FXRate: "18393", Gross: tc.gross, Upstream: tc.upstream, Links: []billLinkInput{{"one.example.com", 1, tc.share, tc.gross}}}
		bill, err := calculateBill(in)
		if err != nil || bill.Links[0].PayoutUSD.StringFixed(2) != tc.payout || bill.RetainedUSD.StringFixed(2) != tc.retained {
			t.Fatalf("unexpected calculation: %+v %v", bill, err)
		}
	}
}

func TestMonthlyBillingOwnershipAndRevision(t *testing.T) {
	a := testApp(t)
	for _, stmt := range []string{
		"INSERT INTO channels(id,name,email,share_percent,api_secret_hash) VALUES(7,'A','a@example.test',70,NULL),(8,'B','b@example.test',90,'" + sha256Hex("bill-key") + "')",
		"INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,status,created_by) VALUES(1,'One','123456','cipher','active','test')",
		"INSERT INTO link_metadata(network_code,domain,updated_by) VALUES('123456','one.example.com','test'),('123456','two.example.com','test')",
	} {
		if _, err := a.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	admin := user{Role: "admin", Email: "billing@example.test"}
	channel := user{Role: "channel", ChannelID: sql.NullInt64{Int64: 8, Valid: true}}
	in := billInput{Month: "2026-10", GAMAccountID: 1, SettlementAccount: "Test", Currency: "USD", SettlementDate: "2026-11-20", FXRate: "1", Gross: "100", Upstream: "85", Links: []billLinkInput{{"one.example.com", 7, "70", "60"}, {"two.example.com", 8, "90", "40"}}}
	call := func(method string, u user, want int) string {
		t.Helper()
		payload, _ := json.Marshal(in)
		req := httptest.NewRequest(method, "/api/admin/billing?month=2026-10", bytes.NewReader(payload))
		req.SetPathValue("id", "1")
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, u))
		w := httptest.NewRecorder()
		if method == http.MethodGet {
			a.listMonthlyBills(w, req)
		} else {
			a.saveMonthlyBill(w, req)
		}
		if w.Code != want {
			t.Fatalf("%s got %d: %s", method, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call("POST", admin, 200)
	call("POST", admin, 409)
	checkLine := func(body, list, rateKey, usdKey string, fields int) {
		t.Helper()
		var result map[string]json.RawMessage
		var rows []map[string]any
		if json.Unmarshal([]byte(body), &result) != nil || json.Unmarshal(result[list], &rows) != nil || len(rows) != 1 {
			t.Fatal(body)
		}
		row := rows[0]
		if len(row) != fields || row["domain"] != "two.example.com" || row["currency"] != "USD" || row[rateKey] != "1" || row["payout"] != "30.6" || row[usdKey] != "30.6" {
			t.Fatal(body)
		}
	}
	channelBody := call("GET", channel, 200)
	checkLine(channelBody, "items", "fxRate", "payoutUsd", 6)
	if !strings.Contains(channelBody, `"byCurrency":{"USD":"30.6"}`) {
		t.Fatal(channelBody)
	}
	public := func(query, key string, status int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/public/channel/bills?"+query, nil)
		req.Host = "adxpub.geekforest.ai"
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("bill API got %d: %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	publicBody := public("month=2026-10", "bill-key", 200)
	checkLine(publicBody, "data", "fx_rate", "payout_usd", 5)
	if !strings.Contains(publicBody, `"by_currency":{"USD":"30.6"}`) {
		t.Fatal(publicBody)
	}
	if body := public("month=2026-09", "bill-key", 200); !strings.Contains(body, `"data":[]`) {
		t.Fatal(body)
	}
	public("month=2026-10&channel_id=7", "bill-key", 403)
	public("month=2026-10", "missing", 401)
	public("month=2026-99", "bill-key", 400)
	if body := call("GET", admin, 200); !strings.Contains(body, `"retainedUsd":"18.7"`) || !strings.Contains(body, `"settlementDate":"2026-11-20"`) {
		t.Fatal(body)
	}
	in.Revision = 1
	in.Links[1].Gross = "39.99"
	call("PUT", admin, 400)
	in.Links[1].Gross = "40"
	in.Links[1].SharePercent = "75"
	call("PUT", admin, 200)
	call("PUT", admin, 409)
	if body := call("GET", channel, 200); !strings.Contains(body, `"payout":"25.5"`) {
		t.Fatal(body)
	}
	if body := public("month=2026-10", "bill-key", 200); !strings.Contains(body, `"payout_usd":"25.5"`) {
		t.Fatal(body)
	}
}

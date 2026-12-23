package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestChannelPayoutUsdUsesTheLockedBillRate(t *testing.T) {
	idrAmount := decimal.RequireFromString("1407141")
	usdAmount, err := channelPayoutUsd("IDR", idrAmount, decimal.RequireFromString("999"), "18394")
	if err != nil || usdAmount.Round(2).StringFixed(2) != "76.50" {
		t.Fatalf("IDR amount did not use its bill FX rate: %s %v", usdAmount, err)
	}
	usdAmount, err = channelPayoutUsd("USD", decimal.RequireFromString("25.5"), decimal.Zero, "")
	if err != nil || usdAmount.StringFixed(2) != "25.50" {
		t.Fatalf("USD amount changed: %s %v", usdAmount, err)
	}
	if _, err = channelPayoutUsd("IDR", idrAmount, decimal.Zero, ""); err == nil {
		t.Fatal("IDR payout without a stored rate was issued without an equivalent")
	}
	usdAmount, err = channelPayoutUsd("IDR", idrAmount, decimal.RequireFromString("76.5"), "")
	if err != nil || usdAmount.StringFixed(2) != "76.50" {
		t.Fatalf("legacy stored USD equivalent was not preserved: %s %v", usdAmount, err)
	}
}

func TestMonthlyBillDispatchInvoicePaymentAndPrivateDocuments(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent,status,api_secret_hash) VALUES(1,'Alpha','alpha@example.test',70,'active',?),(2,'Beta','beta@example.test',80,'active',NULL)",
		"INSERT INTO adx_monthly_bills(id,bill_month,gam_account_id,network_code,gam_account_name,settlement_account,currency,settlement_date,fx_rate,fx_date,gross,upstream,upstream_percent,revision,updated_by) VALUES(1,'2026-10',1,'123456','GAM','GAM','IDR','2026-10-31','18394','2026-10-30','1839400','1563490','85',1,'test')",
		"INSERT INTO adx_monthly_bill_links(bill_id,domain,channel_id,channel_name,share_percent,gross,upstream,payout,payout_usd) VALUES(1,'alpha.example.test',1,'Alpha','90','1839400','1563490','1407141','76.5')",
	} {
		var err error
		if strings.Contains(statement, "INSERT INTO channels") {
			_, err = a.db.Exec(statement, sha256Hex("alpha-api-key"))
		} else {
			_, err = a.db.Exec(statement)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.db.Exec(`INSERT INTO users(id,email,name,password_hash,role,channel_id,status)
		VALUES(101,'alpha-login@example.test','Alpha','fixture','channel',1,'active'),
		(102,'beta-login@example.test','Beta','fixture','channel',2,'active'),
		(103,'billing-admin@example.test','Admin','fixture','admin',NULL,'active')`); err != nil {
		t.Fatal(err)
	}
	const admin, alpha, beta = "bill-admin-test", "bill-alpha-test", "bill-beta-test"
	for token, id := range map[string]int{admin: 103, alpha: 101, beta: 102} {
		if _, err := a.db.Exec("INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,datetime('now','+1 hour'))", sha256Hex(token), id); err != nil {
			t.Fatal(err)
		}
	}
	router := a.routes()
	call := func(method, path, token string, body []byte, contentType string) *httptest.ResponseRecorder {
		t.Helper()
		host := a.publisherHost
		if token == admin {
			host = a.adminHost
		}
		req := httptest.NewRequest(method, "https://"+host+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	adminList := call(http.MethodGet, "/api/admin/billing/channels?month=2026-10", admin, nil, "")
	if adminList.Code != http.StatusOK || !strings.Contains(adminList.Body.String(), `"status":"pending_dispatch"`) {
		t.Fatalf("initial admin list: %d %s", adminList.Code, adminList.Body.String())
	}
	channelBeforeDispatch := call(http.MethodGet, "/api/channel/billing?month=2026-10", alpha, nil, "")
	if channelBeforeDispatch.Code != http.StatusOK || strings.Contains(channelBeforeDispatch.Body.String(), `"amount"`) ||
		!strings.Contains(channelBeforeDispatch.Body.String(), `"status":"pending_dispatch"`) {
		t.Fatalf("channel saw an undelivered bill: %d %s", channelBeforeDispatch.Code, channelBeforeDispatch.Body.String())
	}
	if missing := call(http.MethodPost, "/api/admin/billing/channels/1/dispatch?month=2026-10", admin, nil, ""); missing.Code != 409 || !strings.Contains(missing.Body.String(), "bill_statement_required") {
		t.Fatal(missing.Body.String())
	}
	if _, err := a.db.Exec("INSERT INTO adx_payment_statements VALUES('123456','2026-10','IDR',2000000,500,160600)"); err != nil {
		t.Fatal(err)
	}
	preview := call(http.MethodGet, "/api/admin/billing/channels?month=2026-10", admin, nil, "")
	if !strings.Contains(preview.Body.String(), `"value":"1407141"`) {
		t.Fatal(preview.Body.String())
	}
	dispatch := call(http.MethodPost, "/api/admin/billing/channels/1/dispatch?month=2026-10", admin, nil, "")
	if dispatch.Code != http.StatusOK {
		t.Fatalf("dispatch: %d %s", dispatch.Code, dispatch.Body.String())
	}
	if duplicate := call(http.MethodPost, "/api/admin/billing/channels/1/dispatch?month=2026-10", admin, nil, ""); duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate dispatch: %d %s", duplicate.Code, duplicate.Body.String())
	}
	channelAfterDispatch := call(http.MethodGet, "/api/channel/billing?month=2026-10", alpha, nil, "")
	if channelAfterDispatch.Code != http.StatusOK || !strings.Contains(channelAfterDispatch.Body.String(), `"status":"pending_invoice"`) ||
		!strings.Contains(channelAfterDispatch.Body.String(), `"currency":"IDR"`) ||
		!strings.Contains(channelAfterDispatch.Body.String(), `"value":"1407141"`) ||
		!strings.Contains(channelAfterDispatch.Body.String(), `"amountUsd":"76.5"`) ||
		strings.Contains(channelAfterDispatch.Body.String(), "alpha.example.test") {
		t.Fatalf("channel bill after dispatch: %d %s", channelAfterDispatch.Code, channelAfterDispatch.Body.String())
	}
	if dispatchedAdmin := call(http.MethodGet, "/api/admin/billing/channels?month=2026-10", admin, nil, ""); !strings.Contains(dispatchedAdmin.Body.String(), `"amountUsd":"76.5"`) {
		t.Fatalf("admin workflow omitted the USD snapshot: %s", dispatchedAdmin.Body.String())
	}
	publicRequest := httptest.NewRequest(http.MethodGet, "https://"+a.publisherHost+"/api/public/channel/bills?month=2026-10", nil)
	publicRequest.Header.Set("Authorization", "Bearer alpha-api-key")
	publicResponse := httptest.NewRecorder()
	router.ServeHTTP(publicResponse, publicRequest)
	if publicResponse.Code != http.StatusOK || !strings.Contains(publicResponse.Body.String(), `"amountUsd":"76.5"`) ||
		strings.Contains(publicResponse.Body.String(), "alpha.example.test") {
		t.Fatalf("channel API omitted the private bill's USD equivalent: %d %s", publicResponse.Code, publicResponse.Body.String())
	}
	otherChannel := call(http.MethodGet, "/api/channel/billing?month=2026-10", beta, nil, "")
	if otherChannel.Code != http.StatusOK || !strings.Contains(otherChannel.Body.String(), `"hasBill":false`) || strings.Contains(otherChannel.Body.String(), "alpha.example.test") {
		t.Fatalf("other channel saw bill: %d %s", otherChannel.Code, otherChannel.Body.String())
	}
	makeUpload := func(name string, content []byte) ([]byte, string) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err = writer.Close(); err != nil {
			t.Fatal(err)
		}
		return body.Bytes(), writer.FormDataContentType()
	}
	invoicePath := "/api/admin/billing/channels/1/invoices"
	checkInvoices := func(path, status string) {
		t.Helper()
		got := call(http.MethodGet, path, admin, nil, "")
		var list struct{ Items []map[string]any }
		if got.Code != http.StatusOK || got.Header().Get("Cache-Control") != "private, no-store" ||
			json.Unmarshal(got.Body.Bytes(), &list) != nil || list.Items == nil {
			t.Fatalf("mail invoice list: %d %s", got.Code, got.Body.String())
		}
		if status == "" {
			if len(list.Items) != 0 {
				t.Fatal("unexpected invoice")
			}
			return
		}
		if len(list.Items) != 1 {
			t.Fatalf("unexpected invoice count: %d", len(list.Items))
		}
		item := list.Items[0]
		if len(item) != 4 || item["month"] != "2026-10" || item["status"] != status ||
			item["fileName"] != "alpha-invoice.pdf" || item["uploadedAt"] == nil {
			t.Fatalf("unexpected invoice: %v", item)
		}
	}
	checkInvoices(invoicePath, "")
	pdf := []byte("%PDF-1.4\nfixture\n%%EOF")
	body, contentType := makeUpload("alpha-invoice.pdf", pdf)
	if previewUpload := call(http.MethodPost, "/api/admin/channel-preview/101/api/channel/billing/2026-10/invoice", admin, body, contentType); previewUpload.Code != http.StatusNotFound {
		t.Fatalf("preview accepted an upload: %d %s", previewUpload.Code, previewUpload.Body.String())
	}
	if earlyPayment := call(http.MethodPost, "/api/admin/billing/channels/1/paid?month=2026-10", admin, nil, ""); earlyPayment.Code != http.StatusConflict {
		t.Fatalf("bill could be paid before invoice upload: %d %s", earlyPayment.Code, earlyPayment.Body.String())
	}
	invoice := call(http.MethodPost, "/api/channel/billing/2026-10/invoice", alpha, body, contentType)
	if invoice.Code != http.StatusOK || !strings.Contains(invoice.Body.String(), `"status":"pending_payment"`) {
		t.Fatalf("invoice upload: %d %s", invoice.Code, invoice.Body.String())
	}
	checkInvoices(invoicePath, billPendingPayment)
	checkInvoices("/api/admin/billing/channels/2/invoices", "")
	if got := call(http.MethodGet, invoicePath, alpha, nil, ""); got.Code != http.StatusForbidden {
		t.Fatal("channel accessed administration invoice list")
	}
	if _, err := a.db.Exec("UPDATE users SET sidebar_permissions=? WHERE id=103", `["channels"]`); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{invoicePath, "/api/admin/billing/channels/1/files/invoice?month=2026-10"} {
		if got := call(http.MethodGet, path, admin, nil, ""); got.Code != http.StatusForbidden {
			t.Fatal("channel manager without billing permission accessed invoice")
		}
	}
	if _, err := a.db.Exec("UPDATE users SET sidebar_permissions=NULL WHERE id=103"); err != nil {
		t.Fatal(err)
	}
	replacement, replacementType := makeUpload("replacement.pdf", []byte("%PDF-1.4\nreplacement\n%%EOF"))
	if again := call(http.MethodPost, "/api/channel/billing/2026-10/invoice", alpha, replacement, replacementType); again.Code != http.StatusConflict {
		t.Fatalf("submitted invoice could be overwritten: %d", again.Code)
	}
	if wrongInvoice := call(http.MethodPost, "/api/channel/billing/2026-10/invoice", beta, body, contentType); wrongInvoice.Code != http.StatusConflict {
		t.Fatalf("unassigned channel uploaded invoice: %d %s", wrongInvoice.Code, wrongInvoice.Body.String())
	}
	if crossRole := call(http.MethodPost, "/api/admin/billing/channels/1/paid?month=2026-10", alpha, nil, ""); crossRole.Code != http.StatusForbidden {
		t.Fatalf("publisher could mark bill paid: %d %s", crossRole.Code, crossRole.Body.String())
	}
	waitingPayment := call(http.MethodGet, "/api/channel/billing?month=2026-10", alpha, nil, "")
	if waitingPayment.Code != http.StatusOK || !strings.Contains(waitingPayment.Body.String(), `"status":"pending_payment"`) {
		t.Fatalf("publisher status after uploading invoice: %d %s", waitingPayment.Code, waitingPayment.Body.String())
	}
	if paid := call(http.MethodPost, "/api/admin/billing/channels/1/paid?month=2026-10", admin, nil, ""); paid.Code != http.StatusOK {
		t.Fatalf("mark paid: %d %s", paid.Code, paid.Body.String())
	}
	checkInvoices(invoicePath, billPaid)
	proofBody, proofType := makeUpload("payment-proof.pdf", pdf)
	proof := call(http.MethodPost, "/api/admin/billing/channels/1/proof?month=2026-10", admin, proofBody, proofType)
	if proof.Code != http.StatusOK {
		t.Fatalf("proof upload: %d %s", proof.Code, proof.Body.String())
	}
	readDocument := func(token, kind string) *httptest.ResponseRecorder {
		path := "/api/channel/billing/2026-10/files/" + kind
		if token == admin {
			path = "/api/admin/billing/channels/1/files/" + kind + "?month=2026-10"
		}
		return call(http.MethodGet, path, token, nil, "")
	}
	for _, kind := range []string{"invoice", "proof"} {
		got := readDocument(alpha, kind)
		if got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), pdf) || got.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("channel %s download: %d %s", kind, got.Code, got.Body.String())
		}
		if hidden := readDocument(beta, kind); hidden.Code != http.StatusNotFound {
			t.Fatalf("cross-channel %s access: %d %s", kind, hidden.Code, hidden.Body.String())
		}
		if adminCopy := readDocument(admin, kind); adminCopy.Code != http.StatusOK || !bytes.Equal(adminCopy.Body.Bytes(), pdf) {
			t.Fatalf("admin %s access: %d %s", kind, adminCopy.Code, adminCopy.Body.String())
		}
	}
	previewProof := call(http.MethodGet, "/api/admin/channel-preview/101/api/channel/billing/2026-10/files/proof", admin, nil, "")
	if previewProof.Code != http.StatusOK || !bytes.Equal(previewProof.Body.Bytes(), pdf) {
		t.Fatalf("preview proof download: %d %s", previewProof.Code, previewProof.Body.String())
	}
	finalList := call(http.MethodGet, "/api/admin/billing/channels?month=2026-10", admin, nil, "")
	var result struct {
		Items []billWorkflow `json:"items"`
	}
	if err := json.Unmarshal(finalList.Body.Bytes(), &result); err != nil || len(result.Items) != 1 || result.Items[0].Status != billPaid ||
		result.Items[0].Amount == nil || result.Items[0].Amount.Currency != "IDR" ||
		result.Items[0].AmountUSD == nil || result.Items[0].AmountUSD.String() != "76.5" ||
		result.Items[0].InvoiceFileName != "alpha-invoice.pdf" || result.Items[0].ProofFileName != "payment-proof.pdf" {
		t.Fatalf("final workflow state: %s error=%v", finalList.Body.String(), err)
	}
	if _, err := a.db.Exec("UPDATE adx_monthly_bill_links SET payout='9999999',payout_usd='999' WHERE bill_id=1"); err != nil {
		t.Fatal(err)
	}
	afterSourceChange := call(http.MethodGet, "/api/channel/billing?month=2026-10", alpha, nil, "")
	if !strings.Contains(afterSourceChange.Body.String(), `"value":"1407141"`) ||
		!strings.Contains(afterSourceChange.Body.String(), `"amountUsd":"76.5"`) {
		t.Fatalf("issued amount changed: %s", afterSourceChange.Body.String())
	}
}

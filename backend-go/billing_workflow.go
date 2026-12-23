package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	billPendingDispatch = "pending_dispatch"
	billPendingInvoice  = "pending_invoice"
	billPendingPayment  = "pending_payment"
	billPaid            = "paid"
	billUploadLimit     = 8 << 20
)

type billWorkflow struct {
	singleRate       decimal.Decimal
	rateSeen         bool
	AdjustmentUSD    decimal.Decimal            `json:"adjustmentUsd"`
	MissingStatement bool                       `json:"missingStatement,omitempty"`
	Amount           *billAmount                `json:"amount,omitempty"`
	CanDispatch      bool                       `json:"canDispatch,omitempty"`
	ChannelID        int64                      `json:"channelId"`
	ChannelName      string                     `json:"channelName"`
	Month            string                     `json:"month"`
	Status           string                     `json:"status"`
	DomainCount      int                        `json:"domainCount,omitempty"`
	AmountUSD        *decimal.Decimal           `json:"amountUsd,omitempty"`
	ByCurrency       map[string]decimal.Decimal `json:"byCurrency,omitempty"`
	PayoutUSD        decimal.Decimal            `json:"payoutUsd,omitempty"`
	DispatchedBy     string                     `json:"dispatchedBy,omitempty"`
	DispatchedAt     string                     `json:"dispatchedAt,omitempty"`
	InvoiceFileName  string                     `json:"invoiceFileName,omitempty"`
	InvoiceUploaded  string                     `json:"invoiceUploadedAt,omitempty"`
	PaidBy           string                     `json:"paidBy,omitempty"`
	PaidAt           string                     `json:"paidAt,omitempty"`
	ProofFileName    string                     `json:"proofFileName,omitempty"`
	ProofUploaded    string                     `json:"proofUploadedAt,omitempty"`
	domains          map[string]struct{}
}

type billAmount struct {
	Currency string          `json:"currency"`
	Value    decimal.Decimal `json:"value"`
}

func (w billWorkflow) combinedAmount() billAmount {
	for currency, amount := range w.ByCurrency {
		if len(w.ByCurrency) == 1 {
			return billAmount{Currency: currency, Value: amount.Round(2)}
		}
	}
	return billAmount{Currency: "USD", Value: w.PayoutUSD.Round(2)}
}

func channelPayoutUsd(currency string, native, sourceUSD decimal.Decimal, fxRateValue string) (decimal.Decimal, error) {
	switch strings.ToUpper(currency) {
	case "IDR":
		fxRate, err := decimal.NewFromString(strings.TrimSpace(fxRateValue))
		if err != nil {
			fxRate = decimal.Zero
		}
		if !fxRate.IsPositive() {
			if !sourceUSD.IsZero() || native.IsZero() {
				return sourceUSD, nil
			}
			return decimal.Zero, fmt.Errorf("channel_bill_fx_rate_unavailable")
		}
		return native.DivRound(fxRate, 12), nil
	case "USD":
		return native, nil
	default:
		return sourceUSD, nil
	}
}

type billUpload struct {
	Name        string
	ContentType string
	SHA256      string
	Data        []byte
}

func validBillMonth(month string) bool {
	if len(month) != 7 {
		return false
	}
	date, err := time.Parse("2006-01", month)
	return err == nil && date.Format("2006-01") == month
}

func billMonthFromRequest(r *http.Request) string {
	if month := r.PathValue("month"); month != "" {
		return month
	}
	return r.URL.Query().Get("month")
}

func nullableString(value sql.NullString) string {
	if value.Valid {
		return value.String
	}
	return ""
}

func workflowStatus(status string) string {
	if status == "" {
		return billPendingDispatch
	}
	return status
}

func (a *app) listChannelBillWorkflows(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if !validBillMonth(month) {
		writeError(w, http.StatusBadRequest, "invalid_bill_month")
		return
	}
	if err := a.refreshBillMonth(r.Context(), month); err != nil {
		a.billingError(w, err)
		return
	}
	items, err := monthWorkflows(r.Context(), a.db, month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
}

type workflowReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func monthWorkflows(ctx context.Context, reader workflowReader, month string) ([]billWorkflow, error) {
	rows, err := reader.QueryContext(ctx, `WITH bill_lines AS (
		SELECT l.channel_id,l.channel_name,b.id bill_id,b.currency,l.domain,l.payout,b.fx_rate,
		b.upstream,b.upstream_percent,p.gross statement_gross,p.monthly_deduction
		FROM adx_monthly_bill_links l JOIN adx_monthly_bills b ON b.id=l.bill_id
		LEFT JOIN adx_payment_statements p ON p.network_code=b.network_code AND p.bill_month=b.bill_month AND p.currency=b.currency WHERE b.bill_month=?
	), bill_channels AS (
		SELECT channel_id FROM bill_lines
		UNION SELECT channel_id FROM adx_channel_monthly_bills WHERE bill_month=?
	)
	SELECT owners.channel_id,COALESCE(c.name,l.channel_name,''),COALESCE(l.currency,''),COALESCE(l.domain,''),COALESCE(l.payout,'0'),COALESCE(l.fx_rate,'0'),
		COALESCE(l.bill_id,0),COALESCE(l.upstream,0),COALESCE(l.upstream_percent,0),l.statement_gross,l.monthly_deduction,
		COALESCE(w.status,''),COALESCE(w.dispatched_by,''),w.dispatched_at,COALESCE(w.invoice_file_name,''),w.invoice_uploaded_at,
		COALESCE(w.paid_by,''),w.paid_at,COALESCE(w.proof_file_name,''),w.proof_uploaded_at,
		COALESCE(w.payout_currency,''),COALESCE(w.payout_amount,'0'),w.payout_usd,CASE WHEN c.status<>'deleted' THEN 1 ELSE 0 END
		FROM bill_channels owners
		LEFT JOIN bill_lines l ON l.channel_id=owners.channel_id
		LEFT JOIN channels c ON c.id=owners.channel_id
		LEFT JOIN adx_channel_monthly_bills w ON w.channel_id=owners.channel_id AND w.bill_month=?
		ORDER BY l.bill_id,owners.channel_id,l.domain`, month, month, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byChannel := make(map[int64]*billWorkflow)
	order := make([]int64, 0)
	var previousBill int64
	var cumulative, allocated decimal.Decimal
	for rows.Next() {
		var channelID int64
		var name, currency, domain, status, dispatchedBy, invoiceName, paidBy, proofName string
		var payout, lockedAmount, fxRate decimal.Decimal
		var bill monthlyBill
		var gross, monthly sql.NullString
		var lockedCurrency string
		var canDispatch bool
		var dispatchedAt, invoiceUploaded, paidAt, proofUploaded, lockedUSD sql.NullString
		if err := rows.Scan(&channelID, &name, &currency, &domain, &payout, &fxRate, &bill.ID, &bill.Upstream, &bill.UpstreamPercent, &gross, &monthly, &status,
			&dispatchedBy, &dispatchedAt, &invoiceName, &invoiceUploaded, &paidBy, &paidAt, &proofName, &proofUploaded, &lockedCurrency, &lockedAmount, &lockedUSD, &canDispatch); err != nil {
			return nil, err
		}
		item := byChannel[channelID]
		if item == nil {
			item = &billWorkflow{ChannelID: channelID, ChannelName: name, Month: month,
				Status: workflowStatus(status), ByCurrency: map[string]decimal.Decimal{}, domains: map[string]struct{}{}}
			item.CanDispatch = canDispatch
			if lockedCurrency != "" {
				item.Amount = &billAmount{Currency: lockedCurrency, Value: lockedAmount}
			}
			if lockedUSD.Valid {
				usd, parseErr := decimal.NewFromString(lockedUSD.String)
				if parseErr != nil {
					return nil, parseErr
				}
				item.AmountUSD = &usd
			}
			byChannel[channelID] = item
			order = append(order, channelID)
		}
		if currency != "" {
			item.domains[strings.ToLower(domain)] = struct{}{}
			if bill.ID != previousBill {
				previousBill = bill.ID
				cumulative, allocated = decimal.Zero, decimal.Zero
			}
			// Round the cumulative allocation so each account distributes exactly its adjusted total.
			cumulative = cumulative.Add(payout)
			bill.Links = []billLink{{Payout: cumulative}}
			net := bill.afterDeduction(paymentStatement{Gross: gross.String, Monthly: monthly.String})
			if net == nil || !fxRate.IsPositive() {
				if item.Status == billPendingDispatch {
					item.MissingStatement = true
					item.CanDispatch = false
				}
			} else {
				if !item.rateSeen {
					item.singleRate = fxRate
					item.rateSeen = true
				} else if !item.singleRate.Equal(fxRate) {
					item.singleRate = decimal.Zero
				}
				adjusted := net.Channel.Sub(allocated)
				allocated = net.Channel
				item.ByCurrency[currency] = item.ByCurrency[currency].Add(adjusted)
				item.PayoutUSD = item.PayoutUSD.Add(adjusted.DivRound(fxRate, 12))
			}
		}
		item.DispatchedBy, item.DispatchedAt = dispatchedBy, nullableString(dispatchedAt)
		item.InvoiceFileName, item.InvoiceUploaded = invoiceName, nullableString(invoiceUploaded)
		item.PaidBy, item.PaidAt = paidBy, nullableString(paidAt)
		item.ProofFileName, item.ProofUploaded = proofName, nullableString(proofUploaded)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := applyWorkflowAdjustments(ctx, reader, month, byChannel, &order); err != nil {
		return nil, err
	}
	items := make([]billWorkflow, 0, len(order))
	for _, channelID := range order {
		item := byChannel[channelID]
		item.DomainCount = len(item.domains)
		if item.Amount == nil && !item.MissingStatement {
			amount := item.combinedAmount()
			item.Amount = &amount
		}
		if item.AmountUSD == nil && item.Status == billPendingDispatch && !item.MissingStatement {
			usd := item.PayoutUSD.Round(2)
			item.AmountUSD = &usd
		}
		item.domains = nil
		items = append(items, *item)
	}
	return items, nil
}

func (a *app) channelBillWorkflow(ctx context.Context, channelID int64, month string) (*billWorkflow, bool, error) {
	var item billWorkflow
	var amount billAmount
	var dispatchedAt, invoiceUploaded, paidAt, proofUploaded, payoutUSD sql.NullString
	err := a.db.QueryRowContext(ctx, `SELECT w.channel_id,c.name,w.bill_month,w.status,w.dispatched_at,
		w.invoice_file_name,w.invoice_uploaded_at,w.paid_at,w.proof_file_name,w.proof_uploaded_at,w.payout_currency,w.payout_amount,w.payout_usd
		FROM adx_channel_monthly_bills w JOIN channels c ON c.id=w.channel_id
		WHERE w.channel_id=? AND w.bill_month=?`, channelID, month).Scan(&item.ChannelID, &item.ChannelName,
		&item.Month, &item.Status, &dispatchedAt, &item.InvoiceFileName, &invoiceUploaded,
		&paidAt, &item.ProofFileName, &proofUploaded, &amount.Currency, &amount.Value, &payoutUSD)
	if err == sql.ErrNoRows {
		var exists int
		err = a.db.QueryRowContext(ctx, `SELECT 1 FROM adx_monthly_bill_links l JOIN adx_monthly_bills b ON b.id=l.bill_id
			WHERE l.channel_id=? AND b.bill_month=? LIMIT 1`, channelID, month).Scan(&exists)
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		item.ChannelID, item.Month, item.Status = channelID, month, billPendingDispatch
		if err = a.db.QueryRowContext(ctx, "SELECT name FROM channels WHERE id=?", channelID).Scan(&item.ChannelName); err != nil && err != sql.ErrNoRows {
			return nil, false, err
		}
		return &item, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	item.Amount = &amount
	if payoutUSD.Valid {
		usd, parseErr := decimal.NewFromString(payoutUSD.String)
		if parseErr != nil {
			return nil, false, parseErr
		}
		item.AmountUSD = &usd
	}
	item.DispatchedAt, item.InvoiceUploaded = nullableString(dispatchedAt), nullableString(invoiceUploaded)
	item.PaidAt, item.ProofUploaded = nullableString(paidAt), nullableString(proofUploaded)
	return &item, true, nil
}

func (a *app) dispatchChannelBill(w http.ResponseWriter, r *http.Request) {
	channelID, month := pathID(r), billMonthFromRequest(r)
	if channelID < 1 || !validBillMonth(month) {
		writeError(w, http.StatusBadRequest, "invalid_bill_target")
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer tx.Rollback()
	if err = lockUnitDays(ctx, tx); err != nil {
		a.billingError(w, err)
		return
	}
	if err = refreshBillMonthTx(ctx, tx, month); err != nil {
		a.billingError(w, err)
		return
	}
	var name, recipient string
	err = tx.QueryRowContext(ctx, "SELECT name,email FROM channels WHERE id=? AND status<>'deleted'", channelID).Scan(&name, &recipient)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusConflict, "channel_not_found")
		return
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	workflows, err := monthWorkflows(ctx, tx, month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	var bill *billWorkflow
	for i := range workflows {
		if workflows[i].ChannelID == channelID {
			bill = &workflows[i]
			break
		}
	}
	if bill == nil {
		writeError(w, http.StatusNotFound, "channel_bill_not_found")
		return
	}
	if bill.Status != billPendingDispatch {
		writeError(w, 409, "bill_already_dispatched")
		return
	}
	if bill.MissingStatement || bill.Amount == nil || bill.AmountUSD == nil {
		writeError(w, 409, "bill_statement_required")
		return
	}
	if !bill.CanDispatch || !bill.Amount.Value.IsPositive() || !bill.AmountUSD.IsPositive() {
		writeError(w, 409, "bill_balance_not_payable")
		return
	}
	var missing int
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM adx_monthly_bills b LEFT JOIN adx_payment_statements p ON p.network_code=b.network_code AND p.bill_month=b.bill_month AND p.currency=b.currency WHERE b.bill_month=? AND p.network_code IS NULL`, month).Scan(&missing)
	if err != nil {
		a.billingError(w, err)
		return
	}
	unbilled, err := missingMonthlyAccounts(ctx, tx, month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	if missing > 0 || unbilled {
		writeError(w, 409, "bill_statement_required")
		return
	}
	if _, err = tx.ExecContext(ctx, insertOnce("INSERT INTO revenue_period_locks(original_month,locked_by) VALUES(?,?)", "original_month"), month, currentUser(r).Email); err != nil {
		a.billingError(w, err)
		return
	}
	if mysqlBackend {
		if _, err = tx.ExecContext(ctx, "UPDATE adx_storage_state SET revision=revision+1 WHERE id=2"); err != nil {
			a.billingError(w, err)
			return
		}
	}
	amount := *bill.Amount
	usdAmount := *bill.AmountUSD
	_, err = tx.ExecContext(ctx, `INSERT INTO adx_channel_monthly_bills
		(channel_id,bill_month,status,payout_currency,payout_amount,payout_usd,dispatched_by,dispatched_at)
		VALUES(?,?,?,?,?,?,?,CURRENT_TIMESTAMP)`, channelID, month, billPendingInvoice, amount.Currency, amount.Value, usdAmount, currentUser(r).Email)
	if err != nil {
		if duplicateDatabaseKey(err) {
			writeError(w, http.StatusConflict, "bill_already_dispatched")
		} else {
			a.billingError(w, err)
		}
		return
	}
	if err = tx.Commit(); err != nil {
		a.billingError(w, err)
		return
	}
	a.audit(currentUser(r).Email, "billing.channel_dispatched", "channel_monthly_bill", fmt.Sprintf("%d:%s", channelID, month), marshalText(map[string]any{"channel": name, "month": month}), clientIP(r))
	cc := billMailCopy(recipient)
	if err := sendChannelBillDispatchEmail(ctx, recipient, name, month, amount, usdAmount.StringFixed(2), cc); err != nil {
		log.Printf("billing_channel_mail_failed channel=%d month=%s error=%v", channelID, month, err)
		a.audit(currentUser(r).Email, "billing.channel_mail_failed", "channel_monthly_bill", fmt.Sprintf("%d:%s", channelID, month), marshalText(map[string]any{"channel": name, "recipient": recipient, "error": err.Error()}), clientIP(r))
	} else {
		a.audit(currentUser(r).Email, "billing.channel_mail_sent", "channel_monthly_bill", fmt.Sprintf("%d:%s", channelID, month), marshalText(map[string]any{"channel": name, "recipient": recipient}), clientIP(r))
		if cc != nil {
			action := "billing.channel_mail_cc_sent"
			if cc.err != nil {
				action = "billing.channel_mail_cc_failed"
				log.Printf("billing_channel_mail_cc_failed channel=%d month=%s", channelID, month)
			}
			a.audit(currentUser(r).Email, action, "channel_monthly_bill", fmt.Sprintf("%d:%s", channelID, month), marshalText(map[string]any{"recipient": cc.address}), clientIP(r))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": billPendingInvoice})
}

func (a *app) markChannelBillPaid(w http.ResponseWriter, r *http.Request) {
	channelID, month := pathID(r), billMonthFromRequest(r)
	if channelID < 1 || !validBillMonth(month) {
		writeError(w, http.StatusBadRequest, "invalid_bill_target")
		return
	}
	result, err := a.db.ExecContext(r.Context(), `UPDATE adx_channel_monthly_bills SET status=?,paid_by=?,paid_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
		WHERE channel_id=? AND bill_month=? AND status=?`, billPaid, currentUser(r).Email, channelID, month, billPendingPayment)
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
		writeError(w, http.StatusConflict, "bill_not_waiting_for_payment")
		return
	}
	a.audit(currentUser(r).Email, "billing.channel_paid", "channel_monthly_bill", fmt.Sprintf("%d:%s", channelID, month), "", clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": billPaid})
}

func (a *app) parseBillUpload(w http.ResponseWriter, r *http.Request) (billUpload, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, billUploadLimit+(64<<10))
	if err := r.ParseMultipartForm(billUploadLimit); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_bill_file")
		return billUpload{}, false
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		writeError(w, http.StatusBadRequest, "bill_file_required")
		return billUpload{}, false
	}
	file, err := files[0].Open()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_bill_file")
		return billUpload{}, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, billUploadLimit+1))
	if err != nil || len(data) == 0 || len(data) > billUploadLimit {
		writeError(w, http.StatusBadRequest, "invalid_bill_file_size")
		return billUpload{}, false
	}
	contentType := http.DetectContentType(data)
	extensions := map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png"}
	extension, ok := extensions[contentType]
	if !ok {
		writeError(w, http.StatusBadRequest, "unsupported_bill_file_type")
		return billUpload{}, false
	}
	name := strings.TrimSpace(files[0].Filename)
	name = strings.NewReplacer("/", "_", "\\", "_").Replace(name)
	if name == "" || name == "." {
		name = "billing-document" + extension
	}
	if len([]rune(name)) > 200 {
		name = string([]rune(name)[:200])
	}
	digest := sha256.Sum256(data)
	return billUpload{Name: name, ContentType: contentType, SHA256: hex.EncodeToString(digest[:]), Data: data}, true
}

func (a *app) uploadChannelInvoice(w http.ResponseWriter, r *http.Request) {
	month := billMonthFromRequest(r)
	if !validBillMonth(month) {
		writeError(w, http.StatusBadRequest, "invalid_bill_month")
		return
	}
	upload, ok := a.parseBillUpload(w, r)
	if !ok {
		return
	}
	channelID := currentUser(r).ChannelID.Int64
	result, err := a.db.ExecContext(r.Context(), `UPDATE adx_channel_monthly_bills SET
		status=?,invoice_file_name=?,invoice_content_type=?,invoice_sha256=?,invoice_data=?,
		invoice_uploaded_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP
		WHERE channel_id=? AND bill_month=? AND status=?`, billPendingPayment,
		upload.Name, upload.ContentType, upload.SHA256, upload.Data, channelID, month, billPendingInvoice)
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
		writeError(w, http.StatusConflict, "bill_not_accepting_invoice")
		return
	}
	a.audit(currentUser(r).Email, "billing.invoice_uploaded", "channel_monthly_bill", fmt.Sprintf("%d:%s", channelID, month), marshalText(map[string]any{"file": upload.Name, "sha256": upload.SHA256}), clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": billPendingPayment, "invoiceFileName": upload.Name})
}

func (a *app) uploadChannelBillProof(w http.ResponseWriter, r *http.Request) {
	channelID, month := pathID(r), billMonthFromRequest(r)
	if channelID < 1 || !validBillMonth(month) {
		writeError(w, http.StatusBadRequest, "invalid_bill_target")
		return
	}
	upload, ok := a.parseBillUpload(w, r)
	if !ok {
		return
	}
	result, err := a.db.ExecContext(r.Context(), `UPDATE adx_channel_monthly_bills SET proof_file_name=?,proof_content_type=?,proof_sha256=?,proof_data=?,
		proof_uploaded_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE channel_id=? AND bill_month=? AND status IN (?,?)`,
		upload.Name, upload.ContentType, upload.SHA256, upload.Data, channelID, month, billPendingPayment, billPaid)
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
		writeError(w, http.StatusConflict, "bill_not_accepting_payment_proof")
		return
	}
	a.audit(currentUser(r).Email, "billing.payment_proof_uploaded", "channel_monthly_bill", fmt.Sprintf("%d:%s", channelID, month), marshalText(map[string]any{"file": upload.Name, "sha256": upload.SHA256}), clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "updated", "proofFileName": upload.Name})
}

// The mail drawer lists portal uploads independently of IMAP. Keep the
// document bytes behind sendBillDocument and the same billing permission.
func (a *app) listChannelInvoices(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := pathID(r)
	if id < 1 {
		writeError(w, http.StatusBadRequest, "invalid_bill_target")
		return
	}
	a.sendItems(w, `SELECT bill_month AS month, status, invoice_file_name AS fileName,
		invoice_uploaded_at AS uploadedAt
		FROM adx_channel_monthly_bills
		WHERE channel_id=? AND invoice_uploaded_at IS NOT NULL AND invoice_file_name<>''
		AND status IN (?,?) ORDER BY invoice_uploaded_at DESC, bill_month DESC`,
		id, billPendingPayment, billPaid)
}

func (a *app) sendBillDocument(w http.ResponseWriter, r *http.Request) {
	kind, month := r.PathValue("kind"), billMonthFromRequest(r)
	if (kind != "invoice" && kind != "proof") || !validBillMonth(month) {
		writeError(w, http.StatusBadRequest, "invalid_bill_document")
		return
	}
	channelID := pathID(r)
	if currentUser(r).Role == "channel" {
		channelID = currentUser(r).ChannelID.Int64
	}
	var fileName, contentType, expectedHash string
	var data []byte
	query := "SELECT "
	if kind == "invoice" {
		query += "invoice_file_name,invoice_content_type,invoice_sha256,invoice_data FROM adx_channel_monthly_bills"
	} else {
		query += "proof_file_name,proof_content_type,proof_sha256,proof_data FROM adx_channel_monthly_bills"
	}
	query += " WHERE channel_id=? AND bill_month=?"
	err := a.db.QueryRowContext(r.Context(), query, channelID, month).Scan(&fileName, &contentType, &expectedHash, &data)
	if err == sql.ErrNoRows {
		writeError(w, http.StatusNotFound, "bill_document_not_found")
		return
	}
	if err != nil {
		a.billingError(w, err)
		return
	}
	if fileName == "" || len(data) == 0 {
		writeError(w, http.StatusNotFound, "bill_document_not_found")
		return
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != expectedHash {
		writeError(w, http.StatusInternalServerError, "bill_document_integrity_failed")
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	_, _ = w.Write(data)
}

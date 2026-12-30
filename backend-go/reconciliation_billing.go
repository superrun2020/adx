package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

func (a *app) editableBillMonth(w http.ResponseWriter, r *http.Request, tx *sql.Tx, month string) bool {
	if err := lockUnitDays(r.Context(), tx); err != nil {
		a.billingError(w, err)
		return false
	}
	locked, err := monthLocked(r.Context(), tx, month)
	if err != nil {
		a.billingError(w, err)
		return false
	}
	if locked {
		writeError(w, 409, "month_locked")
		return false
	}
	return true
}

func monthLocked(ctx context.Context, tx *sql.Tx, month string) (bool, error) {
	var locked bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM revenue_period_locks WHERE original_month=?)", month).Scan(&locked)
	return locked, err
}

// Only successful full GAM re-reads newer than the monthly report replace
// that day's units. The original monthly payload remains available for audit.
func revisedBillDays(ctx context.Context, tx *sql.Tx, id int64, account, month string) (map[string][]monthlyRevenueFact, int64, error) {
	days := map[string][]monthlyRevenueFact{}
	rows, err := tx.QueryContext(ctx, `SELECT rf.report_date,rf.domain,rf.ad_unit,SUM(rf.revenue),changes.version FROM `+dbSQL("revenue_facts", "adx_unit_daily")+` rf JOIN (
 SELECT k.stat_date,MAX(s.pull_batch_id) version FROM revenue_daily_keys k
 JOIN revenue_raw_snapshots s ON s.id=k.latest_id JOIN revenue_pull_batches p ON p.id=s.pull_batch_id
 WHERE k.account_id=? AND k.source_kind='G' AND k.stat_date BETWEEN ? AND ? AND p.origin='gam'
 AND p.id>COALESCE((SELECT batch_cutoff FROM revenue_bill_basis WHERE bill_id=?),0)
 GROUP BY k.stat_date) changes ON changes.stat_date=rf.report_date
 WHERE rf.account=? AND rf.source_file LIKE 'gam-rest:%'
 GROUP BY rf.report_date,rf.domain,rf.ad_unit,changes.version`, account, month+"-01", month+"-31", id, account)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var version int64
	for rows.Next() {
		var f monthlyRevenueFact
		var batch int64
		if err := rows.Scan(&f.date, &f.domain, &f.unit, &f.revenue, &batch); err != nil {
			return nil, 0, err
		}
		version = max(version, batch)
		days[f.date] = append(days[f.date], f)
	}
	return days, version, rows.Err()
}

// Use the account calendar stored with each pull, not the server's UTC date.
func snapshotAgeSQL(pull, stat string) string {
	return dbSQL("CAST(julianday("+pull+")-julianday("+stat+") AS INTEGER)", "DATEDIFF("+pull+","+stat+")")
}

func billBaselineSQL() string {
	age := snapshotAgeSQL("s.pull_date", "l.stat_date")
	return ",MIN(" + age + ") firstDayMin,MAX(" + age + ") firstDayMax,GROUP_CONCAT(DISTINCT f.origin) baselineOrigins"
}

// Read only on demand. The journal's first and effective pointers preserve
// the ownership interval and the closed book even after later observations.
func (a *app) billSnapshotRows(w http.ResponseWriter, r *http.Request, month string) {
	q := r.URL.Query()
	network := strings.TrimSpace(q.Get("snapshotNetwork"))
	page, err := strconv.Atoi(q.Get("page"))
	if network == "" || len(network) > 128 || err != nil || page < 1 || page > 100000 {
		writeError(w, 400, "invalid_snapshot_filter")
		return
	}
	args := []any{month + "-01", month + "-31", network}
	filter := ""
	if q.Has("domain") || q.Has("channelId") {
		id, err := strconv.ParseInt(q.Get("channelId"), 10, 64)
		if err != nil || id < 0 || q.Get("domain") == "" || len(q.Get("domain")) > 253 {
			writeError(w, 400, "invalid_snapshot_filter")
			return
		}
		filter = " AND l.site_domain=? AND l.channel_id=?"
		args = append(args, q.Get("domain"), id)
	}
	if q.Has("account") {
		filter += " AND l.account_id=?"
		args = append(args, q.Get("account"))
	}
	if day := q.Get("statDate"); day != "" {
		if _, e := time.Parse(time.DateOnly, day); e != nil || !strings.HasPrefix(day, month+"-") {
			writeError(w, 400, "invalid_snapshot_filter")
			return
		}
		filter += " AND l.stat_date=?"
		args = append(args, day)
	}
	// Page keys before ranking. One checkpoint is the last successful observation
	// on that exact account-local day, not the maximum dollar amount or a fill.
	ranked := rankedRevenuePulls("page_keys", snapshotAgeSQL("s.pull_date", "k.stat_date")+" IN (1,3,7,15,30)")
	rows, err := a.db.QueryContext(r.Context(), `WITH page_keys AS (
 SELECT l.*,COUNT(*) OVER() totalRows FROM revenue_daily_keys l
 LEFT JOIN upstream_accounts u ON u.account_key=l.account_id LEFT JOIN soap_accounts sa ON sa.id=u.soap_account_id
 WHERE l.source_kind='G' AND l.stat_date BETWEEN ? AND ? AND COALESCE(sa.network_code,l.account_id)=?`+filter+`
 ORDER BY l.stat_date DESC,l.site_domain,l.channel_id,l.first_id LIMIT 40 OFFSET ?
 ), ranked AS (`+ranked+`), stages AS (
 SELECT keyId,MAX(CASE WHEN ageDays=1 THEN amount END) day1,
 MAX(CASE WHEN ageDays=3 THEN amount END) day3, MAX(CASE WHEN ageDays=7 THEN amount END) day7,
 MAX(CASE WHEN ageDays=15 THEN amount END) day15, MAX(CASE WHEN ageDays=30 THEN amount END) day30
 FROM ranked WHERE dayRank=1 GROUP BY keyId
 )
 SELECT l.first_id rowId,l.totalRows,l.stat_date statDate,l.site_domain domain,c.name channel,
 s.raw_revenue firstAmount,eff.raw_revenue currentAmount,f.origin,f.id batchId,f.pulled_at pulledAt,
 observed.raw_revenue observedAmount,observed.pull_date observedDate,
 dates.day1,dates.day3,dates.day7,dates.day15,dates.day30,
 CASE WHEN `+snapshotAgeSQL("eff.pull_date", "l.stat_date")+`>1 THEN ROUND(eff.raw_revenue-dates.day1,9) END changeFromDay1,
 v.id currentBatchId,v.pulled_at currentAt,v.origin currentOrigin,`+snapshotAgeSQL("s.pull_date", "l.stat_date")+` firstDay,`+snapshotAgeSQL("eff.pull_date", "l.stat_date")+` currentDay
 FROM page_keys l JOIN revenue_raw_snapshots s ON s.id=l.first_id JOIN revenue_pull_batches f ON f.id=s.pull_batch_id
 JOIN revenue_raw_snapshots eff ON eff.id=l.latest_id JOIN revenue_pull_batches v ON v.id=eff.pull_batch_id
 JOIN revenue_raw_snapshots observed ON observed.id=l.observed_id
 LEFT JOIN stages dates ON dates.keyId=l.first_id
 LEFT JOIN channels c ON c.id=l.channel_id
 ORDER BY l.stat_date DESC,l.site_domain,l.channel_id,l.first_id`, append(args, (page-1)*40)...)
	if err != nil {
		a.billingError(w, err)
		return
	}
	items, err := scanMaps(rows)
	if err != nil {
		a.billingError(w, err)
		return
	}
	var total int64
	if len(items) > 0 {
		total = intMap(items[0], "totalRows")
	}
	writeJSON(w, 200, map[string]any{"ok": true, "items": items, "total": total})
}

type ledgerAmounts struct {
	FirstDayMin     int             `json:"firstDayMin"`
	FirstDayMax     int             `json:"firstDayMax"`
	BaselineOrigins string          `json:"baselineOrigins"`
	First           decimal.Decimal `json:"first"`
	Current         decimal.Decimal `json:"current"`
	Rollback        decimal.Decimal `json:"rollback"`
	Observed        decimal.Decimal `json:"observed"`
	Days            int             `json:"days"`
	BaselineOnly    int             `json:"baselineOnly"`
}

func readBillLedger(ctx context.Context, tx *sql.Tx, b *monthlyBill) error {
	rows, err := tx.QueryContext(ctx, `SELECT l.site_domain,l.channel_id,SUM(l.first_raw_revenue),SUM(l.raw_revenue),
 SUM(CASE WHEN l.diff_amount<0 THEN -l.diff_amount ELSE 0 END),SUM(l.observed_revenue),COUNT(*),
 SUM(CASE WHEN l.first_id=l.latest_id THEN 1 ELSE 0 END)`+billBaselineSQL()+`
 FROM revenue_daily_current l JOIN upstream_accounts u ON u.account_key=l.account_id
 JOIN revenue_raw_snapshots s ON s.id=l.first_id JOIN revenue_pull_batches f ON f.id=s.pull_batch_id
 WHERE u.soap_account_id=? AND l.stat_date BETWEEN ? AND ? AND l.source_kind='G'
 GROUP BY l.site_domain,l.channel_id`, b.GAMAccountID, b.Month+"-01", b.Month+"-31")
	if err != nil {
		return err
	}
	defer rows.Close()
	type ownerKey struct {
		domain  string
		channel int64
	}
	links := make(map[ownerKey]*billLink, len(b.Links))
	for i := range b.Links {
		link := &b.Links[i]
		links[ownerKey{link.Domain, link.ChannelID}] = link
	}
	for rows.Next() {
		var domain string
		var channel int64
		var m ledgerAmounts
		if err := rows.Scan(&domain, &channel, &m.First, &m.Current, &m.Rollback, &m.Observed, &m.Days, &m.BaselineOnly, &m.FirstDayMin, &m.FirstDayMax, &m.BaselineOrigins); err != nil {
			return err
		}
		if b.Ledger == nil {
			b.Ledger = &ledgerAmounts{}
		}
		sum := b.Ledger
		if sum.Days == 0 || m.FirstDayMin < sum.FirstDayMin {
			sum.FirstDayMin = m.FirstDayMin
		}
		if sum.Days == 0 || m.FirstDayMax > sum.FirstDayMax {
			sum.FirstDayMax = m.FirstDayMax
		}
		for _, origin := range strings.Split(m.BaselineOrigins, ",") {
			if !strings.Contains(","+sum.BaselineOrigins+",", ","+origin+",") {
				sum.BaselineOrigins = strings.TrimPrefix(sum.BaselineOrigins+","+origin, ",")
			}
		}
		sum.First = sum.First.Add(m.First)
		sum.Current = sum.Current.Add(m.Current)
		sum.Rollback = sum.Rollback.Add(m.Rollback)
		sum.Observed = sum.Observed.Add(m.Observed)
		sum.Days += m.Days
		sum.BaselineOnly += m.BaselineOnly
		if link := links[ownerKey{domain, channel}]; link != nil {
			link.Ledger = &m
		}
	}
	return rows.Err()
}

func missingMonthlyAccounts(ctx context.Context, tx *sql.Tx, month string) (bool, error) {
	var missing bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM revenue_daily_current l
 JOIN upstream_accounts u ON u.account_key=l.account_id
 WHERE l.stat_date BETWEEN ? AND ? AND l.source_kind='G' AND l.raw_revenue>0
 AND NOT EXISTS(SELECT 1 FROM adx_monthly_bills b WHERE b.bill_month=? AND b.gam_account_id=u.soap_account_id))`, month+"-01", month+"-31", month).Scan(&missing)
	return missing, err
}

func (a *app) reconciliation(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if !validBillMonth(month) {
		writeError(w, 400, "invalid_bill_month")
		return
	}
	if r.Method == "GET" && r.URL.Query().Has("snapshotNetwork") {
		a.billSnapshotRows(w, r, month)
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		a.billingError(w, err)
		return
	}
	defer tx.Rollback()
	if r.Method != "GET" {
		if err = lockUnitDays(ctx, tx); err != nil {
			a.billingError(w, err)
			return
		}
	}
	locked, err := monthLocked(ctx, tx, month)
	if err != nil {
		a.billingError(w, err)
		return
	}
	if r.Method == "GET" {
		var threshold float64
		if err = tx.QueryRowContext(ctx, "SELECT threshold_percent FROM revenue_alert_settings WHERE id=1").Scan(&threshold); err != nil {
			a.billingError(w, err)
			return
		}
		rows, err := tx.QueryContext(ctx, `SELECT a.id,a.original_month originalMonth,a.apply_month applyMonth,a.site_domain domain,a.account_id account,
    a.channel_id channelId,c.name channel,a.adjustment_type adjustmentType,a.reference_no referenceNo,a.raw_diff rawDiff,a.upstream_diff upstreamDiff,
    a.channel_diff channelDiff,a.remark FROM revenue_adjustments a LEFT JOIN channels c ON c.id=a.channel_id
    WHERE a.apply_month=? OR a.original_month=? ORDER BY a.id DESC`, month, month)
		if err != nil {
			a.billingError(w, err)
			return
		}
		entries, err := scanMaps(rows)
		if err != nil {
			a.billingError(w, err)
			return
		}
		rows, err = tx.QueryContext(ctx, `SELECT a.id,a.stat_date statDate,c.name channel,a.previous_revenue previousRevenue,a.current_revenue currentRevenue,
     a.threshold_percent thresholdPercent,a.pull_batch_id batchId FROM revenue_rollback_alerts a LEFT JOIN channels c ON c.id=a.channel_id
     WHERE a.stat_date BETWEEN ? AND ? ORDER BY a.id DESC`, month+"-01", month+"-31")
		if err != nil {
			a.billingError(w, err)
			return
		}
		alerts, err := scanMaps(rows)
		if err != nil {
			a.billingError(w, err)
			return
		}
		rows, err = tx.QueryContext(ctx, `SELECT l.account_id account,COALESCE(sa.network_code,l.account_id) networkCode,
 SUM(l.first_raw_revenue) firstAmount,SUM(l.raw_revenue) currentAmount,
 SUM(CASE WHEN l.diff_amount<0 THEN -l.diff_amount ELSE 0 END) rollbackAmount,
 SUM(l.observed_revenue) observed,COUNT(*) recordCount,
 SUM(CASE WHEN l.first_id=l.latest_id THEN 1 ELSE 0 END) baselineOnly`+billBaselineSQL()+`
 FROM revenue_daily_current l JOIN revenue_raw_snapshots s ON s.id=l.first_id
 JOIN revenue_pull_batches f ON f.id=s.pull_batch_id
 LEFT JOIN upstream_accounts u ON u.account_key=l.account_id LEFT JOIN soap_accounts sa ON sa.id=u.soap_account_id
 WHERE l.stat_date BETWEEN ? AND ? AND l.source_kind='G'
 GROUP BY l.account_id,sa.network_code ORDER BY sa.network_code`, month+"-01", month+"-31")
		if err != nil {
			a.billingError(w, err)
			return
		}
		accounts, err := scanMaps(rows)
		if err != nil {
			a.billingError(w, err)
			return
		}
		for _, r := range accounts {
			for src, dst := range map[string]string{"firstAmount": "first", "currentAmount": "current", "rollbackAmount": "rollback", "recordCount": "days"} {
				r[dst] = r[src]
				delete(r, src)
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "accounts": accounts, "locked": locked, "threshold": threshold, "entries": entries, "alerts": alerts})
		return
	}
	var input struct {
		Action, Domain, ApplyMonth, AdjustmentType, ReferenceNo, RawDiff, Remark string
		BillID, ChannelID                                                        int64
		Threshold                                                                *float64
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
		writeError(w, 400, "invalid_reconciliation")
		return
	}
	actor := currentUser(r).Email
	switch input.Action {
	case "threshold":
		if input.Threshold == nil || *input.Threshold < 0 || *input.Threshold > 100 {
			writeError(w, 400, "invalid_threshold")
			return
		}
		_, err = tx.ExecContext(ctx, "UPDATE revenue_alert_settings SET threshold_percent=? WHERE id=1", *input.Threshold)
	case "close":
		if locked || month >= time.Now().UTC().Add(8*time.Hour).Format("2006-01") {
			writeError(w, 409, "invalid_close_month")
			return
		}
		if err = refreshBillMonthTx(ctx, tx, month); err != nil {
			a.billingError(w, err)
			return
		}
		var count, ready int
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(p.network_code) FROM adx_monthly_bills b LEFT JOIN adx_payment_statements p
    ON p.network_code=b.network_code AND p.bill_month=b.bill_month AND p.currency=b.currency WHERE b.bill_month=?`, month).Scan(&count, &ready)
		if err != nil {
			a.billingError(w, err)
			return
		}
		missing, checkErr := missingMonthlyAccounts(ctx, tx, month)
		if checkErr != nil {
			a.billingError(w, checkErr)
			return
		}
		if missing || count == 0 || count != ready {
			writeError(w, 409, "bill_statement_required")
			return
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO revenue_period_locks(original_month,locked_by) VALUES(?,?)", month, actor)
	case "adjust":
		delta, e := billDecimal(strings.TrimPrefix(input.RawDiff, "-"), 6)
		ref := strings.TrimSpace(input.ReferenceNo)
		if !locked || !validBillMonth(input.ApplyMonth) || input.ApplyMonth <= month || e != nil || !delta.IsPositive() || ref == "" || len(ref) > 160 || strings.TrimSpace(input.Remark) == "" || len([]rune(input.Remark)) > 1000 {
			writeError(w, 400, "invalid_adjustment")
			return
		}
		if strings.HasPrefix(input.RawDiff, "-") {
			delta = delta.Neg()
		} else if input.AdjustmentType != "手动调账" {
			writeError(w, 400, "deduction_must_be_negative")
			return
		}
		switch input.AdjustmentType {
		case "日常清洗", "月结回扣", "坏账", "手动调账":
		default:
			writeError(w, 400, "invalid_adjustment_type")
			return
		}
		closed, e := monthLocked(ctx, tx, input.ApplyMonth)
		if e != nil {
			a.billingError(w, e)
			return
		}
		if closed {
			writeError(w, 409, "apply_month_locked")
			return
		}
		var account string
		var gross, up, payout, fx decimal.Decimal
		err = tx.QueryRowContext(ctx, `SELECT u.account_key,l.gross,l.upstream,l.payout,b.fx_rate FROM adx_monthly_bill_links l
   JOIN adx_monthly_bills b ON b.id=l.bill_id JOIN upstream_accounts u ON u.soap_account_id=b.gam_account_id
   WHERE b.bill_month=? AND b.id=? AND l.domain=? AND l.channel_id=?`, month, input.BillID, input.Domain, input.ChannelID).Scan(&account, &gross, &up, &payout, &fx)
		if err != nil || !gross.IsPositive() || !fx.IsPositive() {
			writeError(w, 409, "invalid_locked_line")
			return
		}
		var prior decimal.Decimal
		err = tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(raw_diff),0) FROM revenue_adjustments WHERE original_month=? AND account_id=? AND site_domain=? AND channel_id=?", month, account, input.Domain, input.ChannelID).Scan(&prior)
		if err != nil {
			a.billingError(w, err)
			return
		}
		if prior.Add(delta).Mul(fx).Add(gross).IsNegative() {
			writeError(w, 409, "adjustment_exceeds_source")
			return
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO revenue_adjustments(original_month,apply_month,channel_id,site_domain,account_id,adjustment_type,reference_no,raw_diff,upstream_diff,channel_diff,remark,created_by)
    VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, month, input.ApplyMonth, input.ChannelID, input.Domain, account, input.AdjustmentType, ref, delta, delta.Mul(up).DivRound(gross, 9), delta.Mul(payout).DivRound(gross, 9), input.Remark, actor)
	default:
		writeError(w, 400, "invalid_reconciliation_action")
		return
	}
	if err != nil {
		if duplicateDatabaseKey(err) {
			writeError(w, 409, "duplicate_reference")
			return
		}
		a.billingError(w, err)
		return
	}
	if mysqlBackend && input.Action == "close" {
		if _, err = tx.ExecContext(ctx, "UPDATE adx_storage_state SET revision=revision+1 WHERE id=2"); err != nil {
			a.billingError(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		a.billingError(w, err)
		return
	}
	a.audit(actor, "billing."+input.Action, "revenue_period", month, marshalText(input), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true})
}

func applyWorkflowAdjustments(ctx context.Context, reader workflowReader, month string, byChannel map[int64]*billWorkflow, order *[]int64) error {
	rows, err := reader.QueryContext(ctx, `SELECT a.channel_id,COALESCE(c.name,''),SUM(a.channel_diff)
 FROM revenue_adjustments a LEFT JOIN channels c ON c.id=a.channel_id WHERE a.apply_month=? GROUP BY a.channel_id,c.name`, month)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		var delta decimal.Decimal
		if err = rows.Scan(&id, &name, &delta); err != nil {
			return err
		}
		item := byChannel[id]
		if item == nil {
			item = &billWorkflow{ChannelID: id, Month: month, ChannelName: name, Status: billPendingDispatch, CanDispatch: false, ByCurrency: map[string]decimal.Decimal{}}
			byChannel[id] = item
			*order = append(*order, id)
		}
		item.AdjustmentUSD = delta
		if item.Status != billPendingDispatch {
			continue
		}
		// Retain the target month's currency when a single rate applies.
		currency := "USD"
		amount := delta
		if len(item.ByCurrency) == 1 && item.singleRate.IsPositive() {
			for code := range item.ByCurrency {
				currency = code
			}
			amount = delta.Mul(item.singleRate).Round(2)
		}
		item.ByCurrency[currency] = item.ByCurrency[currency].Add(amount)
		item.PayoutUSD = item.PayoutUSD.Add(delta)
		if !item.PayoutUSD.IsPositive() || len(item.domains) == 0 {
			item.CanDispatch = false
		}
	}
	return rows.Err()
}

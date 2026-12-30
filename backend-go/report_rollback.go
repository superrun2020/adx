package main

import (
	"encoding/json"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func supportsDailyLedger(q url.Values, dimensions []string) bool {
	var drill map[string]any
	_ = json.Unmarshal([]byte(q.Get("drill")), &drill)
	for _, key := range []string{"country", "hour", "adUnit", "adUnitId"} {
		if _, ok := drill[key]; ok || q.Get(key) != "" || slices.Contains(dimensions, key) {
			return false
		}
	}
	return true
}

// Add zero-valued placeholders for disappeared sites before applying the same
// account, link and channel filters. The daily group collapses real and
// placeholder rows, so a source returning an explicit zero is counted once.
func ledgerReportSource(source string) string {
	file := dbSQL("'gam-rest:'||sa.network_code||':journal'", "CONCAT('gam-rest:',sa.network_code,':journal')")
	return `(SELECT rf.report_date,rf.channel_id,rf.source_file,rf.account,rf.ad_unit,rf.ad_unit_id,rf.domain,
 rf.requests,rf.matched_requests,rf.impressions,rf.clicks,rf.revenue,` + dbSQL("1", "rf.factRows") + ` factRows FROM ` + source + `
 UNION ALL SELECT l.stat_date,l.channel_id,` + file + `,l.account_id,'','',l.site_domain,0,0,0,0,0,0
 FROM revenue_daily_current l JOIN upstream_accounts u ON u.account_key=l.account_id JOIN soap_accounts sa ON sa.id=u.soap_account_id
 WHERE l.source_kind='G' AND l.stat_date BETWEEN ? AND ? AND l.observed_revenue=0
 AND (l.first_raw_revenue>0 OR l.raw_revenue>0 OR l.latest_id<>l.first_id OR l.observed_id<>l.first_id)) rf`
}

// pull_date is the account's calendar date. Keep the newest successful pull
// on that date, including archived historical observations but never seed rows.
// Both report and monitor use this ranking. first_id is an ownership boundary,
// not necessarily a chronologically sorted ID for migrated historical rows.
func rankedRevenuePulls(keys, condition string) string {
	return `SELECT k.first_id keyId,s.id snapshotId,s.pull_batch_id batchId,s.raw_revenue amount,s.channel_settlement payout,
 s.pull_date pullDate,b.pulled_at pulledAt,b.origin,
 ROW_NUMBER() OVER(PARTITION BY k.first_id,s.pull_date ORDER BY b.pulled_at DESC,s.id DESC) dayRank,
 ` + dbSQL("CAST(julianday(s.pull_date)-julianday(k.stat_date) AS INTEGER)", "DATEDIFF(s.pull_date,k.stat_date)") + ` ageDays
 FROM ` + keys + ` k
 JOIN revenue_raw_snapshots f ON f.id=k.first_id
 JOIN revenue_pull_batches initialBatch ON initialBatch.id=f.pull_batch_id
 JOIN revenue_raw_snapshots s ON s.stat_date=k.stat_date AND s.site_domain=k.site_domain
 AND s.account_id=k.account_id AND s.channel_id=k.channel_id AND s.source_kind=k.source_kind
 JOIN revenue_pull_batches b ON b.id=s.pull_batch_id
 WHERE k.source_kind='G' AND b.origin IN ('gam','history')
 AND (initialBatch.origin<>'gam' OR s.id>=k.first_id) AND ` + condition
}

func nextDaySQL(statDate string) string {
	return dbSQL("date("+statDate+",'+1 day')", "DATE_ADD("+statDate+",INTERVAL 1 DAY)")
}

// Collapse to the journal grain before joining next-day observations. Both the
// window totals and the export then use the same filtered groups as the list.
func linkReportSQL(dimensions, selects, groups []string, from, channelRevenue string, admin, summary bool, channelID int64, baseline int) string {
	names := []string{}
	for _, key := range dimensions {
		if key == "channel" {
			names = append(names, "d.channelId")
		}
		names = append(names, "d."+key)
	}
	owner := factSettlementOwnerSQL("rf")
	facts := "COUNT(*)"
	if mysqlBackend {
		facts = "SUM(rf.factRows)"
	}
	extra := ""
	outer := ""
	frozen := func(field, live string) string {
		return "CASE WHEN period.original_month IS NOT NULL AND l.latest_id IS NOT NULL THEN l." + field + " ELSE d." + live + " END"
	}
	gross, payout := frozen("raw_revenue", "gross"), frozen("channel_settlement", "payout")
	value := gross
	if admin {
		up, share := upstreamShareSQL("rf"), channelRuleShareSQL("rf")
		weight := "1"
		if mysqlBackend {
			weight = "rf.factRows"
		}
		extra = ",SUM(rf.revenue*(" + up + ")/100.0) upstream,SUM((" + up + ")*" + weight + ") upWeight,SUM((" + share + ")*" + weight + ") channelWeight," + facts + " factCount"
		outer = ",ROUND(SUM(" + frozen("upstream_payable", "upstream") + "),6) upstreamRevenue,ROUND(SUM(d.upWeight)/SUM(d.factCount),2) upstreamSharePercent,ROUND(SUM(d.channelWeight)/SUM(d.factCount),2) channelSharePercent"
	} else {
		// Never join a different owner's stored payout after a reassignment.
		owner = strconv.FormatInt(channelID, 10)
		value = payout
	}
	// Only admins can see internal batch IDs. The T+1 references are
	// already ranked, so metadata needs no second scan of the journal.
	if admin {
		age := snapshotAgeSQL("l.pull_date", "d.ledgerDate")
		outer += ",MIN(ref.batchId) firstBatchMin,MAX(ref.batchId) firstBatchMax,MIN(ref.pulledAt) firstAtMin,MAX(ref.pulledAt) firstAtMax," +
			"GROUP_CONCAT(DISTINCT CASE WHEN d.ledgerKind='I' AND l.first_id IS NOT NULL THEN 'import' ELSE ref.origin END) baselineOrigins," +
			"MIN(" + age + ") currentDayMin,MAX(" + age + ") currentDayMax"
	}
	if summary {
		outer += ",SUM(" + value + ") summaryAmount"
	}
	outer += adjustedRevenueSQL(value, frozen("impressions", "impressions"), "d.ledgerKind='G'")
	// Imports have no GAM calendar. Preserve their original import baseline.
	first := "CASE WHEN d.ledgerKind='I' THEN l.first_raw_revenue ELSE ref.amount END"
	if !admin {
		// The T+1 mix of units and rates can differ from today's mix.
		first = "CASE WHEN d.ledgerKind='I' THEN l.first_channel_settlement ELSE ref.payout END"
	}
	day := strconv.Itoa(baseline)
	target := dbSQL("date(k.stat_date,'+"+day+" day')", "DATE_ADD(k.stat_date,INTERVAL "+day+" DAY)")
	ranked := rankedRevenuePulls("revenue_daily_keys", "k.stat_date BETWEEN ? AND ? AND s.pull_date="+target)
	delta := "CASE WHEN (d.ledgerKind='I' AND l.latest_id<>l.first_id) OR l.pull_date>ref.pullDate THEN ROUND((" + value + ")-(" + first + "),9) END"
	return "WITH ranked AS (" + ranked + "), daily AS (SELECT " + strings.Join(selects, ",") + ",rf.report_date ledgerDate,rf.account ledgerAccount," + mappedDomainSQL("rf") + " ledgerDomain," + owner + ` ledgerChannel,
 CASE WHEN rf.source_file LIKE 'gam-rest:%' THEN 'G' ELSE 'I' END ledgerKind,
 ` + factNetworkSQL("rf") + ` ledgerNetwork,
 SUM(rf.requests) requests,SUM(rf.matched_requests) matchedRequests,SUM(rf.impressions) impressions,SUM(rf.clicks) clicks,
 SUM(rf.revenue) gross,SUM(` + channelRevenue + ") payout" + extra + from +
		" GROUP BY " + strings.Join(groups, ",") + ",ledgerDate,ledgerAccount,ledgerDomain,ledgerChannel,ledgerKind,ledgerNetwork), grouped AS (SELECT " + strings.Join(names, ",") + `,
 MAX(d.ledgerDate) sortDate,SUM(` + frozen("requests", "requests") + `) requests,SUM(` + frozen("matched_requests", "matchedRequests") + `) matchedRequests,SUM(` + frozen("impressions", "impressions") + `) impressions,SUM(` + frozen("clicks", "clicks") + `) clicks,
 ROUND(SUM(` + gross + `),6) grossRevenue,ROUND(SUM(` + payout + `),6) channelRevenue,
 COUNT(*) ledgerCount,COUNT(` + first + `) baselineCount,
 COUNT(` + delta + `) comparedCount,
 SUM(` + first + `) firstRevenue,
 SUM(` + delta + `) comparableDelta,
 SUM(CASE WHEN (` + delta + `)<0 THEN -(` + delta + `) ELSE 0 END) rollbackRevenue,
 SUM(CASE WHEN period.original_month IS NOT NULL THEN 1 ELSE 0 END) lockedCount,
 MAX(CASE WHEN a.channel_id IS NULL THEN 0 ELSE 1 END) rollbackAlert` + outer + `
 FROM daily d LEFT JOIN adx_payment_statements ps ON ps.network_code=d.ledgerNetwork
 AND ps.bill_month=SUBSTR(d.ledgerDate,1,7) AND ps.gross>0 AND ps.monthly_deduction BETWEEN 0 AND ps.gross
 LEFT JOIN revenue_daily_current l ON l.stat_date=d.ledgerDate AND l.site_domain=d.ledgerDomain
 AND l.account_id=d.ledgerAccount AND l.channel_id=d.ledgerChannel AND l.source_kind=d.ledgerKind
 LEFT JOIN ranked ref ON ref.keyId=l.first_id AND ref.dayRank=1
 LEFT JOIN revenue_period_locks period ON period.original_month=SUBSTR(d.ledgerDate,1,7)
 LEFT JOIN (SELECT DISTINCT stat_date,channel_id FROM revenue_rollback_alerts) a ON a.stat_date=d.ledgerDate AND a.channel_id=d.ledgerChannel
 GROUP BY ` + strings.Join(groups, ",") + ") "
}

func reportLedgerFields(row map[string]any, revenue float64) {
	count, coverage, locked := numberValue(row["ledgerCount"]), numberValue(row["baselineCount"]), numberValue(row["lockedCount"])
	delete(row, "lockedCount")
	row["postRollbackRevenue"] = revenue
	row["dataStatus"] = "预估中"
	if locked == count && count > 0 {
		row["dataStatus"] = "已关账"
	} else if locked > 0 {
		row["dataStatus"] = "部分关账"
	} else if numberValue(row["rollbackRevenue"]) > 0 {
		row["dataStatus"] = "有回退"
	}
	compared := numberValue(row["comparedCount"])
	row["baselineIncomplete"] = coverage < count
	row["baselineOnly"] = coverage - compared
	row["diffAmount"] = nil
	row["recoveryRevenue"] = nil
	if coverage == 0 {
		row["firstRevenue"] = nil
	} else {
		row["firstRevenue"] = math.Round(numberValue(row["firstRevenue"])*1e6) / 1e6
	}
	if compared == 0 {
		row["rollbackRevenue"] = nil
	} else {
		row["recoveryRevenue"] = math.Max(0, math.Round((numberValue(row["comparableDelta"])+numberValue(row["rollbackRevenue"]))*1e6)/1e6)
		row["diffAmount"] = math.Round(numberValue(row["comparableDelta"])*1e6) / 1e6
		row["rollbackRevenue"] = math.Round(numberValue(row["rollbackRevenue"])*1e6) / 1e6
	}
	// Missing T+1 days are not recoveries. Keep their contribution separate.
	if compared < count {
		row["uncomparedAmount"] = math.Round((revenue-numberValue(row["firstRevenue"])-numberValue(row["diffAmount"]))*1e6) / 1e6
	}
	delete(row, "comparableDelta")
}

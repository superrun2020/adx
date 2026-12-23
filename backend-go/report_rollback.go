package main

import (
	"encoding/json"
	"math"
	"net/url"
	"slices"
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
 WHERE l.source_kind='G' AND l.stat_date BETWEEN ? AND ? AND l.observed_revenue=0 AND (l.first_raw_revenue>0 OR l.raw_revenue>0)) rf`
}

// Collapse to the journal grain before joining first observations. Both the
// window totals and the export then use the same filtered groups as the list.
func linkReportSQL(dimensions, selects, groups []string, from, channelRevenue string, admin, summary bool) string {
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
		value = payout
	}
	if summary {
		outer += ",SUM(" + value + ") summaryAmount"
	}
	outer += adjustedRevenueSQL(value, frozen("impressions", "impressions"))
	first := "l.first_raw_revenue"
	if !admin {
		first = "(CASE WHEN l.first_raw_revenue=0 THEN 0 WHEN (" + gross + ")=0 THEN l.first_channel_settlement ELSE l.first_raw_revenue*(" + payout + ")/(" + gross + ") END)"
	}
	return "WITH daily AS (SELECT " + strings.Join(selects, ",") + ",rf.report_date ledgerDate,rf.account ledgerAccount," + mappedDomainSQL("rf") + " ledgerDomain," + owner + ` ledgerChannel,
 CASE WHEN rf.source_file LIKE 'gam-rest:%' THEN 'G' ELSE 'I' END ledgerKind,
 ` + factNetworkSQL("rf") + ` ledgerNetwork,
 SUM(rf.requests) requests,SUM(rf.matched_requests) matchedRequests,SUM(rf.impressions) impressions,SUM(rf.clicks) clicks,
 SUM(rf.revenue) gross,SUM(` + channelRevenue + ") payout" + extra + from +
		" GROUP BY " + strings.Join(groups, ",") + ",ledgerDate,ledgerAccount,ledgerDomain,ledgerChannel,ledgerKind,ledgerNetwork), grouped AS (SELECT " + strings.Join(names, ",") + `,
 MAX(d.ledgerDate) sortDate,SUM(` + frozen("requests", "requests") + `) requests,SUM(` + frozen("matched_requests", "matchedRequests") + `) matchedRequests,SUM(` + frozen("impressions", "impressions") + `) impressions,SUM(` + frozen("clicks", "clicks") + `) clicks,
 ROUND(SUM(` + gross + `),6) grossRevenue,ROUND(SUM(` + payout + `),6) channelRevenue,
 COUNT(*) ledgerCount,COUNT(` + first + `) baselineCount,
 SUM(CASE WHEN origin.origin='baseline' AND l.first_id=l.latest_id THEN 1 ELSE 0 END) baselineOnly,
 SUM(` + first + `) firstRevenue,
 SUM(CASE WHEN ` + first + `>` + value + " THEN " + first + "-" + value + ` ELSE 0 END) rollbackRevenue,
 SUM(CASE WHEN period.original_month IS NOT NULL THEN 1 ELSE 0 END) lockedCount,
 MAX(CASE WHEN a.channel_id IS NULL THEN 0 ELSE 1 END) rollbackAlert` + outer + `
 FROM daily d LEFT JOIN adx_payment_statements ps ON ps.network_code=d.ledgerNetwork
 AND ps.bill_month=SUBSTR(d.ledgerDate,1,7) AND ps.gross>0 AND ps.monthly_deduction BETWEEN 0 AND ps.gross
 LEFT JOIN revenue_daily_current l ON l.stat_date=d.ledgerDate AND l.site_domain=d.ledgerDomain
 AND l.account_id=d.ledgerAccount AND l.channel_id=d.ledgerChannel AND l.source_kind=d.ledgerKind
 LEFT JOIN revenue_raw_snapshots initial ON initial.id=l.first_id
 LEFT JOIN revenue_pull_batches origin ON origin.id=initial.pull_batch_id
 LEFT JOIN revenue_period_locks period ON period.original_month=SUBSTR(d.ledgerDate,1,7)
 LEFT JOIN (SELECT DISTINCT stat_date,channel_id FROM revenue_rollback_alerts) a ON a.stat_date=d.ledgerDate AND a.channel_id=d.ledgerChannel
 GROUP BY ` + strings.Join(groups, ",") + ") "
}

func reportLedgerFields(row map[string]any, revenue float64) {
	count, coverage, locked := numberValue(row["ledgerCount"]), numberValue(row["baselineCount"]), numberValue(row["lockedCount"])
	delete(row, "ledgerCount")
	delete(row, "baselineCount")
	delete(row, "lockedCount")
	row["postRollbackRevenue"] = revenue
	row["dataStatus"] = "预估中"
	if locked == count && count > 0 {
		row["dataStatus"] = "已关账"
	} else if locked > 0 {
		row["dataStatus"] = "部分关账"
	} else if numberValue(row["rollbackRevenue"]) > 0 {
		row["dataStatus"] = "已核减"
	}
	if coverage < count && coverage > 0 {
		row["baselineIncomplete"] = true
		row["diffAmount"] = nil
		row["firstRevenue"] = nil
		row["rollbackRevenue"] = math.Round(numberValue(row["rollbackRevenue"])*1e6) / 1e6
		return
	}
	if coverage == 0 || count == 0 {
		row["firstRevenue"] = nil
		row["rollbackRevenue"] = nil
		row["diffAmount"] = nil
		row["baselineIncomplete"] = true
		return
	}
	row["firstRevenue"] = math.Round(numberValue(row["firstRevenue"])*1e6) / 1e6
	row["diffAmount"] = math.Round((revenue-numberValue(row["firstRevenue"]))*1e6) / 1e6
	row["rollbackRevenue"] = math.Round(numberValue(row["rollbackRevenue"])*1e6) / 1e6
}

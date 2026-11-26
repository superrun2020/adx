package main

import (
	"math"
	"net/url"
	"testing"
)

func TestGroupedReportSourcePreservesMoneyAndWeightedShares(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'Test','channel@test.invalid',90)",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,90,'1900-01-01','test')",
		"INSERT INTO upstream_accounts(id,account_key,name,share_percent) VALUES(1,'account','Account',85)",
		"INSERT INTO channel_share_rules(channel_id,scope_type,scope_value,share_percent,effective_from,created_by) VALUES(1,'ad_unit','first',50,'1900-01-01','test')",
		"INSERT INTO revenue_facts(channel_id,report_date,hour,url,domain,account,ad_unit,ad_unit_id,country,revenue,requests,source_file) VALUES(1,'2026-11-25',1,'news.test','news.test','account','first','101','US',10,100,'gam-rest:123:daily'),(1,'2026-11-25',2,'news.test','news.test','account','first','101','US',20,200,'gam-rest:123:daily'),(1,'2026-11-25',3,'news.test','news.test','account','second','102','CA',30,300,'gam-rest:123:daily')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	q := url.Values{"source": {"rest"}}
	source, args := groupedReportSource(q, []string{"url", "adUnitId"}, "2026-11-25", "2026-11-25")
	share := channelRuleShareSQL("rf")
	expected, err := firstMap(a.db, "SELECT SUM("+settledRevenueSQL("rf")+") settled,AVG("+share+") share,SUM(requests) requests FROM revenue_facts rf")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := firstMap(a.db, "SELECT SUM("+settledRevenueSQL("rf")+") settled,"+weightedShareSQL(share)+" share,SUM(requests) requests,SUM(factRows) factCount,COUNT(*) groupsCount FROM "+source, args...)
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range []string{"settled", "share", "requests"} {
		if math.Abs(numberValue(actual[metric])-numberValue(expected[metric])) > 0.000001 {
			t.Fatalf("%s changed after grouping: %v vs %v", metric, actual[metric], expected[metric])
		}
	}
	if numberValue(actual["factCount"]) != 3 || numberValue(actual["groupsCount"]) != 2 {
		t.Fatalf("facts not reduced correctly: %+v", actual)
	}
	q.Set("hour", "2")
	source, args = groupedReportSource(q, []string{"hour", "country"}, "2026-11-25", "2026-11-25")
	filtered, err := firstMap(a.db, "SELECT SUM(revenue) revenue,MAX(hour) hour,MAX(country) country FROM "+source, args...)
	if err != nil || numberValue(filtered["revenue"]) != 20 || numberValue(filtered["hour"]) != 2 || filtered["country"] != "US" {
		t.Fatalf("hour/country filter changed: %+v %v", filtered, err)
	}
}

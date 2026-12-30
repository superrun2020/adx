package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdjustedEcpmAndLedgerOrdering(t *testing.T) {
	a := testApp(t)
	for _, stmt := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(1,'One','one@a.test',50)",
		"INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,50,'1900-01-01','test')",
		"INSERT INTO adx_payment_statements(network_code,bill_month,currency,gross,early_deduction,monthly_deduction) VALUES('123','2026-10','IDR',100,3,10),('123','2026-11','IDR',100,12,20),('456','2026-11','IDR',100,4,50)",
		`INSERT INTO revenue_facts(channel_id,report_date,url,domain,account,ad_unit,revenue,impressions,source_file) VALUES
   (1,'2026-10-31','a.test','a.test','a','banner',10,1000,'gam-rest:123:test'),
   (1,'2026-11-01','a.test','a.test','a','banner',20,2000,'gam-rest:123:test'),
   (1,'2026-11-01','a.test','a.test','b','banner',30,1000,'gam-rest:456:test'),
   (1,'2026-11-01','b.test','b.test','a','banner',10,2000,'gam-rest:123:test'),
   (1,'2026-11-01','c.test','c.test','a','banner',0,0,'gam-rest:123:test'),
   (1,'2026-11-01','d.test','d.test','c','banner',10,1000,'gam-rest:789:test'),
   (1,'2026-11-01','d.test','d.test','a','banner',20,1000,'gam-rest:123:test')`,
	} {
		if _, err := a.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = recordRevenuePull(context.Background(), tx, revenuePull{origin: "gam", file: "test", account: "a", run: 3, date: "2026-11-01", start: "2026-10-31", end: "2026-10-31"}); err != nil {
		t.Fatal(err)
	}
	for i, acct := range []string{"a", "b"} {
		err = recordRevenuePull(context.Background(), tx, revenuePull{origin: "gam", file: "test", account: acct, run: int64(i + 1), date: "2026-11-02", start: "2026-10-31", end: "2026-11-01"})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = a.db.Exec("UPDATE revenue_facts SET revenue=8 WHERE domain='b.test'"); err != nil {
		t.Fatal(err)
	}
	tx, err = a.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = recordRevenuePull(context.Background(), tx, revenuePull{origin: "gam", file: "test", account: "a", run: 4, date: "2026-11-03", start: "2026-11-01", end: "2026-11-01"}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	get := func(q string, channel bool) []map[string]any {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/reports?start=2026-10-31&end=2026-11-01&summary=1&"+q, nil)
		u := user{Role: "admin"}
		if channel {
			u = user{Role: "channel", ChannelID: sql.NullInt64{Int64: 1, Valid: true}}
		}
		req = req.WithContext(context.WithValue(req.Context(), userKey{}, u))
		w := httptest.NewRecorder()
		if strings.Contains(q, "metrics=") {
			a.reportsExport(w, req)
			if w.Code != 200 || !strings.Contains(w.Body.String(), "url,ecpm,adjustedEcpm") || !strings.Contains(w.Body.String(), `"a.test","15","10"`) {
				t.Fatal(w.Body.String())
			}
			return nil
		}
		a.reports(w, req)
		var body struct{ Items []map[string]any }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Items) == 0 {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body.String())
		}
		return body.Items
	}
	rows := get("dimensions=url&sortBy=adjustedEcpm&sortDir=desc", false)
	if len(rows) != 4 || rows[0]["url"] != "a.test" || rows[0]["ecpm"] != 15.0 || rows[0]["adjustedEcpm"] != 10.0 || rows[1]["adjustedEcpm"] != 3.2 || rows[2]["adjustedEcpm"] != nil || rows[3]["adjustedEcpm"] != nil {
		t.Fatal(rows)
	}
	if rows[0]["allocationStatus"] != "allocated" || rows[1]["dataStatus"] != "有回退" || rows[2]["allocationStatus"] != "partial" || rows[3]["allocationStatus"] != "no_impressions" {
		t.Fatal(rows)
	}
	for _, order := range []struct{ key, dir, want string }{
		{"adjustedEcpm", "asc", "b.test"}, {"firstRevenue", "desc", "a.test"}, {"firstRevenue", "asc", "c.test"},
		{"rollbackRevenue", "desc", "b.test"}, {"dataStatus", "desc", "b.test"},
	} {
		rows = get("dimensions=url&pageSize=1&sortBy="+order.key+"&sortDir="+order.dir, false)
		if rows[0]["url"] != order.want {
			t.Fatalf("%+v got %v", order, rows)
		}
	}
	rows = get("dimensions=url&sortBy=adjustedEcpm&sortDir=asc&page=2&pageSize=1", true)
	if rows[0]["url"] != "a.test" || rows[0]["adjustedEcpm"] != 5.0 || rows[0]["adjustedRevenue"] != nil || rows[0]["grossRevenue"] != nil {
		t.Fatal(rows)
	}
	rows = get("dimensions=adUnit&domain=a.test&minAdjustedEcpm=9", false)
	if math.Abs(numberValue(rows[0]["adjustedEcpm"])-10) > 1e-8 {
		t.Fatal(rows)
	}
	get("dimensions=url&metrics=ecpm,adjustedEcpm&sortBy=adjustedEcpm&sortDir=desc", false)
	for _, dims := range []string{"url,account", "adUnit,account"} {
		rows = get("dimensions="+dims+"&minAdjustedEcpm=10&maxAdjustedEcpm=10&sortBy=adjustedEcpm&sortDir=desc", false)
		if len(rows) != 1 || rows[0]["account"] != "c" || rows[0]["allocationStatus"] != "estimated" || rows[0]["adjustedEcpm"] != 10.0 {
			t.Fatal(rows)
		}
	}
}

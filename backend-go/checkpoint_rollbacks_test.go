package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckpointRollbacks(t *testing.T) {
	a := testApp(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := a.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO channels(id,name,email,share_percent) VALUES(1,'One','one@example.test',80),(2,'Two','two@example.test',60)")
	exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'GAM','123','test','test','active')")
	exec("INSERT INTO upstream_accounts(id,account_key,name,soap_account_id) VALUES(1,'acct','GAM',1)")
	exec("INSERT INTO link_metadata(network_code,domain,channel_assigned,channel_id,updated_by) VALUES('123','news.example.test',1,1,'test')")
	exec("INSERT INTO revenue_period_locks(original_month,locked_by) VALUES('2026-11','test')")
	add := func(id int, day, domain string, amount float64) {
		t.Helper()
		exec("INSERT INTO revenue_pull_batches(id,origin,run_id,pull_date,source_file,pulled_at) VALUES(?,'gam',?,?,?,?)", id, id, day[:10], "test", day)
		exec("INSERT INTO revenue_raw_snapshots(id,pull_batch_id,pull_date,stat_date,site_domain,account_id,channel_id,source_kind,raw_revenue,upstream_payable,channel_settlement,requests,matched_requests,impressions,clicks) VALUES(?,?,?,'2026-11-30',?,'acct',1,'G',?,0,?,?,1,1,1)", id, id, day[:10], domain, amount, amount*0.6, id)
	}
	const name = "news.example.test"
	add(1, "2026-12-01 20:00:00", name, 100)
	add(2, "2026-12-01 09:00:00", name, 120)
	add(3, "2026-12-03 08:00:00", name, 80)
	add(4, "2026-12-07 08:00:00", name, 0)
	add(5, "2026-12-03 08:00:00", "other.example.test", 90)
	add(6, "2026-12-07 08:00:00", "other.example.test", 70)
	exec("INSERT INTO revenue_daily_keys("+dailyKey+",first_id,latest_id,observed_id) VALUES('2026-11-30',?,'acct',1,'G',1,1,4),('2026-11-30','other.example.test','acct',1,'G',5,5,6)", name)
	get := func(channel int64, query string, count int) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		a.listRegressionEvents(w, httptest.NewRequest("GET", "/events?checkpoints=1&"+query, nil), channel)
		var result struct {
			Items []map[string]any
			Total int
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != count || len(result.Items) != count {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if count == 0 {
			return nil
		}
		return result.Items[0]
	}
	row := get(0, "sortBy=day15&sortDir=asc&channelId=1&accountId=1&domain=NEWS&start=2026-11-30&end=2026-11-30", 1)
	for key, want := range map[string]any{"day1": 100.0, "day3": 80.0, "day7": 0.0, "day15": nil, "day30": nil, "latest": 0.0, "latestDay": 7.0, "revenueDelta": -100.0, "differencePercent": -100.0, "isClosed": 1.0, "requestsDelta": 3.0, "channelName": "One"} {
		if row[key] != want {
			t.Fatalf("%s got %v", key, row)
		}
	}
	get(0, "start=2026-12-01", 0)
	get(0, "channelId=2", 0)
	get(0, "", 1)
	get(0, "alertsOnly=1", 0)
	// Exercise the real delivery pipeline with a local stub and no network.
	secret, err := a.encryptCredential(map[string]any{"url": "https://open.feishu.cn/open-apis/bot/v2/hook/test"})
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE regression_settings SET feishu_enabled=1,min_revenue=50,min_drop_percent=10,webhook_ciphertext=? WHERE id=1", secret)
	exec("UPDATE soap_accounts SET rest_channel_id=1 WHERE id=1")
	account := map[string]any{"id": 1, "name": "test", "network_code": "123", "rest_network_timezone": "Asia/Singapore", "rest_channel_id": 1}
	sent := 0
	check := func(hour int) {
		t.Helper()
		err := a.checkpointAlerts(context.Background(), account, time.Date(2026, 12, 7, hour, 0, 0, 0, time.UTC), func(_ context.Context, _, _, msg string) error {
			if !strings.Contains(msg, "T+1 基准 → T+7 复查") || strings.Contains(msg, "区间") || !strings.Contains(msg, "$100.00 → $0.00") {
				t.Fatal(msg)
			}
			sent++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check(8)
	if sent != 0 || get(0, "alertsOnly=1", 1)["alertStatus"] != "pending" {
		t.Fatal("sent outside window")
	}
	check(9)
	check(9)
	if sent != 1 {
		t.Fatal("unexpected deliveries", sent)
	}
	if get(0, "alertsOnly=1", 1)["alertStatus"] != "sent" {
		t.Fatal("missing notification")
	}
	row = get(1, "channelId=2", 1)
	if row["day1"] != 60.0 || row["day3"] != 48.0 || row["revenueDelta"] != -60.0 || row["accountName"] != nil || row["networkCode"] != nil {
		t.Fatal(row)
	}
	get(2, "channelId=1", 0)
	add(10, "2026-12-15 08:00:00", name, 85)
	if v := get(0, "sortBy=day15&sortDir=desc", 1); v["day15"] != 85.0 || v["latestDay"] != 15.0 || v["day30"] != nil {
		t.Fatal(v)
	}
	if v := get(1, "sortBy=day15&sortDir=asc", 1); v["day15"] != 51.0 || v["revenueDelta"] != -9.0 {
		t.Fatal(v)
	}
	exec("UPDATE link_metadata SET channel_id=2")
	get(1, "", 0)
	get(2, "", 0)
	add(7, "2026-12-30 08:00:00", name, 99.999999)
	row = get(0, "", 1)
	if row["day15"] != 85.0 || row["day30"] != 99.999999 || row["revenueDelta"] != -0.000001 || row["alertStatus"] != nil {
		t.Fatal(row)
	}
	add(8, "2026-12-30 09:00:00", name, 100)
	get(0, "", 0)
	add(9, "2026-12-30 10:00:00", name, 110)
	get(0, "", 0)
}

func TestCheckpointBeijingHours(t *testing.T) {
	for _, month := range []time.Month{time.July, time.December} {
		for hour := 0; hour < 24; hour++ {
			now := time.Date(2026, month, 7, hour, 35, 0, 0, time.UTC)
			want := hour == 2 || hour == 9
			w := regressionWindow{Cadence: "checkpoint", End: "2026-06-30"}
			if checkpointDue(now) != want || regressionWindowReadyToSend("Asia/Singapore", w, now) != want {
				t.Fatal(now, want)
			}
			w.End = now.Add(8 * time.Hour).Format(time.DateOnly)
			if regressionWindowReadyToSend("Asia/Singapore", w, now) {
				t.Fatal("current day", now)
			}
		}
	}
}

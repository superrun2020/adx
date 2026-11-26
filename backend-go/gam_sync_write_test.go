package main

import (
	"context"
	"fmt"
	"testing"
)

func TestWriteGamFactsBatchesAndUpsertsWithinTransaction(t *testing.T) {
	a := testApp(t)
	if _, err := a.db.Exec("INSERT INTO channels(id,name,email) VALUES(1,'Test','channel@example.test')"); err != nil {
		t.Fatal(err)
	}
	tx, err := a.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	facts := make([]map[string]any, 51)
	for index := range facts {
		facts[index] = map[string]any{
			"channelId": int64(1), "reportDate": "2026-11-24", "hour": index % 24,
			"url": fmt.Sprintf("https://site-%02d.example.test", index), "domain": fmt.Sprintf("site-%02d.example.test", index),
			"account": "account", "adUnit": fmt.Sprintf("unit-%02d", index), "adUnitId": fmt.Sprintf("%d", index),
			"country": "US", "requests": int64(index + 1), "matched": int64(index), "impressions": int64(index),
			"clicks": int64(1), "revenue": float64(index), "sourceFile": "gam-rest:123:test", "rawJson": "{}",
		}
	}
	if err = writeGamFacts(context.Background(), tx, facts); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("UPDATE revenue_facts SET requests=999 WHERE ad_unit_id='50'"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var count, requests int
	if err = a.db.QueryRow("SELECT COUNT(*),SUM(requests) FROM revenue_facts").Scan(&count, &requests); err != nil {
		t.Fatal(err)
	}
	if count != 51 || requests != 1326+999-51 {
		t.Fatalf("batched rows count=%d requests=%d", count, requests)
	}

	if _, err = a.db.Exec("UPDATE revenue_facts SET requests=1 WHERE ad_unit_id='50'"); err != nil {
		t.Fatal(err)
	}
	tx, err = a.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	facts[0]["requests"] = int64(777)
	if err = writeGamFacts(context.Background(), tx, facts[:1]); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = a.db.QueryRow("SELECT requests FROM revenue_facts WHERE ad_unit_id='0'").Scan(&requests); err != nil || requests != 777 {
		t.Fatalf("upsert requests=%d error=%v", requests, err)
	}
}

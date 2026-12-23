package main

import "testing"

func TestManualLinkSettlementBoundary(t *testing.T) {
	a := testApp(t)
	for _, q := range []string{
		"INSERT INTO channels(id,name,email,share_percent) VALUES(71,'Owner','owner@example.test',90)",
		"INSERT INTO link_metadata(network_code,domain,channel_assigned,updated_by) VALUES('123','child.example.test',1,'test')",
		"INSERT INTO revenue_facts(channel_id,report_date,domain,revenue,source_file) VALUES(71,'2026-12-03','child.example.test',10,'gam-rest:123:x'),(71,'2026-12-04','child.example.test',20,'gam-rest:123:x')",
	} {
		if _, err := a.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int) {
		t.Helper()
		var n int
		if err := a.db.QueryRow("SELECT COUNT(*) FROM revenue_facts rf WHERE " + channelDomainScopeSQL("rf", 71)).Scan(&n); err != nil || n != want {
			t.Fatalf("visible rows %d want %d: %v", n, want, err)
		}
	}
	check(0)
	if _, err := a.db.Exec("UPDATE link_metadata SET channel_start_date='2026-12-04',channel_id=71"); err != nil {
		t.Fatal(err)
	}
	check(1)
	o := billingOwners{account: 72, locked: true, explicit: map[string]int64{"child.example.test": 71}, starts: map[string]string{"child.example.test": "2026-12-04"}}
	if o.ownerAt("child.example.test", "2026-12-03") != 0 || o.ownerAt("child.example.test", "2026-12-04") != 71 {
		t.Fatal("monthly bill boundary differs")
	}
}

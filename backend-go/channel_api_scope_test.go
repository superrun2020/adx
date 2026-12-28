package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestChannelAPIRequiresCurrentNetworkAndSubdomain(t *testing.T) {
	a := testApp(t)
	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := a.db.Exec(stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO channels(id,name,email,share_percent,api_secret_hash) VALUES(1,'One','one@test.invalid',80,?),(2,'Two','two@test.invalid',50,?)", sha256Hex("channel1"), sha256Hex("channel2"))
	exec("INSERT INTO channel_share_versions(channel_id,share_percent,effective_from,created_by) VALUES(1,80,'1900-01-01','test'),(2,50,'1900-01-01','test')")
	exec("INSERT INTO soap_accounts(id,name,network_code,credential_ciphertext,created_by,status) VALUES(1,'A','123','test','test','active'),(2,'B','456','test','test','active')")
	exec("INSERT INTO upstream_accounts(account_key,name,share_percent,soap_account_id) VALUES('a','A',85,1),('b','B',80,2)")
	exec(`INSERT INTO link_metadata(network_code,domain,channel_id,channel_start_date,updated_by) VALUES
 ('123','same.example.test',1,'2026-10-02','test'),('456','same.example.test',2,NULL,'test'),
 ('123','empty.example.test',1,NULL,'test'),('123','pending.example.test',NULL,NULL,'test'),
 ('123','example.test',1,NULL,'test'),('123','deleted.example.test',1,NULL,'test')`)
	exec("UPDATE link_metadata SET notes=? WHERE domain='deleted.example.test'", deletedLinkMarker+"test")
	exec("INSERT INTO channel_domains(channel_id,domain,gam_account_id) VALUES(1,'pending.example.test',1)")
	exec(`INSERT INTO soap_sync_runs(soap_account_id,window_start,window_end,status,finished_at) VALUES
 (1,'2026-10-02','2026-10-02','success','2026-10-02 12:00:00'),(2,'2026-10-02','2026-10-02','success','2026-10-02 14:00:00')`)
	// The synchronization placeholder deliberately differs from the assigned owner.
	fact := func(channel int, day, domain, account, network string, amount int) {
		exec("INSERT INTO revenue_facts(channel_id,report_date,hour,url,domain,account,ad_unit,requests,revenue,source_file) VALUES(?,?,1,?,?,?,'banner',100,?,?)", channel, day, domain, domain, account, amount, "gam-rest:"+network+":test")
	}
	fact(2, "2026-10-02", "same.example.test", "a", "123", 100)
	fact(1, "2026-10-02", "same.example.test", "b", "456", 200)
	fact(1, "2026-10-01", "same.example.test", "a", "123", 999)
	for _, domain := range []string{"pending.example.test", "deleted.example.test", "example.test", "missing.example.test", "sub.same.example.test"} {
		fact(1, "2026-10-02", domain, "a", "123", 999)
	}
	type result struct {
		Data    []map[string]any
		Summary struct{ Revenue float64 }
		Meta    struct {
			Sync  string `json:"last_successful_sync_at"`
			Total int
		}
	}
	handler := a.routes()
	read := func(key, endpoint, filter string, code int) result {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/public/channel/"+endpoint+"?start_date=2026-10-01&end_date=2026-10-02"+filter, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		var body result
		if response.Code != code || json.Unmarshal(response.Body.Bytes(), &body) != nil {
			t.Fatalf("%s %d %s", endpoint, response.Code, response.Body.String())
		}
		return body
	}
	for _, endpoint := range []string{"reports", "revenue", "summary", "reports/by-domain", "reports/by-ad-unit"} {
		for _, test := range []struct {
			key     string
			revenue float64
			sync    string
		}{{"channel1", 68, "2026-10-02 12:00:00"}, {"channel2", 80, "2026-10-02 14:00:00"}} {
			got := read(test.key, endpoint, "&domains=example.test&include_subdomains=true", 200)
			if got.Summary.Revenue != test.revenue || got.Meta.Sync != test.sync || len(got.Data) != 1 {
				t.Fatalf("%s %s: %+v", endpoint, test.key, got)
			}
		}
	}
	if directory := read("channel1", "domains", "", 200); directory.Meta.Total != 2 || directory.Data[0]["domain"] != "empty.example.test" || directory.Data[1]["domain"] != "same.example.test" {
		t.Fatal(directory)
	}
	read("channel1", "reports", "&channel_id=1&channel_id=2", 403)
	if other := read("channel1", "summary", "&network_code=456", 200); other.Summary.Revenue != 0 {
		t.Fatal(other)
	}
	read("channel1", "reports", "", 200)
	exec("UPDATE link_metadata SET channel_id=NULL WHERE network_code='123'")
	if revoked := read("channel1", "reports", "", 200); len(revoked.Data) != 0 || revoked.Summary.Revenue != 0 || revoked.Meta.Sync != "" {
		t.Fatal(revoked)
	}
	if revoked := read("channel1", "domains", "", 200); revoked.Meta.Total != 0 {
		t.Fatal(revoked)
	}
}

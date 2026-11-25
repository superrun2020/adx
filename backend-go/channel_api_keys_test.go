package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestApprovedChannelKeyProvisionAndSelfRotation(t *testing.T) {
	a := testApp(t)
	for _, statement := range []string{
		"INSERT INTO channels(id,name,email,status,internal_only) VALUES(10,'Approved','approved@example.test','active',0),(11,'Internal','internal@example.test','active',1)",
		"INSERT INTO users(id,email,name,password_hash,role,channel_id,status) VALUES(10,'approved@example.test','Approved','irrelevant','channel',10,'active')",
		"INSERT INTO sessions(token_hash,user_id,expires_at) VALUES('" + sha256Hex("approved-session") + "',10,'2099-01-01 00:00:00')",
	} {
		if _, err := a.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.ensureChannelAPIKeys(); err != nil {
		t.Fatal(err)
	}
	var hash, cipher string
	if err := a.db.QueryRow("SELECT api_secret_hash,api_secret_ciphertext FROM channels WHERE id=10").Scan(&hash, &cipher); err != nil {
		t.Fatal(err)
	}
	decrypted, err := a.decryptCredential(cipher)
	if err != nil || hash != sha256Hex(importString(decrypted["secret"])) {
		t.Fatalf("provisioned key could not be used: %v", err)
	}
	var internalHash any
	if err := a.db.QueryRow("SELECT api_secret_hash FROM channels WHERE id=11").Scan(&internalHash); err != nil || internalHash != nil {
		t.Fatalf("internal channel received API key: %v", err)
	}
	call := func(method, path, session string, status int) map[string]any {
		request := httptest.NewRequest(method, path, nil)
		request.Host = "adxpub.geekforest.ai"
		request.Header.Set("Authorization", "Bearer "+session)
		response := httptest.NewRecorder()
		a.routes().ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	oldKey := importString(decrypted["secret"])
	if call(http.MethodGet, "/api/channel/api-secret", "approved-session", 200)["secret"] != oldKey {
		t.Fatal("channel could not retrieve its key")
	}
	call(http.MethodGet, "/api/public/channel/reports?start_date=2026-11-24&end_date=2026-11-24", oldKey, 200)
	newKey := call(http.MethodPost, "/api/channel/api-secret/rotate", "approved-session", 200)["secret"].(string)
	if newKey == oldKey {
		t.Fatal("rotation reused the old key")
	}
	call(http.MethodGet, "/api/public/channel/reports?start_date=2026-11-24&end_date=2026-11-24", oldKey, 401)
	call(http.MethodGet, "/api/public/channel/reports?start_date=2026-11-24&end_date=2026-11-24", newKey, 200)
	call(http.MethodPost, "/api/channel/api-secret/rotate", "bad-session", 401)
}

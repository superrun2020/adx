package main

import (
	"database/sql"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChannelMailAccessAndValidation(t *testing.T) {
	a := testApp(t)
	t.Setenv("CONTRACT_MAIL_FROM", "desk@example.test")
	for _, k := range []string{"HOST", "USER", "PASSWORD"} {
		t.Setenv("CONTRACT_SMTP_"+k, "example.invalid")
	}
	if _, err := a.db.Exec("INSERT INTO channels(id,name,email,share_percent,status,internal_only) VALUES(1,'A','a@example.test',75,'active',0),(2,'B','b@example.test',75,'active',1),(3,'C','c@example.test',75,'deleted',0)"); err != nil {
		t.Fatal(err)
	}
	r := a.routes()
	if _, err := a.db.Exec("INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,1,datetime('now','+1 day'))", sha256Hex("staff")); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "1/mail?folder=inbox", "", 401},
		{"GET", "2/mail?folder=sent", "", 404},
		{"GET", "3/mail?folder=inbox", "", 404},
		{"GET", "1/mail?folder=other", "", 400},
		{"GET", "1/mail?folder=inbox&uid=0", "", 400},
		{"POST", "1/mail", `{"expectedEmail":"old@example.test","subject":"Test","body":"hello"}`, 409},
		{"POST", "1/mail", `{"expectedEmail":"a@example.test","subject":"Test\r\nCc: other@example.test","body":"hi"}`, 400},
		{"POST", "1/mail", `{"expectedEmail":"a@example.test","to":"other@example.test","subject":"Hi","body":"Hi"}`, 400},
	} {
		req := httptest.NewRequest(test.method, "/api/admin/channels/"+test.path, strings.NewReader(test.body))
		if test.code != 401 {
			req.Header.Set("Authorization", "Bearer staff")
		}
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != test.code {
			t.Errorf("%s: got %d want %d", test.path, w.Code, test.code)
		}
	}
	u := user{Role: "admin", SidebarPermissions: sql.NullString{String: `["reports"]`, Valid: true}}
	if u.allowedRequest(httptest.NewRequest("GET", "/api/admin/channels/1/mail", nil)) {
		t.Fatal("reports-only user has mail access")
	}
}
func TestSiteRestrictionIsScopedAndRecoverable(t *testing.T) {
	a := &app{}
	x, y := map[string]any{"network_code": "111"}, map[string]any{"network_code": "222"}
	if a.recordSitesResult(x, errors.New("gam_http_400: You don't have access because your AdSense account is invalid.")) != errSitesRestricted || !a.sitesRestricted(x) || a.sitesRestricted(y) {
		t.Fatal("wrong account blocked")
	}
	err := errors.New("gam_http_503: temporary")
	if a.recordSitesResult(y, err) != err || a.sitesRestricted(y) {
		t.Fatal("unrelated error hidden")
	}
	if a.recordSitesResult(x, nil) != nil || a.sitesRestricted(x) {
		t.Fatal("manual refresh failed to reset restriction")
	}
}

package main

import (
	"bytes"
	"errors"
	"net/mail"
	"testing"
)

func TestBillingCopyRecipient(t *testing.T) {
	t.Setenv("CONTRACT_MAIL_FROM", "desk@example.test")
	const primary = "publisher@example.test"
	raw, err := channelBillDispatchEmailMessage(primary, "Publisher", "2026-11", billAmount{Currency: "IDR"}, "0.00")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label, address         string
		reject, called, failed bool
		header                 string
	}{
		{"enabled", " copy@example.test ", false, true, false, "copy@example.test"},
		{"unset", "", false, false, false, ""},
		{"same as channel", "Publisher@example.test", false, false, false, ""},
		{"bad header", "copy@example.test\r\nBcc: other@example.test", false, false, true, ""},
		{"multiple", "copy@example.test,other@example.test", false, false, true, ""},
		{"rejected", "copy@example.test", true, true, true, ""},
	} {
		t.Run(tc.label, func(t *testing.T) {
			t.Setenv("BILLING_MAIL_CC", tc.address)
			cc := billMailCopy(primary)
			var calls int
			result := cc.addRecipient(func(address string) error {
				calls++
				if address != "copy@example.test" {
					t.Fatal("wrong envelope address")
				}
				if tc.reject {
					return errors.New("rejected")
				}
				return nil
			}, raw)
			if calls > 1 || (calls == 1) != tc.called || (cc != nil && cc.err != nil) != tc.failed {
				t.Fatal("incorrect SMTP result")
			}
			msg, err := mail.ReadMessage(bytes.NewReader(result))
			if err != nil || msg.Header.Get("Cc") != tc.header || msg.Header.Get("To") != primary || msg.Header.Get("Message-ID") == "" || msg.Header.Get("Bcc") != "" {
				t.Fatal("unexpected bill headers")
			}
			if tc.header == "" && !bytes.Equal(raw, result) {
				t.Fatal("primary message changed")
			}
			if bytes.Contains(contractVerificationEmailMessage(primary, "123456"), []byte("copy@example.test")) {
				t.Fatal("unexpected verification copy")
			}
		})
	}
}

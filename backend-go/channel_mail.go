package main

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed channel_mail.py
var channelIMAP string
var mailReaderSlots = make(chan struct{}, 4)
var outboundLocks [64]sync.Mutex
var replyID = regexp.MustCompile(`^<[^<>\s\x00-\x1f\x7f]{1,300}>$`)

func platformMailbox(ctx context.Context, params map[string]any) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	data, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", channelIMAP)
	cmd.Env = []string{"PATH=/usr/bin:/bin",
		"MAIL_HOST=" + envDefault("CHANNEL_IMAP_HOST", os.Getenv("CONTRACT_SMTP_HOST")),
		"MAIL_PORT=" + envDefault("CHANNEL_IMAP_PORT", "993"),
		"MAIL_USER=" + envDefault("CHANNEL_IMAP_USER", os.Getenv("CONTRACT_SMTP_USER")),
		"MAIL_PASSWORD=" + envDefault("CHANNEL_IMAP_PASSWORD", os.Getenv("CONTRACT_SMTP_PASSWORD")),
		"MAIL_SENT_FOLDER=" + envDefault("CHANNEL_IMAP_SENT_FOLDER", "Sent Items")}
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var result map[string]any
	err = json.Unmarshal(out, &result)
	return result, err
}

func validMailbox(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s && len(s) <= 254 && !strings.ContainsAny(s, "\r\n\x00")
}

func (a *app) channelMail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := pathID(r)
	var peer, status string
	err := a.db.QueryRowContext(r.Context(), "SELECT email,status FROM channels WHERE id=? AND status NOT IN ('deleted','sync_only') AND internal_only=0", id).Scan(&peer, &status)
	if err == sql.ErrNoRows {
		writeError(w, 404, "channel_not_found")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	peer = strings.TrimSpace(peer)
	from := strings.TrimSpace(os.Getenv("CONTRACT_MAIL_FROM"))
	if !validMailbox(peer) || strings.EqualFold(peer, from) {
		writeError(w, 400, "invalid_channel_email")
		return
	}
	if !contractEmailConfigured() || !validMailbox(from) {
		writeError(w, 503, "mail_unavailable")
		return
	}
	if r.Method == http.MethodPost {
		if status != "active" {
			writeError(w, 409, "channel_inactive")
			return
		}
		a.sendChannelMessage(w, r, id, from, peer)
		return
	}
	folder := r.URL.Query().Get("folder")
	if folder != "sent" && folder != "inbox" {
		writeError(w, 400, "invalid_folder")
		return
	}
	args := map[string]any{"folder": folder, "peer": peer, "sender": from}
	for _, k := range []string{"before", "uid"} {
		if raw := r.URL.Query().Get(k); raw != "" {
			value, e := strconv.ParseUint(raw, 10, 32)
			if e != nil || value == 0 {
				writeError(w, 400, "invalid_mail_id")
				return
			}
			args[k] = value
		}
	}
	select {
	case mailReaderSlots <- struct{}{}:
		defer func() { <-mailReaderSlots }()
	default:
		writeError(w, 429, "mail_busy")
		return
	}
	result, err := platformMailbox(r.Context(), args)
	if err != nil {
		writeError(w, 502, "mail_read_failed")
		return
	}
	result["ok"] = true
	result["sender"] = from
	result["peer"] = peer
	writeJSON(w, 200, result)
}

func (a *app) sendChannelMessage(w http.ResponseWriter, r *http.Request, id int64, from, peer string) {
	var input struct{ Subject, Body, ExpectedEmail, InReplyTo string }
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(&struct{}{}) != io.EOF || strings.ContainsAny(input.Subject, "\r\n\x00") ||
		len([]rune(input.Subject)) > 180 || strings.TrimSpace(input.Subject) == "" || len([]rune(input.Body)) > 20000 || strings.TrimSpace(input.Body) == "" ||
		(input.InReplyTo != "" && !replyID.MatchString(input.InReplyTo)) {
		writeError(w, 400, "invalid_message")
		return
	}
	if !strings.EqualFold(input.ExpectedEmail, peer) {
		writeError(w, 409, "channel_email_changed")
		return
	}
	lock := &outboundLocks[id%64]
	if !lock.TryLock() {
		writeError(w, 429, "mail_busy")
		return
	}
	defer lock.Unlock()
	mid := contractMailMessageID(from)
	reply := ""
	if input.InReplyTo != "" {
		reply = "In-Reply-To: " + input.InReplyTo + "\r\nReferences: " + input.InReplyTo + "\r\n"
	}
	raw := []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nReply-To: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: %s\r\n%sMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s", contractFromHeader(from), peer, from, mime.BEncoding.Encode("UTF-8", strings.TrimSpace(input.Subject)), time.Now().UTC().Format(time.RFC1123Z), mid, reply, base64MailBody([]byte(strings.ReplaceAll(strings.ReplaceAll(input.Body, "\r\n", "\n"), "\n", "\r\n")))))
	if err := sendContractRawEmail(r.Context(), peer, raw); err != nil {
		writeError(w, 502, "smtp_not_confirmed")
		return
	}
	// SMTP acceptance is final even if saving the sent copy later fails.
	_, err := platformMailbox(context.Background(), map[string]any{"folder": "sent", "append": raw, "id": mid})
	a.audit(currentUser(r).Email, "channel.mail_sent", "channel", id, marshalText(map[string]any{"messageId": mid, "copySaved": err == nil}), clientIP(r))
	writeJSON(w, 200, map[string]any{"ok": true, "copySaved": err == nil})
}

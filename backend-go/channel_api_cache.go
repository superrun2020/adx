package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"time"
)

// Identical public queries share one execution. The authenticated channel is
// part of the key and the database version invalidates reassigned sites.
func (a *app) serveChannelAPI(w http.ResponseWriter, r *http.Request, kind string) {
	w.Header().Set("Cache-Control", "private, no-store")
	channel, ok := a.channelAPIIdentity(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	scope, err := loadChannelAPIScope(ctx, a.db, intMap(channel, "id"))
	if err != nil {
		channelAPIError(w, 503, "channel_scope_unavailable")
		return
	}
	if a.reportCache == nil {
		a.runChannelAPI(w, r, kind, channel, scope)
		return
	}
	scopeHash := sha256.Sum256([]byte(marshalText(scope.sites)))
	key := "channel-api:" + strconv.FormatInt(intMap(channel, "id"), 10) + ":" + kind + ":" + time.Now().UTC().Format(time.DateOnly) + ":" + hex.EncodeToString(scopeHash[:]) + ":" + r.URL.Query().Encode()
	serveHit := func() (string, bool) {
		hit, version := a.reportCache.lookup(r.Context(), key)
		if hit == nil {
			return version, false
		}
		copyHeaders(w.Header(), hit.headers)
		w.Header().Set("Server-Timing", "app-cache;desc=hit;dur=0")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(hit.body)
		return version, true
	}
	if _, hit := serveHit(); hit {
		return
	}
	digest := sha256.Sum256([]byte(key))
	lock := &a.apiQueryLocks[int(digest[0])%len(a.apiQueryLocks)]
	waited := false
	for !lock.TryLock() {
		waited = true
		if sleepContext(ctx, 25*time.Millisecond) != nil {
			channelAPIError(w, 504, "query_timeout_reduce_date_range")
			return
		}
	}
	defer lock.Unlock()
	// A waiter must not reuse the old inventory after a reassignment.
	if waited {
		current, err := loadChannelAPIScope(ctx, a.db, intMap(channel, "id"))
		if err != nil || sha256.Sum256([]byte(marshalText(current.sites))) != scopeHash {
			w.Header().Set("Retry-After", "1")
			channelAPIError(w, 503, "channel_scope_changed_retry")
			return
		}
	}
	version, hit := serveHit()
	if hit {
		return
	}
	select {
	case a.apiQuerySlots <- struct{}{}:
		defer func() { <-a.apiQuerySlots }()
	case <-time.After(2 * time.Second):
		w.Header().Set("Retry-After", "3")
		channelAPIError(w, http.StatusServiceUnavailable, "server_busy_retry")
		return
	case <-r.Context().Done():
		return
	}
	recorder := httptest.NewRecorder()
	a.runChannelAPI(recorder, r, kind, channel, scope)
	result := recorder.Result()
	defer result.Body.Close()
	body := recorder.Body.Bytes()
	if result.StatusCode == http.StatusOK {
		var payload struct{ Code *int }
		if len(body) <= maxReportCacheBody && json.Unmarshal(body, &payload) == nil && payload.Code != nil && *payload.Code == 0 {
			a.reportCache.save(r.Context(), version, key, body, result.Header)
		}
	}
	copyHeaders(w.Header(), result.Header)
	w.WriteHeader(result.StatusCode)
	_, _ = w.Write(body)
}

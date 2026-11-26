package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"time"
)

// Identical public queries share one execution. The authenticated channel is
// part of the key and the database version invalidates reassigned sites.
func (a *app) serveChannelAPI(w http.ResponseWriter, r *http.Request, kind string) {
	channel, ok := a.channelAPIIdentity(w, r)
	if !ok {
		return
	}
	if a.reportCache == nil {
		a.runChannelAPI(w, r, kind, channel)
		return
	}
	key := "channel-api:" + strconv.FormatInt(intMap(channel, "id"), 10) + ":" + kind + ":" + r.URL.Query().Encode()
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
	lock.Lock()
	defer lock.Unlock()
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
	a.runChannelAPI(recorder, r, kind, channel)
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

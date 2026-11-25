package main

import (
	"net/http"
	"sync"
	"time"
)

type requestLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

const channelAPIRateLimit = 300

func newRequestLimiter() *requestLimiter { return &requestLimiter{hits: make(map[string][]time.Time)} }
func (l *requestLimiter) limited(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	old := l.hits[key]
	recent := old[:0]
	for _, at := range old {
		if now.Sub(at) < time.Minute {
			recent = append(recent, at)
		}
	}
	if len(recent) >= channelAPIRateLimit {
		l.hits[key] = recent
		return true
	}
	l.hits[key] = append(recent, now)
	if len(l.hits) > 5000 {
		for k, times := range l.hits {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= time.Minute {
				delete(l.hits, k)
			}
		}
	}
	return false
}
func channelAPIError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"code": status, "msg": message})
}

package main

import (
	"container/list"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"time"
)

const maxReportCacheBody = 512 << 10

type responseCache struct {
	mu      sync.Mutex
	db      *sql.DB
	conn    *sql.Conn
	version string
	entries map[string]*list.Element
	order   *list.List
}
type cachedResponse struct {
	key     string
	body    []byte
	headers http.Header
}

func newResponseCache(db *sql.DB) (*responseCache, error) {
	cache := &responseCache{db: db, entries: make(map[string]*list.Element), order: list.New()}
	if mysqlBackend {
		err := db.QueryRowContext(context.Background(), cacheVersionQuery).Scan(&cache.version)
		return cache, err
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		return nil, err
	}
	cache.conn = conn
	if err = conn.QueryRowContext(context.Background(), cacheVersionQuery).Scan(&cache.version); err != nil {
		conn.Close()
		return nil, err
	}
	return cache, nil
}

func (cache *responseCache) readVersion(ctx context.Context) (string, error) {
	var version string
	queryer := interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}(cache.db)
	if !mysqlBackend {
		queryer = cache.conn
	}
	err := queryer.QueryRowContext(ctx, cacheVersionQuery).Scan(&version)
	return version, err
}
func (cache *responseCache) close() {
	if cache != nil && cache.conn != nil {
		cache.conn.Close()
	}
}
func (a *app) invalidateReportCache() {
	if mysqlBackend {
		if _, err := a.db.Exec("UPDATE adx_storage_state SET revision=revision+1 WHERE id=2"); err != nil {
			log.Printf("report_cache_revision_failed: %v", err)
		}
	}
	cache := a.reportCache
	if cache == nil {
		return
	}
	cache.mu.Lock()
	cache.entries = make(map[string]*list.Element)
	cache.order.Init()
	cache.mu.Unlock()
}
func (cache *responseCache) lookup(ctx context.Context, key string) (*cachedResponse, string) {
	version, err := cache.readVersion(ctx)
	if err != nil {
		return nil, ""
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if version != cache.version {
		cache.version = version
		cache.entries = make(map[string]*list.Element)
		cache.order.Init()
	}
	element := cache.entries[key]
	if element == nil {
		return nil, version
	}
	cache.order.MoveToBack(element)
	// save takes ownership of an immutable copy. Hits only read these bytes and headers.
	return element.Value.(*cachedResponse), version
}
func (cache *responseCache) save(ctx context.Context, startVersion string, key string, body []byte, headers http.Header) {
	if startVersion == "" || len(body) > maxReportCacheBody {
		return
	}
	version, err := cache.readVersion(ctx)
	if err != nil {
		return
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if version != startVersion || version != cache.version {
		return
	}
	if element := cache.entries[key]; element != nil {
		cache.order.Remove(element)
	}
	entry := &cachedResponse{key: key, body: append([]byte(nil), body...), headers: headers.Clone()}
	cache.entries[key] = cache.order.PushBack(entry)
	if cache.order.Len() > 128 {
		old := cache.order.Front()
		delete(cache.entries, old.Value.(*cachedResponse).key)
		cache.order.Remove(old)
	}
}
func copyHeaders(target, source http.Header) {
	for key, values := range source {
		for _, value := range values {
			target.Add(key, value)
		}
	}
}
func (a *app) cachedReport(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.reportCache == nil {
			next(w, r)
			return
		}
		u := currentUser(r)
		uri := r.URL.Path
		if query := r.URL.Query().Encode(); query != "" {
			uri += "?" + query
		}
		key := strconv.FormatInt(u.ID, 10) + ":" + u.Role + ":" + strconv.FormatInt(u.ChannelID.Int64, 10) + ":" + uri
		hit, version := a.reportCache.lookup(r.Context(), key)
		serveHit := func(hit *cachedResponse) {
			copyHeaders(w.Header(), hit.headers)
			w.Header().Set("Server-Timing", "app-cache;desc=\"hit\";dur=0")
			w.WriteHeader(200)
			_, _ = w.Write(hit.body)
		}
		if hit != nil {
			serveHit(hit)
			return
		}
		digest := sha256.Sum256([]byte(key))
		lock := &a.apiQueryLocks[int(digest[0])%len(a.apiQueryLocks)]
		lock.Lock()
		defer lock.Unlock()
		if r.Context().Err() != nil {
			return
		}
		hit, version = a.reportCache.lookup(r.Context(), key)
		if hit != nil {
			serveHit(hit)
			return
		}
		select {
		case a.apiQuerySlots <- struct{}{}:
			defer func() { <-a.apiQuerySlots }()
		case <-r.Context().Done():
			return
		}
		started := time.Now()
		recorder := httptest.NewRecorder()
		next(recorder, r)
		response := recorder.Result()
		defer response.Body.Close()
		data := recorder.Body.Bytes()
		copyHeaders(w.Header(), response.Header)
		timing := w.Header().Get("Server-Timing")
		if timing != "" {
			timing += ","
		}
		w.Header().Set("Server-Timing", timing+"app-cache;desc=\"miss\";dur="+strconv.FormatFloat(float64(time.Since(started).Microseconds())/1000, 'f', 1, 64))
		if response.StatusCode == 200 && len(data) <= maxReportCacheBody {
			var body struct{ OK bool }
			if json.Unmarshal(data, &body) == nil && body.OK {
				a.reportCache.save(r.Context(), version, key, data, response.Header)
			}
		}
		w.WriteHeader(response.StatusCode)
		_, _ = w.Write(data)
	}
}

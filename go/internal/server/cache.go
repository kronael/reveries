package server

import (
	"sync"
	"time"
)

// CacheKeyPrefix marks every key the response cache stores.
const CacheKeyPrefix = "__mcache__"

// ResponseCacheKey builds the key of one request. Responses are cached per
// user, and every anonymous request shares one entry.
func ResponseCacheKey(url, username string) string {
	if username != "" {
		return CacheKeyPrefix + url + "user:" + username
	}
	return CacheKeyPrefix + url + "all"
}

type cacheEntry struct {
	body    string
	expires time.Time
}

// ResponseCache holds rendered responses for a fixed duration.
type ResponseCache struct {
	duration time.Duration
	now      func() time.Time

	mutex   sync.Mutex
	entries map[string]cacheEntry
}

// NewResponseCache builds a cache holding entries for the given seconds. A nil
// clock reads the wall clock.
func NewResponseCache(seconds float64, now func() time.Time) *ResponseCache {
	if now == nil {
		now = time.Now
	}
	return &ResponseCache{
		duration: time.Duration(seconds * float64(time.Second)),
		now:      now,
		entries:  map[string]cacheEntry{},
	}
}

// Get reports a stored response that has not expired.
func (cache *ResponseCache) Get(key string) (string, bool) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	entry, ok := cache.entries[key]
	if !ok {
		return "", false
	}
	if !cache.now().Before(entry.expires) {
		delete(cache.entries, key)
		return "", false
	}
	return entry.body, true
}

// Put stores a response. Only a successful response is worth keeping, which
// the caller decides.
func (cache *ResponseCache) Put(key, body string) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cache.entries[key] = cacheEntry{
		body:    body,
		expires: cache.now().Add(cache.duration),
	}
}

// Clear empties the cache, which the route does when the database changes.
func (cache *ResponseCache) Clear() {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cache.entries = map[string]cacheEntry{}
}

// Size reports how many entries are held.
func (cache *ResponseCache) Size() int {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	return len(cache.entries)
}

// CacheableStatus reports whether a response status is stored.
func CacheableStatus(status int) bool {
	return status == 200
}

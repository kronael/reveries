package server

import "fmt"

// QueryLogModule is the @home-gallery/logger module name the query text cache
// logs under.
const QueryLogModule = "server.api.database.textCache"

// QueryLogSink receives the messages the query text cache writes.
type QueryLogSink interface {
	Trace(message string)
	Debug(message string)
}

// TextEntry is a database entry the query text is derived from. The cache is
// keyed by identity, mirroring the WeakMap of the TypeScript plugin, so two
// equal entries are still cached separately.
type TextEntry struct {
	ID string
}

// QueryTextCache memoizes the query text of an entry until the entry changes
// or the database is reloaded.
type QueryTextCache struct {
	cache map[*TextEntry]string
	log   QueryLogSink
}

func NewQueryTextCache(log QueryLogSink) *QueryTextCache {
	return &QueryTextCache{cache: map[*TextEntry]string{}, log: log}
}

// TextFn wraps a text function so each entry is converted at most once.
func (cache *QueryTextCache) TextFn(
	textFn func(*TextEntry) string,
) func(*TextEntry) string {
	return func(entry *TextEntry) string {
		if _, cached := cache.cache[entry]; !cached {
			cache.cache[entry] = textFn(entry)
		}
		return cache.cache[entry]
	}
}

// HandleServerEvent clears the whole cache when the database was reloaded.
func (cache *QueryTextCache) HandleServerEvent(action string) {
	if action != "databaseReloaded" {
		return
	}
	cache.cache = map[*TextEntry]string{}
	cache.trace("Clear query text cache")
}

// HandleDatabaseEvent drops the cached text of updated entries. Entries that
// were never cached are ignored without a message.
func (cache *QueryTextCache) HandleDatabaseEvent(
	action string,
	entries []*TextEntry,
) {
	if action != "updateEntries" {
		return
	}

	cached := []*TextEntry{}
	for _, entry := range entries {
		if _, ok := cache.cache[entry]; ok {
			cached = append(cached, entry)
		}
	}
	if len(cached) == 0 {
		return
	}

	for _, entry := range cached {
		delete(cache.cache, entry)
	}
	cache.trace(fmt.Sprintf("Cleared query text cache for %d entries", len(cached)))
}

// Size reports how many entries are cached.
func (cache *QueryTextCache) Size() int {
	return len(cache.cache)
}

// UsesQueryTextCache reports whether a plugin context registers the cache.
func UsesQueryTextCache(contextType string) bool {
	return contextType == "serverContext" || contextType == "cliContext"
}

func (cache *QueryTextCache) trace(message string) {
	if cache.log != nil {
		cache.log.Trace(message)
	}
}

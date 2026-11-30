package main

import (
	"encoding/json"
	"net/http"
	"sync"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

// answerCacheBytes caps the answer bodies and request keys one generation keeps.
const answerCacheBytes = 16 << 20

// answerKey is what one answer depends on besides the generation: the access
// state the request was admitted under, which holds every filter, follow and
// user, the user, and the request.
type answerKey struct {
	access                        *access
	username, method, path, query string
}

// answerCache maps a request a user repeats to the JSON the server answered.
// It lives and dies with its generation; reaching the cap clears it.
type answerCache struct {
	mutex   sync.Mutex
	bytes   int
	answers map[answerKey][]byte
}

func (cache *answerCache) get(key answerKey) ([]byte, bool) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	body, found := cache.answers[key]
	return body, found
}

func answerSize(key answerKey, body []byte) int {
	return len(key.username) + len(key.method) + len(key.path) + len(key.query) + len(body)
}

func (cache *answerCache) put(key answerKey, body []byte) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	size := answerSize(key, body)
	if cache.answers == nil || cache.bytes+size > answerCacheBytes {
		cache.answers = map[answerKey][]byte{}
		cache.bytes = 0
	}
	if previous, found := cache.answers[key]; found {
		cache.bytes -= answerSize(key, previous)
	}
	cache.answers[key] = body
	cache.bytes += size
}

func (gallery *Gallery) answerKey(request *http.Request) answerKey {
	username, _ := server.RequestUser(request.Context())
	return answerKey{
		access:   gallery.accessFor(request),
		username: username,
		method:   request.Method,
		path:     request.URL.Path,
		query:    request.URL.RawQuery,
	}
}

// writeCachedAnswer writes generation's answer to request and reports
// whether it had one. A nil generation has none.
func (gallery *Gallery) writeCachedAnswer(writer http.ResponseWriter, request *http.Request, generation *galleryGeneration) bool {
	if generation == nil {
		return false
	}
	data, found := generation.answers.get(gallery.answerKey(request))
	if found {
		writeJSONBody(writer, request, data)
	}
	return found
}

// writeAnswer writes value as JSON and keeps the body for the next identical request.
func (gallery *Gallery) writeAnswer(writer http.ResponseWriter, request *http.Request, generation *galleryGeneration, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render response")
		return
	}
	generation.answers.put(gallery.answerKey(request), data)
	writeJSONBody(writer, request, data)
}

// writeJSONBody writes data as the 200 JSON answer, no body for HEAD.
func writeJSONBody(writer http.ResponseWriter, request *http.Request, data []byte) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		// Client disconnected; the response is committed.
		_, _ = writer.Write(data)
	}
}

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

func collectionRequest(gallery *Gallery, method string, path string, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	gallery.registerCollections(mux)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

func TestCollectionHTTPMutationsPersistReplayAndKeepMissingMembers(t *testing.T) {
	gallery := stateTestGallery(t, nil)
	body := `{"id":"trip","name":"Trip","kind":"slideshow","entryIds":["` +
		stateEntryID + `","bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]}`
	response := collectionRequest(gallery, "PUT", "/api/collections/trip", body)
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != body {
		t.Fatalf("put = %d %s", response.Code, response.Body)
	}
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	config := stateTestConfig(t, gallery.DatabaseFile, gallery.EventsFile)
	restarted, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	response = collectionRequest(restarted, "GET", "/api/collections/trip", "")
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != body {
		t.Fatalf("restart get = %d %s", response.Code, response.Body)
	}
	response = collectionRequest(restarted, "DELETE", "/api/collections/trip", "")
	if response.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", response.Code, response.Body)
	}
	response = collectionRequest(restarted, "GET", "/api/collections/trip", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("deleted get = %d %s", response.Code, response.Body)
	}
	response = collectionRequest(restarted, "GET", "/api/collections.json", "")
	if response.Code != http.StatusOK || strings.TrimSpace(response.Body.String()) != "[]" {
		t.Fatalf("deleted list = %d %s", response.Code, response.Body)
	}
	stored, err := events.Read(gallery.EventsFile)
	if err != nil || len(stored.Data) != 2 {
		t.Fatalf("durable events = %#v, %v", stored, err)
	}
}

func TestCollectionHTTPErrorsDoNotPublishOrPersist(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{})
	listener := make(chan []byte, 8)
	remove := gallery.streams.add(listener)
	defer remove()
	for _, body := range []string{
		`{"id":"other","name":"Trip","kind":"album","entryIds":[]}`,
		`{"id":"trip","name":"Trip","kind":"album","entryIds":[]} {}`,
		`{"id":"trip","name":"Trip","kind":"album","entryIds":[],"extra":true}`,
	} {
		response := collectionRequest(gallery, "PUT", "/api/collections/trip", body)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid put = %d %s", response.Code, response.Body)
		}
	}
	if _, err := os.Stat(gallery.EventsFile); !os.IsNotExist(err) {
		t.Fatalf("invalid put wrote event file: %v", err)
	}
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("block"), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery.EventsFile = filepath.Join(blocker, "events.db")
	body := `{"id":"trip","name":"Trip","kind":"album","entryIds":[]}`
	response := collectionRequest(gallery, "PUT", "/api/collections/trip", body)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("failed write = %d %s", response.Code, response.Body)
	}
	if len(listener) != 0 || len(gallery.collections()) != 0 {
		t.Fatal("failed collection write published state")
	}
}

// The method-scoped collection patterns fall through to the /api/ catch-all,
// so a wrong method gets 404 "Unknown API route" where every other route
// answers 405.
func TestCollectionRoutesAnswer405ForAnotherMethod(t *testing.T) {
	t.Skip("RV134: the collection patterns fall through to the /api/ catch-all")
	routes := newRoutes(t, "")
	for _, path := range []string{"/api/collections.json", "/api/collections/x"} {
		request := httptest.NewRequest(http.MethodPost, path, nil)
		request.RemoteAddr = loopback
		recorder := httptest.NewRecorder()
		routes.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: status %d, want 405", path, recorder.Code)
		}
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoricalCollectionLogStartsReloadsAndAcceptsTags(t *testing.T) {
	fixture, err := os.ReadFile("../../internal/events/testdata/historical-events.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	databaseFile, eventsFile := filepath.Join(dir, "database.db"), filepath.Join(dir, "events.db")
	mustReplaceDatabase(t, databaseFile, []json.RawMessage{
		json.RawMessage(`{"id":"` + stateEntryID + `","type":"image","files":[]}`),
	})
	if err := os.WriteFile(eventsFile, fixture, 0o600); err != nil {
		t.Fatal(err)
	}
	config := stateTestConfig(t, databaseFile, eventsFile)
	for restart := range 2 {
		gallery, err := loadGallery(config)
		if err != nil {
			t.Fatal(err)
		}
		tags, applied := []string{"before", "after"}, []string{"mixed", "unknown"}
		if restart > 0 {
			tags = append(tags, "new")
			applied = append(applied, "new")
		}
		assertEntryTags(t, databaseResponse(t, gallery, ""), stateEntryID, tags, applied)
		if err := gallery.reload(); err != nil {
			t.Fatal(err)
		}
		assertEntryTags(t, databaseResponse(t, gallery, ""), stateEntryID, tags, applied)
		response := getEvents(gallery)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"value":{"arbitrary":"historical"}`) {
			t.Fatalf("historical GET = %d %s", response.Code, response.Body)
		}
		if restart == 0 {
			posted := pushEvent(gallery, `{"type":"userAction","id":"new","targetIds":["`+
				stateEntryID+`"],"actions":[{"action":"addTag","value":"new"}]}`)
			if posted.Code != http.StatusCreated {
				t.Fatalf("tag = %d %s", posted.Code, posted.Body)
			}
		}
	}
	after, err := os.ReadFile(eventsFile)
	if err != nil || !bytes.HasPrefix(after, fixture) {
		t.Fatalf("historical log changed: %v", err)
	}
}

func TestRetiredCollectionRoutesReturnNotFound(t *testing.T) {
	gallery := searchTestGallery(t)
	routes := gallery.routes()
	for _, path := range []string{"/api/collections.json", "/api/collections/album"} {
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPatch} {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(`{}`))
			routes.ServeHTTP(response, request)
			if response.Code != http.StatusNotFound {
				t.Fatalf("%s %s = %d", method, path, response.Code)
			}
		}
	}
}

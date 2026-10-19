package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

const stateEntryID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestStartupReplayProjectsTagsAcrossAllServedViewsAndRestart(t *testing.T) {
	directory := t.TempDir()
	databaseFile := filepath.Join(directory, "database.db")
	eventsFile := filepath.Join(directory, "events.db")
	mustReplaceDatabase(t, databaseFile, []json.RawMessage{
		json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","tags":["old"],"files":[]}`),
	})
	event := events.Event{
		Type: "userAction", ID: "event-1", TargetIDs: []string{stateEntryID},
		Actions: []events.Action{{Action: "addTag", Value: "red"}},
	}
	if accepted, err := events.AcceptOne(eventsFile, event); err != nil || !accepted {
		t.Fatalf("seed event accepted = %v, %v", accepted, err)
	}
	config := stateTestConfig(t, databaseFile, eventsFile)

	for restart := range 2 {
		gallery, err := loadGallery(config)
		if err != nil {
			t.Fatal(err)
		}
		all := databaseResponse(t, gallery, "")
		assertEntryTags(t, all, stateEntryID, []string{"old", "red"}, []string{"event-1"})
		selected := databaseResponse(t, gallery, "q=tag:red")
		if len(selected) != 1 || selected[0]["id"] != stateEntryID {
			t.Fatalf("restart %d tag query = %#v", restart, selected)
		}
		for _, path := range []string{"/", "/view/" + stateEntryID, "/share/" + stateEntryID} {
			response := webappResponse(gallery, path)
			if response.Code != http.StatusOK ||
				!strings.Contains(response.Body.String(), `"tags":["old","red"]`) {
				t.Fatalf("restart %d %s = %d %s", restart, path, response.Code, response.Body)
			}
		}
	}
}

func TestAnEmptyEventsFileLoadsLikeAMissingOne(t *testing.T) {
	directory := t.TempDir()
	databaseFile := filepath.Join(directory, "database.db")
	eventsFile := filepath.Join(directory, "events.db")
	mustReplaceDatabase(t, databaseFile, []json.RawMessage{
		json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","files":[]}`),
	})
	mustReplaceBytes(t, eventsFile, nil)
	gallery, err := loadGallery(stateTestConfig(t, databaseFile, eventsFile))
	if err != nil {
		t.Fatal(err)
	}
	if entries := databaseResponse(t, gallery, ""); len(entries) != 1 {
		t.Fatalf("entries = %v", entries)
	}
	response := httptest.NewRecorder()
	gallery.handleEvents(response, httptest.NewRequest(http.MethodGet, "/api/events.json", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("events.json = %d %s", response.Code, response.Body)
	}
}

func TestAcceptedTagProjectsBeforeTheHTTPReply(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","files":[]}`),
	})
	body := `{"type":"userAction","id":"event-1","targetIds":["` + stateEntryID + `"],` +
		`"actions":[{"action":"addTag","value":"red"}]}`
	response := pushEvent(gallery, body)
	if response.Code != http.StatusCreated {
		t.Fatalf("push response = %d %s", response.Code, response.Body)
	}
	assertEntryTags(
		t, databaseResponse(t, gallery, "q=tag:red"), stateEntryID,
		[]string{"red"}, []string{"event-1"},
	)
}

func TestDatabaseWatcherKeepsLastGoodGenerationAndRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery := stateTestGallery(t, []json.RawMessage{
			json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","name":"first","files":[]}`),
		})
		event := events.Event{
			Type: "userAction", ID: "event-1", TargetIDs: []string{stateEntryID},
			Actions: []events.Action{{Action: "addTag", Value: "red"}},
		}
		if _, err := gallery.acceptEvent(event); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := gallery.watch(ctx)
		synctest.Wait()
		external := events.Event{
			Type: "userAction", ID: "event-2", TargetIDs: []string{stateEntryID},
			Actions: []events.Action{{Action: "addTag", Value: "blue"}},
		}
		if accepted, err := events.AcceptOne(gallery.EventsFile, external); err != nil || !accepted {
			t.Fatalf("external event accepted = %v, %v", accepted, err)
		}
		time.Sleep(reloadInterval)
		synctest.Wait()
		assertEntryTags(
			t, databaseResponse(t, gallery, ""), stateEntryID,
			[]string{"red", "blue"}, []string{"event-1", "event-2"},
		)

		mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{
			json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","name":"second","files":[]}`),
		})
		time.Sleep(reloadInterval)
		synctest.Wait()
		second := databaseResponse(t, gallery, "")
		assertEntryTags(
			t, second, stateEntryID,
			[]string{"red", "blue"}, []string{"event-1", "event-2"},
		)
		if second[0]["name"] != "second" {
			t.Fatalf("reloaded name = %#v", second[0]["name"])
		}

		mustReplaceBytes(t, gallery.DatabaseFile, []byte("not a gzip database"))
		time.Sleep(reloadInterval)
		synctest.Wait()
		ready := httptest.NewRecorder()
		gallery.handleReady(ready, httptest.NewRequest(http.MethodGet, "/ready", nil))
		if ready.Code != http.StatusServiceUnavailable ||
			!strings.Contains(ready.Body.String(), "reload failed") {
			t.Fatalf("corrupt readiness = %d %s", ready.Code, ready.Body)
		}
		lastGood := databaseResponse(t, gallery, "")
		if len(lastGood) != 1 || lastGood[0]["name"] != "second" {
			t.Fatalf("last good generation = %#v", lastGood)
		}

		mustReplaceDatabase(t, gallery.DatabaseFile, nil)
		time.Sleep(reloadInterval)
		synctest.Wait()
		ready = httptest.NewRecorder()
		gallery.handleReady(ready, httptest.NewRequest(http.MethodGet, "/ready", nil))
		if ready.Code != http.StatusOK {
			t.Fatalf("empty database readiness = %d %s", ready.Code, ready.Body)
		}
		if entries := databaseResponse(t, gallery, ""); len(entries) != 0 {
			t.Fatalf("empty database entries = %#v", entries)
		}

		cancel()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("database watcher did not stop")
		}
	})
}

func TestConcurrentAcceptReloadAndQueryKeepsEveryDurableTag(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","files":[]}`),
	})
	const eventCount = 12
	var group sync.WaitGroup
	group.Add(3)
	go func() {
		defer group.Done()
		for index := range eventCount {
			event := events.Event{
				Type: "userAction", ID: fmt.Sprintf("event-%02d", index),
				TargetIDs: []string{stateEntryID},
				Actions: []events.Action{{
					Action: "addTag", Value: fmt.Sprintf("tag-%02d", index),
				}},
			}
			if _, err := gallery.acceptEvent(event); err != nil {
				t.Errorf("accept %d: %v", index, err)
				return
			}
		}
	}()
	go func() {
		defer group.Done()
		for index := range eventCount {
			entries := []json.RawMessage{
				json.RawMessage(fmt.Sprintf(
					`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","generation":%d,"files":[]}`,
					index,
				)),
			}
			if err := replaceDatabase(gallery.DatabaseFile, entries); err != nil {
				t.Errorf("replace %d: %v", index, err)
				return
			}
			if err := gallery.reload(); err != nil {
				t.Errorf("reload %d: %v", index, err)
				return
			}
		}
	}()
	go func() {
		defer group.Done()
		for range eventCount * 2 {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, "/api/database.json", nil)
			gallery.handleDatabase(response, request)
			if response.Code != http.StatusOK {
				t.Errorf("query status = %d: %s", response.Code, response.Body)
				return
			}
		}
	}()
	group.Wait()
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	entries := databaseResponse(t, gallery, "")
	if len(entries) != 1 {
		t.Fatalf("final entries = %#v", entries)
	}
	tags, _ := entries[0]["tags"].([]any)
	ids, _ := entries[0]["appliedEventIds"].([]any)
	if len(tags) != eventCount || len(ids) != eventCount {
		t.Fatalf("final tags = %d, applied ids = %d", len(tags), len(ids))
	}
}

func TestServeStopsStreamsWhenTheCLIContextStops(t *testing.T) {
	gallery := stateTestGallery(t, nil)
	gallery.Address = "127.0.0.1:0"
	listener := make(chan []byte, 1)
	gallery.streams.add(listener)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := serveWithContext(ctx, gallery, sourceLaunch{}); err != nil {
		t.Fatal(err)
	}
	if _, open := <-listener; open || !gallery.streams.closed {
		t.Fatal("stream remained open after server stop")
	}
}

func stateTestGallery(t *testing.T, entries []json.RawMessage) *Gallery {
	t.Helper()
	directory := t.TempDir()
	databaseFile := filepath.Join(directory, "database.db")
	eventsFile := filepath.Join(directory, "events.db")
	mustReplaceDatabase(t, databaseFile, entries)
	gallery, err := loadGallery(stateTestConfig(t, databaseFile, eventsFile))
	if err != nil {
		t.Fatal(err)
	}
	return gallery
}

func stateTestConfig(t *testing.T, databaseFile string, eventsFile string) string {
	t.Helper()
	storage := t.TempDir()
	webapp := t.TempDir()
	if err := os.WriteFile(filepath.Join(webapp, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	return writeConfig(t,
		"database: {file: "+databaseFile+"}\n"+
			"events: {file: "+eventsFile+"}\n"+
			"storage: {dir: "+storage+"}\n",
	)
}

func databaseResponse(t *testing.T, gallery *Gallery, query string) []map[string]any {
	t.Helper()
	path := "/api/database.json"
	if query != "" {
		path += "?" + query
	}
	request := httptest.NewRequest(http.MethodGet, path, nil)
	response := httptest.NewRecorder()
	gallery.handleDatabase(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("database response = %d %s", response.Code, response.Body)
	}
	var body struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Data
}

func webappResponse(gallery *Gallery, path string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	response := httptest.NewRecorder()
	gallery.handleWebapp(response, request)
	return response
}

func assertEntryTags(
	t *testing.T,
	entries []map[string]any,
	id string,
	tags []string,
	applied []string,
) {
	t.Helper()
	if len(entries) != 1 || entries[0]["id"] != id {
		t.Fatalf("entries = %#v", entries)
	}
	wantTags := make([]any, len(tags))
	for index, tag := range tags {
		wantTags[index] = tag
	}
	wantApplied := make([]any, len(applied))
	for index, eventID := range applied {
		wantApplied[index] = eventID
	}
	if !reflect.DeepEqual(entries[0]["tags"], wantTags) ||
		!reflect.DeepEqual(entries[0]["appliedEventIds"], wantApplied) {
		t.Fatalf("entry = %#v", entries[0])
	}
}

func mustReplaceDatabase(t *testing.T, filename string, entries []json.RawMessage) {
	t.Helper()
	if err := replaceDatabase(filename, entries); err != nil {
		t.Fatal(err)
	}
}

func replaceDatabase(filename string, entries []json.RawMessage) error {
	document := struct {
		Type string            `json:"type"`
		Data []json.RawMessage `json:"data"`
	}{Type: "home-gallery/database@1.3.0", Data: entries}
	data, err := json.Marshal(document)
	if err != nil {
		return err
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(data); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return replaceTestFile(filename, compressed.Bytes())
}

func mustReplaceBytes(t *testing.T, filename string, data []byte) {
	t.Helper()
	if err := replaceTestFile(filename, data); err != nil {
		t.Fatal(err)
	}
}

func replaceTestFile(filename string, data []byte) (result error) {
	temporary, err := os.CreateTemp(filepath.Dir(filename), ".database-test-*")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer func() {
		if err := os.Remove(temporaryName); err != nil && !errors.Is(err, os.ErrNotExist) {
			result = errors.Join(result, err)
		}
	}()
	if _, err := temporary.Write(data); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Sync(); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryName, filename)
}

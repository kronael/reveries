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
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/export"
	"github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const stateEntryID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func personTestGallery(t *testing.T, tags [][]string) *Gallery {
	t.Helper()
	var raw []json.RawMessage
	for i := range 6 {
		entry := peopleEntry(t, i+1, peopleFace(peopleModel, float64(i)/10, 0.2, 0.2))
		entry.Fields["date"] = "2024-01-01T00:00:00Z"
		entry.Fields["files"] = []map[string]any{{
			"index": "photos", "filename": fmt.Sprintf("%d.jpg", i+1),
		}}
		if i < len(tags) {
			entry.Fields["tags"] = tags[i]
		}
		data, err := json.Marshal(entry.Fields)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, data)
	}
	return stateTestGallery(t, raw)
}

func postPersonTag(t *testing.T, gallery *Gallery, eventID, action, name string, member int) {
	t.Helper()
	data, err := json.Marshal(events.Event{
		Type: "userAction", ID: eventID,
		TargetIDs: []string{fmt.Sprintf("%040x", member)},
		Actions:   []events.Action{{Action: action, Value: name}},
	})
	if err != nil {
		t.Fatal(err)
	}
	response := pushEvent(gallery, string(data))
	if response.Code != http.StatusCreated {
		t.Fatalf("push = %d %s", response.Code, response.Body)
	}
}

func assertPersonCount(t *testing.T, gallery *Gallery, name string, count int) {
	t.Helper()
	var page searchPage
	path := "/api/search.json?q=" + url.QueryEscape(`tag:"person/`+name+`"`)
	searchResponse(t, gallery, path, &page)
	if page.Total != count {
		t.Fatalf("person/%s count = %d, want %d", name, page.Total, count)
	}
}

func TestNamingOnePhotoNamesTheGroup(t *testing.T) {
	gallery := personTestGallery(t, nil)
	postPersonTag(t, gallery, "name", "addTag", "person/Anna", 1)
	assertPersonCount(t, gallery, "Anna", 6)
	const sixth = "0000000000000000000000000000000000000006"
	var entry map[string]any
	searchResponse(t, gallery, "/api/entry/"+sixth, &entry)
	assertEntryTags(t, []map[string]any{entry}, sixth, []string{"person/Anna"},
		[]string{"person/0000000000000000000000000000000000000001.0"})
	var source struct {
		Data []events.Event `json:"data"`
	}
	searchResponse(t, gallery, "/api/events.json", &source)
	if len(source.Data) != 1 || source.Data[0].ID != "name" {
		t.Fatalf("stored events = %+v", source.Data)
	}
	var suggested suggestions
	searchResponse(t, gallery, "/api/suggest.json", &suggested)
	if !reflect.DeepEqual(suggested.Recent, []string{"person/Anna"}) {
		t.Fatalf("recent = %v", suggested.Recent)
	}
	root := t.TempDir()
	for i := range 6 {
		filename := filepath.Join(root, fmt.Sprintf("%d.jpg", i+1))
		if err := os.WriteFile(filename, []byte("photo"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(t.TempDir(), "photos.idx")
	if err := index.Write(indexFile, index.File{
		Type: index.Type, Base: root, Data: []index.Entry{},
	}); err != nil {
		t.Fatal(err)
	}
	result, err := export.ExportMeta(export.MetaOptions{
		DatabaseFile: gallery.DatabaseFile, EventsFile: gallery.EventsFile,
		IndexFiles: []string{indexFile},
	})
	if err != nil || result.Selected != 1 || result.Written != 1 {
		t.Fatalf("export = %+v, %v", result, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "1.jpg.xmp"))
	if err != nil || !strings.Contains(string(data), "person/Anna") {
		t.Fatalf("named sidecar = %s, %v", data, err)
	}
	for i := 2; i <= 6; i++ {
		_, err := os.Stat(filepath.Join(root, fmt.Sprintf("%d.jpg.xmp", i)))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("derived sidecar %d: %v", i, err)
		}
	}
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	assertPersonCount(t, gallery, "Anna", 6)
}

func TestARemovedDerivedNameStaysRemoved(t *testing.T) {
	gallery := personTestGallery(t, nil)
	postPersonTag(t, gallery, "name", "addTag", "person/Anna", 1)
	assertPersonCount(t, gallery, "Anna", 6)
	postPersonTag(t, gallery, "remove", "removeTag", "person/Anna", 6)
	assertPersonCount(t, gallery, "Anna", 5)
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	assertPersonCount(t, gallery, "Anna", 5)
}

func TestATieLeavesAGroupUnnamed(t *testing.T) {
	gallery := personTestGallery(t, [][]string{
		{"person/Anna"}, {"person/Anna"}, {"person/Bob"}, {"person/Bob"},
	})
	assertPersonCount(t, gallery, "Anna", 2)
	assertPersonCount(t, gallery, "Bob", 2)
	postPersonTag(t, gallery, "name", "addTag", "person/Anna", 5)
	assertPersonCount(t, gallery, "Anna", 6)
	assertPersonCount(t, gallery, "Bob", 2)
}

func TestSpellingFollowsTheMajority(t *testing.T) {
	gallery := personTestGallery(t, [][]string{
		{"person/anna"}, {"person/Anna"}, {"person/Anna"},
	})
	assertPersonCount(t, gallery, "Anna", 6)
	const sixth = "0000000000000000000000000000000000000006"
	var entry map[string]any
	searchResponse(t, gallery, "/api/entry/"+sixth, &entry)
	assertEntryTags(t, []map[string]any{entry}, sixth, []string{"person/Anna"},
		[]string{"person/0000000000000000000000000000000000000001.0"})
}

func TestNamingLatency(t *testing.T) {
	if os.Getenv("REVERIES_LATENCY") != "1" {
		t.Skip("set REVERIES_LATENCY=1 to measure 1000 named groups")
	}
	var raw []json.RawMessage
	var source []events.Event
	for group := range 1000 {
		for member := range 3 {
			entry := peopleEntry(t, group*3+member+1,
				peopleFace(peopleModel+fmt.Sprint(group), 0, 0.2, 0.2))
			raw = append(raw, entry.Raw())
			if member == 0 {
				source = append(source, events.Event{
					Type: "userAction", ID: fmt.Sprintf("name-%d", group),
					TargetIDs: []string{entryID(entry)},
					Actions: []events.Action{{
						Action: "addTag", Value: fmt.Sprintf("person/Name %d", group),
					}},
				})
			}
		}
	}
	gallery := stateTestGallery(t, raw)
	for len(gallery.faces.waiting) > 0 {
		if _, err := gallery.groupWaitingFaces(); err != nil {
			t.Fatal(err)
		}
	}
	if err := events.Append(gallery.EventsFile, source); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := gallery.reloadEventsLocked(); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	t.Logf("1000 named groups, two projections: %s", elapsed)
	if elapsed > 5*time.Second {
		t.Errorf("two projections %s exceeds 5s", elapsed)
	}
	generation := gallery.snapshot()
	if len(generation.groups) != 1000 || len(generation.events) != 1000 {
		t.Fatalf("groups = %d, stored events = %d",
			len(generation.groups), len(generation.events))
	}
	for _, entry := range generation.entries {
		if tags := stringValues(entry.Fields["tags"]); len(tags) != 1 {
			t.Fatalf("entry %s tags = %v", entryID(entry), tags)
		}
	}
}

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
		for _, path := range []string{"/", "/view/" + stateEntryID} {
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
		visit(t, gallery)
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

func TestReloadKeepsTheEntriesThatDidNotChange(t *testing.T) {
	gallery := newGallery(t, "")
	gallery.DatabaseFile = filepath.Join(t.TempDir(), "database.db")
	same, before := json.RawMessage(`{"id":"same"}`), json.RawMessage(`{"id":"other","width":1}`)
	mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{same, before})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	old := gallery.snapshot().baseEntries
	mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{json.RawMessage(`{"id":"other","width":2}`), same})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	current := gallery.snapshot().baseEntries
	if len(current) != 2 || current[1] != old[0] {
		t.Error("the unchanged entry was decoded again")
	}
	if width := current[0].Fields["width"]; width != float64(2) {
		t.Errorf("width = %v, want 2", width)
	}
}

func TestFailedReloadKeepsNothingOfTheRefusedDatabase(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{json.RawMessage(`{"id":"served"}`)})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{json.RawMessage(`{"id":"refused"}`)})
	if err := os.WriteFile(gallery.EventsFile, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := gallery.reload(); err == nil {
		t.Fatal("the reload accepted damaged events")
	}
	for _, entry := range gallery.storedEntries {
		if entryID(entry) != "served" {
			t.Errorf("the entry %s stayed in memory", entryID(entry))
		}
	}
}

func TestDatabaseAnswerIsTheMarshalledBody(t *testing.T) {
	raw := []json.RawMessage{
		json.RawMessage(`{"id":"1","title":"a <b> & c","tags":["family"],"appliedEventIds":["x"],"semanticEmbedding":{"data":[0.5,1e-7]}}`),
		json.RawMessage(`{"id":"2",  "width":1.50}`),
	}
	gallery := stateTestGallery(t, raw)
	header := gallery.snapshot().header
	for name, test := range map[string]struct {
		path          string
		offset, limit int
		entries       []any
	}{
		"whole": {"/api/database.json", 0, 0, []any{raw[0], raw[1]}},
		"page":  {"/api/database.json?offset=1&limit=1", 1, 1, []any{raw[1]}},
		"empty": {"/api/database.json?offset=2&limit=1", 2, 1, []any{}},
	} {
		t.Run(name, func(t *testing.T) {
			want, err := json.Marshal(server.DatabaseResponseBody(header, test.entries, test.offset, test.limit, test.limit > 0))
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			gallery.handleDatabase(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != http.StatusOK || response.Body.String() != string(want) {
				t.Errorf("answer = %d %s, want %s", response.Code, response.Body, want)
			}
		})
	}
}

func readDatabase(file string) (*common.JSObject, []*query.Entry, error) {
	header, entries, _, err := loadDatabase(file, nil)
	return header, entries, err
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

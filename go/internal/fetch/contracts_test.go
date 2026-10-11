package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

func TestOnceRejectsSelfSignedTLSUnlessInsecure(t *testing.T) {
	preview := "25/d7/image-preview-128.jpg"
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0",
				"data": []any{map[string]any{
					"id": "25d7b73", "date": "2018-01-10T10:39:53.790Z",
					"files": []any{map[string]any{
						"index": "remote", "filename": "photo.jpg",
					}},
					"previews": []string{preview},
				}},
			})
		case "/files/" + preview:
			_, _ = writer.Write([]byte("preview-128"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	storageDir := filepath.Join(root, "storage")
	options := Options{
		ServerURL: server.URL, DatabaseFile: databaseFile, StorageDir: storageDir,
	}
	if _, err := Once(context.Background(), options); err == nil {
		t.Fatal("self-signed TLS fetch succeeded without insecure mode")
	}
	if _, err := os.Stat(databaseFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("database exists after rejected TLS: %v", err)
	}
	options.Insecure = true
	result, err := Once(context.Background(), options)
	if err != nil || result.Entries != 1 || result.Downloaded != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	data, err := os.ReadFile(filepath.Join(storageDir, filepath.FromSlash(preview)))
	if err != nil || string(data) != "preview-128" {
		t.Fatalf("preview=%q err=%v", data, err)
	}
}

func TestOnceSkipsUnavailableInvalidAndIncompatibleEvents(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "absent", status: http.StatusNotFound},
		{name: "invalid JSON", status: http.StatusOK, body: "not-json"},
		{
			name: "incompatible type", status: http.StatusOK,
			body: `{"type":"home-gallery/events@2.0","data":[]}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch request.URL.Path {
				case "/api/database.json":
					writeFetchJSON(t, writer, map[string]any{
						"type": "home-gallery/database@1.3.0",
						"data": []any{map[string]any{
							"id": "remote", "date": "2026-01-01",
							"files": []any{}, "previews": []any{},
						}},
					})
				case "/api/events.json":
					writer.WriteHeader(test.status)
					_, _ = writer.Write([]byte(test.body))
				default:
					http.NotFound(writer, request)
				}
			}))
			defer server.Close()

			root := t.TempDir()
			eventsFile := filepath.Join(root, "events.db")
			localEvent := events.Event{
				Type: "userAction", ID: "local", TargetIDs: []string{"remote"},
				Actions: []events.Action{{Action: "addTag", Value: "world"}},
			}
			if err := events.Write(eventsFile, []events.Event{localEvent}); err != nil {
				t.Fatal(err)
			}
			result, err := Once(context.Background(), Options{
				ServerURL: server.URL, DatabaseFile: filepath.Join(root, "database.db"),
				EventsFile: eventsFile, StorageDir: filepath.Join(root, "storage"),
			})
			if err != nil || result.Entries != 1 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			stored, err := events.Read(eventsFile)
			if err != nil || len(stored.Data) != 1 || stored.Data[0].ID != "local" {
				t.Fatalf("events=%+v err=%v", stored.Data, err)
			}
		})
	}
}

func TestOnceMergesRemoteEventsWithoutDuplicates(t *testing.T) {
	remoteEvent := events.Event{
		Type: "userAction", ID: "remote", TargetIDs: []string{"media"},
		Actions: []events.Action{{Action: "addTag", Value: "hello"}},
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "data": []any{},
			})
		case "/api/events.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": events.HeaderType, "data": []events.Event{remoteEvent},
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	eventsFile := filepath.Join(root, "events.db")
	localEvent := events.Event{
		Type: "userAction", ID: "local", TargetIDs: []string{"media"},
		Actions: []events.Action{{Action: "addTag", Value: "world"}},
	}
	if err := events.Write(eventsFile, []events.Event{localEvent}); err != nil {
		t.Fatal(err)
	}
	options := Options{
		ServerURL: server.URL, DatabaseFile: filepath.Join(root, "database.db"),
		EventsFile: eventsFile, StorageDir: filepath.Join(root, "storage"),
	}
	for range 2 {
		if _, err := Once(context.Background(), options); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := events.Read(eventsFile)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, event := range stored.Data {
		ids = append(ids, event.ID)
	}
	if want := []string{"remote", "local"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("event ids=%v, want %v", ids, want)
	}
}

func TestOnceFetchesExactSnapshotAndQuerySelection(t *testing.T) {
	firstPreview := "25/d7/image-preview-128.jpg"
	secondPreview := "96/41/image-preview-1920.jpg"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			entries := []any{
				map[string]any{
					"id": "25d7b73", "date": "2018-01-10T10:39:53.790Z",
					"files": []any{map[string]any{
						"index": "remote", "filename": "first.jpg",
					}},
					"previews": []string{firstPreview},
				},
				map[string]any{
					"id": "96419bb", "date": "2019-01-10T10:39:53.790Z",
					"tags": []string{"hello"},
					"files": []any{map[string]any{
						"index": "remote", "filename": "second.jpg",
					}},
					"previews": []string{secondPreview},
				},
			}
			if request.URL.Query().Get("q") == "hello" {
				entries = entries[1:]
			}
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "data": entries,
			})
		case "/api/events.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": events.HeaderType,
				"data": []events.Event{{
					Type: "userAction", ID: "hello", TargetIDs: []string{"96419bb"},
					Actions: []events.Action{{Action: "addTag", Value: "hello"}},
				}},
			})
		case "/files/" + firstPreview:
			_, _ = writer.Write([]byte("preview-128"))
		case "/files/" + secondPreview:
			_, _ = writer.Write([]byte("preview-1920"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	t.Run("full snapshot", func(t *testing.T) {
		root := t.TempDir()
		result, err := Once(context.Background(), Options{
			ServerURL: server.URL, DatabaseFile: filepath.Join(root, "database.db"),
			EventsFile: filepath.Join(root, "events.db"),
			StorageDir: filepath.Join(root, "storage"),
		})
		if err != nil || result.Entries != 2 || result.Downloaded != 2 {
			t.Fatalf("result=%+v err=%v", result, err)
		}
		for filename, want := range map[string]string{
			firstPreview: "preview-128", secondPreview: "preview-1920",
		} {
			data, err := os.ReadFile(filepath.Join(root, "storage", filepath.FromSlash(filename)))
			if err != nil || string(data) != want {
				t.Fatalf("%s=%q err=%v", filename, data, err)
			}
		}
	})

	t.Run("query selection", func(t *testing.T) {
		root := t.TempDir()
		result, err := Once(context.Background(), Options{
			ServerURL: server.URL, Query: "hello",
			DatabaseFile: filepath.Join(root, "database.db"),
			EventsFile:   filepath.Join(root, "events.db"),
			StorageDir:   filepath.Join(root, "storage"),
		})
		if err != nil || result.Entries != 1 || result.Downloaded != 1 {
			t.Fatalf("result=%+v err=%v", result, err)
		}
		entries := readFetchMaps(t, filepath.Join(root, "database.db"))
		if len(entries) != 1 || entries[0]["id"] != "96419bb" {
			t.Fatalf("entries=%#v", entries)
		}
		if _, exists := entries[0]["textCache"]; exists {
			t.Fatalf("textCache=%#v", entries[0]["textCache"])
		}
		if _, err := os.Stat(filepath.Join(root, "storage", "25")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("excluded preview tree exists: %v", err)
		}
		stored, err := events.Read(filepath.Join(root, "events.db"))
		if err != nil || len(stored.Data) != 1 || stored.Data[0].ID != "hello" {
			t.Fatalf("events=%+v err=%v", stored.Data, err)
		}
	})
}

func TestOnceDeleteLocalRemovesEntriesExcludedByQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/database.json" {
			http.NotFound(writer, request)
			return
		}
		if request.URL.Query().Get("q") != "hello" {
			t.Errorf("query=%q", request.URL.RawQuery)
		}
		writeFetchJSON(t, writer, map[string]any{
			"type": "home-gallery/database@1.3.0",
			"data": []any{map[string]any{
				"id": "keep", "date": "2026-02-01",
				"files": []any{map[string]any{
					"index": "remote", "filename": "keep.jpg",
				}},
				"previews": []any{},
			}},
		})
	}))
	defer server.Close()

	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	writeFetchDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"keep-old","date":"2026-01-01","files":[{"index":"remote","filename":"keep.jpg"}],"previews":[]},{"id":"drop","date":"2025-01-01","files":[{"index":"remote","filename":"drop.jpg"}],"previews":[]}]}`)
	result, err := Once(context.Background(), Options{
		ServerURL: server.URL, Query: "hello", DeleteLocal: true,
		DatabaseFile: databaseFile, StorageDir: filepath.Join(root, "storage"),
	})
	if err != nil || result.Entries != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	entries := readFetchEntries(t, databaseFile)
	if len(entries) != 1 || entries[0].ID != "keep" {
		t.Fatalf("entries=%+v", entries)
	}
}

func TestOnceForceDownloadOnlyReplacesSelectedPreview(t *testing.T) {
	selectedPreview := "25/d7/image-preview-1920.jpg"
	excludedPreview := "96/41/image-preview-1920.jpg"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			if request.URL.Query().Get("q") != "25d7b73" {
				t.Errorf("query=%q", request.URL.RawQuery)
			}
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0",
				"data": []any{map[string]any{
					"id": "25d7b73", "date": "2026-02-01",
					"files": []any{map[string]any{
						"index": "remote", "filename": "selected.jpg",
					}},
					"previews": []string{selectedPreview},
				}},
			})
		case "/files/" + selectedPreview:
			_, _ = writer.Write([]byte("selected-preview"))
		case "/files/" + excludedPreview:
			t.Error("excluded preview was requested")
			http.Error(writer, "unexpected", http.StatusConflict)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	storageDir := filepath.Join(root, "storage")
	for _, preview := range []string{selectedPreview, excludedPreview} {
		filename := filepath.Join(storageDir, filepath.FromSlash(preview))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Once(context.Background(), Options{
		ServerURL: server.URL, Query: "25d7b73", ForceDownload: true,
		DatabaseFile: filepath.Join(root, "database.db"), StorageDir: storageDir,
	})
	if err != nil || result.Downloaded != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	selected, err := os.ReadFile(filepath.Join(storageDir, filepath.FromSlash(selectedPreview)))
	if err != nil || string(selected) != "selected-preview" {
		t.Fatalf("selected preview=%q err=%v", selected, err)
	}
	excluded, err := os.ReadFile(filepath.Join(storageDir, filepath.FromSlash(excludedPreview)))
	if err != nil || len(excluded) != 0 {
		t.Fatalf("excluded preview=%q err=%v", excluded, err)
	}
}

func TestOnceDownloadAllIncludesOldRemoteIndexEntries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0",
				"data": []any{map[string]any{
					"id": "selected", "date": "2026-02-01",
					"files": []any{map[string]any{
						"index": "remote", "filename": "selected.jpg",
					}},
					"previews": []string{"selected-preview.jpg"},
				}},
			})
		case "/files/selected-preview.jpg":
			_, _ = writer.Write([]byte("selected"))
		case "/files/old-preview.jpg":
			_, _ = writer.Write([]byte("old"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	writeFetchDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"old","date":"2026-01-01","files":[{"index":"remote","filename":"old.jpg"}],"previews":["old-preview.jpg"]}]}`)
	storageDir := filepath.Join(root, "storage")
	result, err := Once(context.Background(), Options{
		ServerURL: server.URL, Query: "selected", DownloadAll: true,
		DatabaseFile: databaseFile, StorageDir: storageDir,
	})
	if err != nil || result.Downloaded != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	for filename, want := range map[string]string{
		"old-preview.jpg": "old", "selected-preview.jpg": "selected",
	} {
		data, err := os.ReadFile(filepath.Join(storageDir, filename))
		if err != nil || string(data) != want {
			t.Fatalf("%s=%q err=%v", filename, data, err)
		}
	}
}

func TestOnceRejectsIncompatibleDatabaseWithoutPublishing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writeFetchJSON(t, writer, map[string]any{
			"type": "home-gallery/database@2.0", "data": []any{},
		})
	}))
	defer server.Close()

	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	_, err := Once(context.Background(), Options{
		ServerURL: server.URL, DatabaseFile: databaseFile,
		StorageDir: filepath.Join(root, "storage"),
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible remote database") {
		t.Fatalf("error=%v", err)
	}
	if _, err := os.Stat(databaseFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("database exists after incompatible response: %v", err)
	}
}

func TestOnceReplacesFetchedSidecarMetadataSnapshot(t *testing.T) {
	var version atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		tags := []string{"thing1", "thing2", "thing3"}
		if version.Load() == 2 {
			tags = append(tags, "thing4")
		}
		writeFetchJSON(t, writer, map[string]any{
			"type": "home-gallery/database@1.3.0",
			"data": []any{map[string]any{
				"id": "3624e37", "date": "2026-01-01", "tags": tags,
				"files": []any{map[string]any{
					"index": "remote", "filename": "exif-tags.jpg",
				}},
				"previews": []any{},
			}},
		})
	}))
	defer server.Close()

	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	options := Options{
		ServerURL: server.URL, DatabaseFile: databaseFile,
		StorageDir: filepath.Join(root, "storage"),
	}
	for _, snapshot := range []struct {
		version int32
		tags    []string
	}{
		{version: 1, tags: []string{"thing1", "thing2", "thing3"}},
		{version: 2, tags: []string{"thing1", "thing2", "thing3", "thing4"}},
	} {
		version.Store(snapshot.version)
		if _, err := Once(context.Background(), options); err != nil {
			t.Fatal(err)
		}
		entries := readFetchMaps(t, databaseFile)
		tags, ok := entries[0]["tags"].([]any)
		if !ok {
			t.Fatalf("tags=%#v", entries[0]["tags"])
		}
		got := make([]string, len(tags))
		for index, tag := range tags {
			got[index], _ = tag.(string)
		}
		if !reflect.DeepEqual(got, snapshot.tags) {
			t.Fatalf("tags=%v, want %v", got, snapshot.tags)
		}
	}
}

func TestWatchAppliesEachReloadAndOwnsStreamUntilCancellation(t *testing.T) {
	var databaseCalls atomic.Int32
	firstReload := make(chan struct{})
	secondReload := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			call := databaseCalls.Add(1)
			data := []any{}
			for index := int32(1); index < call; index++ {
				data = append(data, map[string]any{
					"id": string(rune('a' + index)), "date": "2026-01-01",
					"files": []any{map[string]any{
						"index": "remote", "filename": string(rune('a'+index)) + ".jpg",
					}},
					"previews": []any{},
				})
			}
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "data": data,
			})
			if call == 2 {
				close(firstReload)
			}
			if call == 3 {
				close(secondReload)
			}
		case "/api/events/stream":
			writer.Header().Set("Content-Type", "text/event-stream")
			writer.WriteHeader(http.StatusOK)
			flusher := writer.(http.Flusher)
			flusher.Flush()
			_, _ = writer.Write([]byte("data: {\"type\":\"server\",\"action\":\"databaseReloaded\"}\n\n"))
			flusher.Flush()
			select {
			case <-firstReload:
			case <-request.Context().Done():
				return
			}
			_, _ = writer.Write([]byte("data: {\"type\":\"server\",\"action\":\"databaseReloaded\"}\n\n"))
			flusher.Flush()
			select {
			case <-secondReload:
			case <-request.Context().Done():
				return
			}
			<-request.Context().Done()
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	results := make(chan Result, 3)
	done := make(chan error, 1)
	root := t.TempDir()
	go func() {
		done <- Watch(ctx, Options{
			ServerURL: server.URL, DatabaseFile: filepath.Join(root, "database.db"),
			StorageDir: filepath.Join(root, "storage"),
		}, func(result Result, err error) error {
			if err != nil {
				return err
			}
			results <- result
			return nil
		})
	}()

	for want := 0; want <= 2; want++ {
		var result Result
		select {
		case result = <-results:
		case <-ctx.Done():
			t.Fatalf("waiting for report %d: %v", want, ctx.Err())
		}
		if result.Entries != want {
			t.Fatalf("report entries=%d, want %d", result.Entries, want)
		}
	}
	select {
	case err := <-done:
		t.Fatalf("watch released the event stream: %v", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("watch error=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("watch did not stop after cancellation")
	}
}

func writeFetchDatabase(t *testing.T, filename, value string) {
	t.Helper()
	if err := writeGzipAtomic(filename, []byte(value)); err != nil {
		t.Fatal(err)
	}
}

func readFetchEntries(t *testing.T, filename string) []entryIdentity {
	t.Helper()
	data, err := readGzip(filename)
	if err != nil {
		t.Fatal(err)
	}
	var value struct {
		Data []entryIdentity `json:"data"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value.Data
}

func readFetchMaps(t *testing.T, filename string) []map[string]any {
	t.Helper()
	data, err := readGzip(filename)
	if err != nil {
		t.Fatal(err)
	}
	var value struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value.Data
}

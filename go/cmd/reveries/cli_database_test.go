package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/events"
	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

func TestCLIDatabaseRemoveQueriesEventsWithoutPersistingTheirProjection(t *testing.T) {
	tests := []struct {
		name             string
		flags            []string
		config           bool
		explicitDatabase bool
		events           bool
		ids              []string
	}{
		{name: "remove", events: true, ids: []string{"two"}},
		{name: "keep", events: true, flags: []string{"--keep"}, ids: []string{"one"}},
		{name: "dry run", events: true, flags: []string{"--dry-run"}, ids: []string{"one", "two"}},
		{name: "without events", ids: []string{"one", "two"}},
		{name: "configured events", config: true, events: true, ids: []string{"two"}},
		{name: "explicit database with configured events", config: true, explicitDatabase: true, events: true, ids: []string{"two"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runtime := testCLIRuntime(t)
			databaseFile := filepath.Join(runtime.workingDir, "database.db")
			eventsFile := filepath.Join(runtime.workingDir, "events.db")
			writeContractGzip(t, databaseFile,
				`{"type":"home-gallery/database@1.3.0","created":"old",`+
					`"data":[{"id":"one","tags":["one"]},{"id":"two","tags":["two"]}]}`,
			)
			if err := events.Write(eventsFile, []events.Event{{
				Type: "userAction", ID: "hello-event", TargetIDs: []string{"one"},
				Actions: []events.Action{{Action: "addTag", Value: "hello"}},
			}}); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(databaseFile)
			if err != nil {
				t.Fatal(err)
			}
			eventsBefore, err := os.ReadFile(eventsFile)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"database", "remove", "--query", "hello"}
			if test.config {
				configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
				writeContractFile(t, configFile, fmt.Sprintf(
					"database: {file: %q}\nevents: {file: %q}\n",
					databaseFile, eventsFile,
				))
				args = append(args, "--config", configFile)
				if test.explicitDatabase {
					args = append(args, "--database", databaseFile)
				}
			} else {
				args = append(args, "--database", databaseFile)
				if test.events {
					args = append(args, "--events", eventsFile)
				}
			}
			args = append(args, test.flags...)
			if err := runCLI(t.Context(), args, runtime); err != nil {
				t.Fatal(err)
			}
			_, entries, err := readDatabase(databaseFile)
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, len(entries))
			for index, entry := range entries {
				id := entry.Fields["id"].(string)
				ids[index] = id
				if !reflect.DeepEqual(entry.Fields["tags"], []any{id}) {
					t.Fatalf("persisted projected tags: %v", entry.Fields)
				}
				for _, name := range []string{"updated", "appliedEventIds"} {
					if _, exists := entry.Fields[name]; exists {
						t.Fatalf("persisted projected %s: %v", name, entry.Fields)
					}
				}
			}
			if !reflect.DeepEqual(ids, test.ids) {
				t.Fatalf("ids=%v, want %v", ids, test.ids)
			}
			eventsAfter, err := os.ReadFile(eventsFile)
			if err != nil || !reflect.DeepEqual(eventsBefore, eventsAfter) {
				t.Fatalf("remove changed durable events: %v", err)
			}
			if test.name == "dry run" {
				after, err := os.ReadFile(databaseFile)
				if err != nil || !reflect.DeepEqual(before, after) {
					t.Fatalf("dry run changed database bytes: %v", err)
				}
			}
		})
	}
}

func TestCLIDatabaseJournalPreservesOfflineIndices(t *testing.T) {
	runtime := testCLIRuntime(t)
	onlineDir := filepath.Join(runtime.workingDir, "online")
	offlineDir := filepath.Join(runtime.workingDir, "offline")
	for _, directory := range []string{onlineDir, offlineDir} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(onlineDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(offlineDir, "kept.jpg"), []byte("offline"), 0o644); err != nil {
		t.Fatal(err)
	}
	onlineIndex := filepath.Join(runtime.workingDir, "online.idx")
	offlineIndex := filepath.Join(runtime.workingDir, "offline.idx")
	for directory, indexFile := range map[string]string{onlineDir: onlineIndex, offlineDir: offlineIndex} {
		if _, err := galleryindex.Update(context.Background(), directory, indexFile, galleryindex.Options{Checksum: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(onlineDir, "two.jpg"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := galleryindex.Update(context.Background(), onlineDir, onlineIndex, galleryindex.Options{Checksum: true, Journal: "next"}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(runtime.workingDir, "storage")
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := fmt.Sprintf("sources:\n  - dir: %q\n    index: %q\n  - dir: %q\n    index: %q\n    offline: true\nstorage:\n  dir: %q\ndatabase:\n  file: %q\n", onlineDir, onlineIndex, offlineDir, offlineIndex, storageDir, databaseFile)
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{"database", "create", "--config", configFile, "--journal", "next"}, runtime); err != nil {
		t.Fatal(err)
	}
	_, entries, err := readDatabase(databaseFile)
	if err != nil || len(entries) != 3 {
		t.Fatalf("entries=%d err=%v", len(entries), err)
	}
}

func TestCLIDatabaseUsesCachedDescriptorWhileServiceIsDown(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(runtime.workingDir, "storage")
	stored := storage.Entry{
		IndexName: "photos", Filename: index.Data[0].Filename,
		SHA1Sum: index.Data[0].SHA1Sum, Meta: storage.NewMetadata(),
	}
	if err := storage.WriteStorageFile(
		&stored, storageDir,
		storage.EntryStorageName(stored.SHA1Sum, "score.json"),
		[]byte(`{"score":0.75}`),
	); err != nil {
		t.Fatal(err)
	}
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSONResponse(t, writer, map[string]any{
				"name": "scorer", "version": "1.0.0", "apiVersion": "1.0",
				"capabilities": []any{map[string]any{
					"name": "score", "hooks": []string{"database"},
					"entrySuffix": "score.json", "mediaTypes": []string{"image"},
					"fields": []any{map[string]any{"from": "score", "to": "plugin.score"}},
				}},
			})
		case "/ready":
			writeJSONResponse(t, writer, map[string]any{"ready": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	cacheFile := filepath.Join(storageDir, "plugin-services.json")
	if _, err := plugins.LoadServices(context.Background(), []string{service.URL}, plugins.ServiceOptions{CacheFile: cacheFile}); err != nil {
		t.Fatal(err)
	}
	service.Close()
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := fmt.Sprintf(
		"sources:\n  - dir: %q\n    index: %q\nstorage:\n  dir: %q\ndatabase:\n  file: %q\npluginManager:\n  plugins:\n    - url: %q\n",
		sourceDir, indexFile, storageDir, databaseFile, service.URL,
	)
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{"database", "create", "--config", configFile}, runtime); err != nil {
		t.Fatal(err)
	}
	_, entries, err := readDatabase(databaseFile)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%d err=%v", len(entries), err)
	}
	plugin, _ := entries[0].Fields["plugin"].(map[string]any)
	if plugin["score"] != 0.75 {
		t.Fatalf("plugin=%#v", plugin)
	}
	data, err := os.ReadFile(cacheFile)
	if err != nil {
		t.Fatal(err)
	}
	var cache map[string]any
	if err := json.Unmarshal(data, &cache); err != nil || cache["services"] == nil {
		t.Fatalf("cache=%s err=%v", data, err)
	}
}

func TestCLIDatabaseRejectsUnavailableUncachedService(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := fmt.Sprintf(
		"sources:\n  - dir: %q\n    index: %q\nstorage:\n  dir: %q\ndatabase:\n  file: %q\npluginManager:\n  plugins:\n    - url: 'http://127.0.0.1:1'\n",
		sourceDir, indexFile, filepath.Join(runtime.workingDir, "storage"),
		filepath.Join(runtime.workingDir, "database.db"),
	)
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runCLI(context.Background(), []string{"database", "create", "--config", configFile}, runtime)
	if err == nil || !strings.Contains(err.Error(), "plugin service") {
		t.Fatalf("error=%v", err)
	}
}

func TestCLIDatabaseExplicitPathsKeepConfiguredPolicy(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"keep.jpg": "keep", "configured.jpg": "configured",
		"configured-file.jpg": "configured file", "clip.mp4": "video",
	} {
		if err := os.WriteFile(filepath.Join(sourceDir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	var keep galleryindex.Entry
	for _, entry := range index.Data {
		if entry.Filename == "keep.jpg" {
			keep = entry
		}
	}
	storageDir := filepath.Join(runtime.workingDir, "explicit-storage")
	stored := storage.Entry{
		IndexName: "photos", Filename: keep.Filename, SHA1Sum: keep.SHA1Sum,
		Meta: storage.NewMetadata(),
	}
	if err := storage.WriteStorageFile(
		&stored, storageDir,
		storage.EntryStorageName(stored.SHA1Sum, "score.json"),
		[]byte(`{"score":0.75}`),
	); err != nil {
		t.Fatal(err)
	}
	service := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			switch request.URL.Path {
			case "/plugin.json":
				writeJSONResponse(t, writer, map[string]any{
					"name": "scorer", "version": "1.0.0", "apiVersion": "1.0",
					"capabilities": []any{map[string]any{
						"name": "score", "hooks": []string{"database"},
						"entrySuffix": "score.json", "mediaTypes": []string{"image"},
						"fields": []any{map[string]any{
							"from": "score", "to": "plugin.score",
						}},
					}},
				})
			case "/ready":
				writeJSONResponse(t, writer, map[string]any{"ready": true})
			default:
				http.NotFound(writer, request)
			}
		},
	))
	defer service.Close()

	excludeFile := filepath.Join(runtime.workingDir, "configured.exclude")
	writeContractFile(t, excludeFile, "configured-file.jpg\n")
	databaseFile := filepath.Join(runtime.workingDir, "explicit.db")
	configuredStorage := filepath.Join(runtime.workingDir, "configured-storage")
	configuredDatabase := filepath.Join(runtime.workingDir, "configured.db")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	writeContractFile(t, configFile, fmt.Sprintf(
		"sources:\n  - dir: %q\n    index: %q\n"+
			"storage: {dir: %q}\n"+
			"database:\n  file: %q\n  excludes: [configured.jpg]\n"+
			"  excludeFromFile: %q\n  supportedTypes: [image]\n"+
			"extractor: {apiServer: {url: ''}}\n"+
			"pluginManager:\n  plugins:\n    - url: %q\n",
		sourceDir, indexFile, configuredStorage, configuredDatabase,
		excludeFile, service.URL,
	))
	if err := runCLI(context.Background(), []string{
		"database", "create", "--config", configFile,
		"--index", indexFile, "--storage", storageDir,
		"--database", databaseFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	_, entries, err := readDatabase(databaseFile)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %d, error = %v", len(entries), err)
	}
	if entries[0].Fields["id"] != keep.SHA1Sum {
		t.Fatalf("entry = %#v", entries[0].Fields)
	}
	plugin, _ := entries[0].Fields["plugin"].(map[string]any)
	if plugin["score"] != 0.75 {
		t.Fatalf("plugin = %#v", plugin)
	}
	if _, err := os.Stat(filepath.Join(storageDir, "plugin-services.json")); err != nil {
		t.Fatalf("explicit storage service cache: %v", err)
	}
	if _, err := os.Stat(configuredDatabase); !os.IsNotExist(err) {
		t.Fatalf("configured database stat error = %v", err)
	}
	if _, err := os.Stat(configuredStorage); !os.IsNotExist(err) {
		t.Fatalf("configured storage stat error = %v", err)
	}
}

func TestCLIDatabaseExplicitExclusionMappingsNeedNoConfig(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"keep.jpg", "flag.jpg", "file.jpg"} {
		if err := os.WriteFile(filepath.Join(sourceDir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	keepID := ""
	for _, entry := range index.Data {
		if entry.Filename == "keep.jpg" {
			keepID = entry.SHA1Sum
		}
	}
	excludeFile := filepath.Join(runtime.workingDir, "database.exclude")
	writeContractFile(t, excludeFile, "file.jpg\n")
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	if err := runCLI(context.Background(), []string{
		"database", "create", "--no-auto-config",
		"--index", indexFile, "--storage", filepath.Join(runtime.workingDir, "storage"),
		"--database", databaseFile, "--exclude", "flag.jpg",
		"--exclude-from-file", excludeFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	_, entries, err := readDatabase(databaseFile)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %d, error = %v", len(entries), err)
	}
	if entries[0].Fields["id"] != keepID {
		t.Fatalf("entry = %#v", entries[0].Fields)
	}
}

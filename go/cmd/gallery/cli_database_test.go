package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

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
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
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
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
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
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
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

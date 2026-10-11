package export

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

const (
	staticFirstID   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	staticSecondID  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	staticMissingID = "cccccccccccccccccccccccccccccccccccccccc"
)

func TestExportStaticCopiesDatabaseAssetsAndBuildsArchive(t *testing.T) {
	root := t.TempDir()
	webapp := filepath.Join(root, "webapp")
	if err := os.Mkdir(webapp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webapp, "index.html"), []byte(`<base href="/"><script>window.__homeGallery={}</script>`), 0o644); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	preview := "ab/cd/ef-preview-800.jpg"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(storageDir, preview)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storageDir, preview), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","created":"2026-01-01T00:00:00.000Z","data":[{"id":"one","hash":"h","type":"image","date":"2026-01-01T00:00:00.000Z","files":[{"index":"photos","filename":"one.jpg"}],"previews":["`+preview+`"],"plugin":{}}]}`)
	eventsFile := filepath.Join(root, "events.db")
	date := "2026-02-01T00:00:00.000Z"
	collection := events.Collection{
		ID: "trip", Name: "Trip", Kind: "slideshow",
		EntryIDs: []string{staticFirstID, staticMissingID},
	}
	if err := events.Write(eventsFile, []events.Event{{
		Type: "userAction", ID: "collection-event", Date: &date,
		TargetIDs: []string{"trip"},
		Actions: []events.Action{{
			Action: "putCollection", Collection: &collection,
		}},
	}}); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "site")
	archive := filepath.Join(root, "site.zip")
	result, err := ExportStatic(context.Background(), StaticOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		StorageDir: storageDir, WebappDir: webapp,
		OutputDir: output, ArchiveFile: archive,
		BasePath: "/gallery/", KeepDir: true,
	})
	if err != nil || result.Entries != 1 || result.Archive != archive {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	for _, filename := range []string{
		filepath.Join(output, "gallery", "api", "database.json"),
		filepath.Join(output, "gallery", "api", "collections.json"),
		filepath.Join(output, "gallery", "files", filepath.FromSlash(preview)),
	} {
		if _, err := os.Stat(filename); err != nil {
			t.Errorf("missing %s: %v", filename, err)
		}
	}
	index, err := os.ReadFile(filepath.Join(output, "gallery", "index.html"))
	if err != nil || !strings.Contains(string(index), `<base href="/gallery/">`) || !strings.Contains(string(index), `"entries":[{"id":"one"`) {
		t.Fatalf("index=%q err=%v", index, err)
	}
	reader, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if len(reader.File) < 4 {
		t.Fatalf("archive files=%d", len(reader.File))
	}
	foundCollections := false
	for _, file := range reader.File {
		foundCollections = foundCollections || file.Name == "gallery/api/collections.json"
	}
	if !foundCollections {
		t.Fatal("archive has no nested collections API")
	}
}

func TestArchiveDirectorySupportsTarGzipAndRejectsSuffix(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "site")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "site.tar.gz")
	if err := archiveDirectory(directory, archive, archive); err != nil {
		t.Fatal(err)
	}
	if err := validateArchiveName(filepath.Join(root, "site.rar")); err == nil {
		t.Fatal("unsupported archive succeeded")
	}
}

func TestExportStaticAppliesEventsBeforeQueryAndCleansEventState(t *testing.T) {
	root := t.TempDir()
	webapp := writeStaticWebapp(t, root)
	storageDir := filepath.Join(root, "storage")
	if err := os.Mkdir(storageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","created":"2026-01-01T00:00:00.000Z","data":[{"id":"`+staticFirstID+`","hash":"h1","type":"image","date":"2026-01-01T00:00:00.000Z","updated":"2025-01-01T00:00:00.000Z","tags":[],"appliedEventIds":[],"textCache":"stale","files":[{"index":"photos","filename":"one.jpg"}],"previews":[],"plugin":{}},{"id":"`+staticSecondID+`","hash":"h2","type":"image","date":"2026-01-01T00:00:00.000Z","files":[{"index":"photos","filename":"two.jpg"}],"previews":[],"plugin":{}}]}`)
	eventsFile := filepath.Join(root, "events.db")
	date := "2026-02-01T00:00:00.000Z"
	collection := events.Collection{
		ID: "trip", Name: "Trip", Kind: "album",
		EntryIDs: []string{staticSecondID, staticFirstID, staticMissingID},
	}
	if err := events.Write(eventsFile, []events.Event{
		{
			Type: "userAction", ID: "tag-event", Date: &date,
			TargetIDs: []string{staticFirstID},
			Actions:   []events.Action{{Action: "addTag", Value: "chosen"}},
		},
		{
			Type: "userAction", ID: "collection-event", Date: &date,
			TargetIDs: []string{"trip"},
			Actions: []events.Action{{
				Action: "putCollection", Collection: &collection,
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "site")
	result, err := ExportStatic(context.Background(), StaticOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		StorageDir: storageDir, WebappDir: webapp,
		OutputDir: output, Query: "tag:chosen",
	})
	if err != nil || result.Entries != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	data, err := os.ReadFile(filepath.Join(output, "api", "database.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document staticDocument
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Data) != 1 {
		t.Fatalf("database=%s", data)
	}
	var entry map[string]any
	if err := json.Unmarshal(document.Data[0], &entry); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(entry["tags"], []any{"chosen"}) ||
		entry["updated"] != date || entry["appliedEventIds"] != nil ||
		entry["textCache"] != nil {
		t.Fatalf("entry=%v", entry)
	}
	index, err := os.ReadFile(filepath.Join(output, "index.html"))
	if err != nil || !strings.Contains(
		string(index), `"disabled":["offlineDatabase","edit","serverEvents"]`,
	) {
		t.Fatalf("index=%q err=%v", index, err)
	}
	if _, err := os.Stat(filepath.Join(output, "api", "events.json")); err != nil {
		t.Fatalf("events API: %v", err)
	}
	collectionsData, err := os.ReadFile(filepath.Join(output, "api", "collections.json"))
	if err != nil {
		t.Fatal(err)
	}
	var collections []events.Collection
	if err := json.Unmarshal(collectionsData, &collections); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(collections, []events.Collection{collection}) {
		t.Fatalf("collections=%+v", collections)
	}
}

func TestExportStaticDoesNotOverwriteArchiveOrPublishOnFailure(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "site.zip")
	if err := os.WriteFile(archive, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "site")
	_, err := ExportStatic(context.Background(), StaticOptions{
		OutputDir: output, ArchiveFile: archive,
	})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("error=%v", err)
	}
	data, readErr := os.ReadFile(archive)
	if readErr != nil || string(data) != "keep" {
		t.Fatalf("archive=%q err=%v", data, readErr)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("output stat=%v", statErr)
	}
}

func TestPublishDirectoryExclusiveRejectsEmptyDestination(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "staged")
	target := filepath.Join(root, "published")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "complete"), []byte("yes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	err := publishDirectoryExclusive(source, target)
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("error=%v", err)
	}
	if _, err := os.Stat(filepath.Join(source, "complete")); err != nil {
		t.Fatalf("staged directory was replaced: %v", err)
	}
	entries, err := os.ReadDir(target)
	if err != nil || len(entries) != 0 {
		t.Fatalf("destination changed: entries=%v err=%v", entries, err)
	}
}

func TestExportStaticRejectsPreviewSymlinkEscapeAndCleansTemporaryOutput(t *testing.T) {
	root := t.TempDir()
	webapp := writeStaticWebapp(t, root)
	storageDir := filepath.Join(root, "storage")
	outside := filepath.Join(root, "outside.jpg")
	if err := os.Mkdir(storageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(storageDir, "preview.jpg")); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","created":"now","data":[{"id":"one","files":[{"index":"photos","filename":"one.jpg"}],"previews":["preview.jpg"]}]}`)
	output := filepath.Join(root, "site")
	_, err := ExportStatic(context.Background(), StaticOptions{
		DatabaseFile: databaseFile, StorageDir: storageDir,
		WebappDir: webapp, OutputDir: output,
	})
	if err == nil || !strings.Contains(err.Error(), "escapes source root") {
		t.Fatalf("error=%v", err)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("output stat=%v", statErr)
	}
	temporary, globErr := filepath.Glob(filepath.Join(root, ".gallery-export-*"))
	if globErr != nil || len(temporary) != 0 {
		t.Fatalf("temporary=%v err=%v", temporary, globErr)
	}
}

func writeStaticWebapp(t *testing.T, root string) string {
	t.Helper()
	webapp := filepath.Join(root, "webapp")
	if err := os.Mkdir(webapp, 0o755); err != nil {
		t.Fatal(err)
	}
	data := `<base href="./"><script>window.__homeGallery={}</script>`
	if err := os.WriteFile(filepath.Join(webapp, "index.html"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return webapp
}

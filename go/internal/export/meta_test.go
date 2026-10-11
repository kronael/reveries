package export

import (
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/events"
	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
)

func TestExportMetaAppliesEventsEscapesTagsAndHonorsDryRun(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","created":"2026-01-01T00:00:00.000Z","data":[{"id":"x","tags":["old"],"files":[{"index":"photos","filename":"one.jpg"}]}]}`)
	eventsFile := filepath.Join(root, "events.db")
	date := "2026-01-02T00:00:00.000Z"
	if err := events.Write(eventsFile, []events.Event{{
		Type: "userAction", ID: "tag", Date: &date, TargetIDs: []string{"x"},
		Actions: []events.Action{{Action: "addTag", Value: "one & <two>"}},
	}}); err != nil {
		t.Fatal(err)
	}
	options := MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		IndexFiles: []string{indexFile}, DryRun: true,
	}
	result, err := ExportMeta(options)
	if err != nil || result.Selected != 1 || result.Written != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
	if _, err := os.Stat(sidecar); !os.IsNotExist(err) {
		t.Fatalf("dry-run sidecar: %v", err)
	}
	options.DryRun = false
	result, err = ExportMeta(options)
	if err != nil || result.Written != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	data, err := os.ReadFile(sidecar)
	if err != nil || strings.Count(string(data), "one &amp; &lt;two&gt;") != 3 {
		t.Fatalf("xmp=%q err=%v", data, err)
	}
	options.ChangesAfter = "2026-01-03T00:00:00Z"
	result, err = ExportMeta(options)
	if err != nil || result.Selected != 0 {
		t.Fatalf("cutoff result=%+v err=%v", result, err)
	}
}

func TestExportMetaUpdatesIndexedSidecarAndPreservesItOnFailure(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	sidecar := filepath.Join(sourceDir, "one.xmp")
	original := []byte(`<?xml version="1.0"?><x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:xmp="http://ns.adobe.com/xap/1.0/" xmp:Label="keep"/></rdf:RDF></x:xmpmeta>`)
	if err := os.WriteFile(sidecar, original, 0o644); err != nil {
		t.Fatal(err)
	}
	checksum, err := sha1File(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"x","tags":[],"files":[{"index":"photos","filename":"one.jpg"},{"id":"`+checksum+`","index":"photos","filename":"one.xmp"}]}]}`)
	eventsFile := filepath.Join(root, "events.db")
	date := "2026-01-02T00:00:00.000Z"
	if err := events.Write(eventsFile, []events.Event{{
		Type: "userAction", ID: "tag", Date: &date, TargetIDs: []string{"x"},
		Actions: []events.Action{{Action: "addTag", Value: "new"}},
	}}); err != nil {
		t.Fatal(err)
	}
	options := MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		IndexFiles: []string{indexFile}, Exiftool: "/bin/false",
	}
	if _, err := ExportMeta(options); err == nil {
		t.Fatal("failed exiftool update succeeded")
	}
	after, err := os.ReadFile(sidecar)
	if err != nil || string(after) != string(original) {
		t.Fatalf("failed update changed sidecar: %q err=%v", after, err)
	}
	options.Exiftool = "exiftool"
	result, err := ExportMeta(options)
	if err != nil || result.Written != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	after, err = os.ReadFile(sidecar)
	if err != nil || !strings.Contains(string(after), "<xmp:Label>keep</xmp:Label>") {
		t.Fatalf("updated xmp=%q err=%v", after, err)
	}
}

func TestExportMetaRejectsSourceSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outside, "one.jpg")
	if err := os.WriteFile(outsideFile, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(sourceDir, "one.jpg")); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	writeMetaIndex(t, indexFile, sourceDir)
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"x","files":[{"index":"photos","filename":"one.jpg"}]}]}`)
	eventsFile := filepath.Join(root, "events.db")
	if err := events.Write(eventsFile, []events.Event{{
		Type: "userAction", ID: "tag", TargetIDs: []string{"x"},
		Actions: []events.Action{{Action: "addTag", Value: "new"}},
	}}); err != nil {
		t.Fatal(err)
	}
	_, err := ExportMeta(MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		IndexFiles: []string{indexFile},
	})
	if err == nil || !strings.Contains(err.Error(), "escapes source root") {
		t.Fatalf("error=%v", err)
	}
	if _, err := os.Stat(outsideFile + ".xmp"); !os.IsNotExist(err) {
		t.Fatalf("outside sidecar exists: %v", err)
	}
}

func writeMetaDatabase(t *testing.T, filename, data string) {
	t.Helper()
	file, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(file)
	if _, err := writer.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeMetaIndex(t *testing.T, filename, base string) {
	t.Helper()
	writeMetaDatabase(t, filename, `{"type":"home-gallery/fileindex@1.0","created":"2026-01-01T00:00:00.000Z","base":"`+filepath.ToSlash(base)+`","data":[]}`)
}

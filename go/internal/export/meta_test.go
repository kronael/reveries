package export

import (
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/events"
	galleryindex "github.com/kronael/reveries/go/internal/index"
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
	if err := events.Append(eventsFile, []events.Event{{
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
	if err := events.Append(eventsFile, []events.Event{{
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

// The photo set is a link, and so is the folder that holds it.
func TestSidecarsOfALinkedSourceAreWritten(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "deep", "disk", "wedding")
	if err := os.MkdirAll(filepath.Join(real, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "in", "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	trip := filepath.Join(root, "deep", "disk", "trip")
	if err := os.Mkdir(trip, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trip, "two.jpg"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"media": "deep/disk", "deep/disk/set": "wedding", "deep/disk/wedding/20240518-trip": "../trip",
	} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(root, "photos.idx")
	writeMetaIndex(t, indexFile, filepath.Join(root, "media", "set"))
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"x","files":[{"index":"photos","filename":"in/one.jpg"}]},`+
		`{"id":"y","files":[{"index":"photos","filename":"20240518-trip/two.jpg"}]}]}`)
	eventsFile := filepath.Join(root, "events.db")
	if err := events.Append(eventsFile, []events.Event{{
		Type: "userAction", ID: "tag", TargetIDs: []string{"x", "y"},
		Actions: []events.Action{{Action: "addTag", Value: "new"}},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := ExportMeta(MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile, IndexFiles: []string{indexFile},
	}); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{filepath.Join(real, "in", "one.jpg.xmp"), filepath.Join(trip, "two.jpg.xmp")} {
		if data, err := os.ReadFile(file); err != nil || !strings.Contains(string(data), "new") {
			t.Errorf("%s = %q, %v", file, data, err)
		}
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
	if err := events.Append(eventsFile, []events.Event{{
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

func newCommentSource(t *testing.T) (indexFile, databaseFile, sourceDir string) {
	t.Helper()
	root := t.TempDir()
	sourceDir = filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile = filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	databaseFile = filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","created":"2026-01-01T00:00:00.000Z","data":[{"id":"x","files":[{"index":"photos","filename":"one.jpg"}]}]}`)
	return indexFile, databaseFile, sourceDir
}

func commentEvent(id, user, date, action, value string) events.Event {
	return events.Event{
		Type: "userAction", ID: id, Date: &date, TargetIDs: []string{"x"},
		Actions: []events.Action{{Action: action, Value: value}}, User: user,
	}
}

func TestExportMetaWritesCommentsAsDescriptionLines(t *testing.T) {
	indexFile, databaseFile, sourceDir := newCommentSource(t)
	eventsFile := filepath.Join(t.TempDir(), "events.db")
	if err := events.Append(eventsFile, []events.Event{
		commentEvent("c1", "ana", "2026-01-02T03:04:05.000Z", "comment", "the cake <he> baked"),
		commentEvent("c2", "", "2026-01-03T00:00:00.000Z", "comment", "two\nlines"),
		commentEvent("c3", "bo", "2026-01-04T00:00:00.000Z", "comment", "gone"),
		commentEvent("r3", "bo", "2026-01-05T00:00:00.000Z", "removeComment", "c3"),
	}); err != nil {
		t.Fatal(err)
	}
	options := MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile, IndexFiles: []string{indexFile},
	}
	result, err := ExportMeta(options)
	if err != nil || result.Written != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	data, err := os.ReadFile(filepath.Join(sourceDir, "one.jpg.xmp"))
	want := `<dc:description><rdf:Alt><rdf:li xml:lang="x-default">` +
		"ana 2026-01-02: the cake &lt;he&gt; baked&#xA;2026-01-03: two lines" +
		`</rdf:li></rdf:Alt></dc:description>`
	if err != nil || !strings.Contains(string(data), want) {
		t.Fatalf("xmp=%q err=%v", data, err)
	}
	options.ChangesAfter = "2026-01-06T00:00:00Z"
	if result, err = ExportMeta(options); err != nil || result.Selected != 0 {
		t.Fatalf("cutoff result=%+v err=%v", result, err)
	}
}

func TestExportMetaOmitsDescriptionWithoutComments(t *testing.T) {
	data, err := xmpDocument(sidecarContent{tags: []string{"red"}})
	if err != nil || strings.Contains(string(data), "dc:description") {
		t.Fatalf("xmp=%q err=%v", data, err)
	}
}

func TestWriteEntryWritesTagsAndCommentsAgainBeforeAnyReindex(t *testing.T) {
	indexFile, _, sourceDir := newCommentSource(t)
	raw := []byte(`{"id":"x","tags":["old"],"files":[{"index":"photos","filename":"one.jpg"}]}`)
	source := []events.Event{
		commentEvent("t1", "", "2026-01-02T00:00:00.000Z", "addTag", "new"),
		commentEvent("c1", "ana", "2026-01-03T00:00:00.000Z", "comment", "hello"),
	}
	sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
	if err := WriteEntry(testRoots(t, indexFile), raw, source, ""); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(sidecar)
	if err != nil || strings.Count(string(data), "<rdf:li>new</rdf:li>") != 3 ||
		!strings.Contains(string(data), ">ana 2026-01-03: hello<") {
		t.Fatalf("xmp=%q err=%v", data, err)
	}
	source = append(source,
		commentEvent("r1", "ana", "2026-01-04T00:00:00.000Z", "removeComment", "c1"),
		commentEvent("t2", "", "2026-01-05T00:00:00.000Z", "removeTag", "new"),
	)
	if err := WriteEntry(testRoots(t, indexFile), raw, source, ""); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(sidecar)
	if err != nil || strings.Contains(string(data), "hello") || strings.Contains(string(data), ">new<") {
		t.Fatalf("xmp=%q err=%v", data, err)
	}
}

func TestWriteEntryUpdatesAnExistingSidecarAndKeepsItsOtherFields(t *testing.T) {
	indexFile, _, sourceDir := newCommentSource(t)
	sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
	copyXMPFixture(t, sidecar)
	raw := []byte(`{"id":"x","files":[{"index":"photos","filename":"one.jpg"}]}`)
	source := []events.Event{
		commentEvent("t1", "", "2026-01-02T00:00:00.000Z", "addTag", "fresh"),
		commentEvent("c1", "ana", "2026-01-03T00:00:00.000Z", "comment", "hello"),
	}
	if err := WriteEntry(testRoots(t, indexFile), raw, source, ""); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(sidecar)
	text := string(data)
	if err != nil || !strings.Contains(text, "fresh") || !strings.Contains(text, "thing3") ||
		!strings.Contains(text, "ana 2026-01-03: hello") || !strings.Contains(text, "GPSAltitude") {
		t.Fatalf("xmp=%q err=%v", data, err)
	}
}

func testRoots(t *testing.T, indexFile string) map[string]string {
	t.Helper()
	roots, err := IndexRoots([]string{indexFile})
	if err != nil {
		t.Fatal(err)
	}
	return roots
}

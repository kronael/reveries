package export

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/database"
	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/extractor"
	galleryindex "github.com/kronael/reveries/go/internal/index"
)

func TestExportMetaRoundTripsTagsDateAndGPSThroughNativeImport(t *testing.T) {
	for _, tool := range []string{"/usr/bin/convert", "/usr/bin/exiftool", "/usr/bin/ffmpeg"} {
		if _, err := os.Stat(tool); err != nil {
			t.Fatalf("required native tool %s: %v", tool, err)
		}
	}
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	photo := filepath.Join(sourceDir, "one.jpg")
	commandContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	output, err := (extractor.OSCommandRunner{}).Run(
		commandContext, "/usr/bin/convert", "-size", "320x240",
		"gradient:#336699-#993366", photo,
	)
	cancel()
	if err != nil {
		t.Fatalf("create JPEG fixture: %v: %s", err, output)
	}
	sidecar := filepath.Join(sourceDir, "one.xmp")
	copyXMPFixture(t, sidecar)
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
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"media","tags":["thing3"],"files":[{"index":"photos","filename":"one.jpg"},{"id":"`+checksum+`","index":"photos","filename":"one.xmp"}]}]}`)
	eventsFile := filepath.Join(root, "events.db")
	writeMetaEvents(t, eventsFile,
		events.Action{Action: "addTag", Value: "hello"},
	)
	result, err := ExportMeta(MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		IndexFiles: []string{indexFile}, Exiftool: "/usr/bin/exiftool",
	})
	if err != nil || result.Selected != 1 || result.Written != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}

	tags, err := readExifTags("/usr/bin/exiftool", sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if tags["CreateDate"] != "2024:02:03 04:05:06Z" ||
		tags["GPSLatitude"] != -38.66418 || tags["GPSLongitude"] != 143.10299 {
		t.Fatalf("preserved XMP fields=%#v", tags)
	}
	for _, name := range []string{"Subject", "TagsList", "HierarchicalSubject"} {
		if got := metadataStringList(tags[name]); !reflect.DeepEqual(got, []string{"thing3", "hello"}) {
			t.Fatalf("%s=%v", name, got)
		}
	}

	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	if _, err := extractor.RunPipeline(context.Background(), extractor.PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		ExifTool: "/usr/bin/exiftool", FFmpeg: "/usr/bin/ffmpeg",
	}); err != nil {
		t.Fatal(err)
	}
	importedFile := filepath.Join(root, "imported.db")
	build, err := database.Build(context.Background(), database.BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		DatabaseFile: importedFile,
	})
	if err != nil || build.Entries != 1 {
		t.Fatalf("build=%+v err=%v", build, err)
	}
	entries := readMetaMaps(t, importedFile)
	if got := metadataStringList(entries[0]["tags"]); !reflect.DeepEqual(got, []string{"hello", "thing3"}) {
		t.Fatalf("round-trip tags=%v", got)
	}
	if entries[0]["date"] != "2024-02-03T04:05:06.000Z" ||
		entries[0]["latitude"] != -38.66418 || entries[0]["longitude"] != 143.10299 {
		t.Fatalf("round-trip metadata=%#v", entries[0])
	}
}

func TestSidecarRewriteKeepsItsMode(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	sidecar := filepath.Join(t.TempDir(), "one.xmp")
	copyXMPFixture(t, sidecar)
	if err := os.Chmod(sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeMetadataSidecar(sidecar, sidecarContent{
		tagActions: []events.Action{{Action: "addTag", Value: "hello"}},
	}, true, "/usr/bin/exiftool"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("sidecar mode = %v, want its own 0644", info.Mode().Perm())
	}
}

func TestExportMetaPreservesExternalSidecars(t *testing.T) {
	tests := []struct {
		name          string
		indexSidecar  bool
		changeSidecar bool
	}{
		{name: "added after import"},
		{name: "changed after import", indexSidecar: true, changeSidecar: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			sourceDir := filepath.Join(root, "photos")
			if err := os.Mkdir(sourceDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
				t.Fatal(err)
			}
			sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
			if test.indexSidecar {
				copyXMPFixture(t, sidecar)
			}
			indexFile := filepath.Join(root, "photos.idx")
			if _, err := galleryindex.Update(
				context.Background(), sourceDir, indexFile,
				galleryindex.Options{Checksum: true},
			); err != nil {
				t.Fatal(err)
			}
			files := `[{"index":"photos","filename":"one.jpg"}]`
			if test.indexSidecar {
				checksum, err := sha1File(sidecar)
				if err != nil {
					t.Fatal(err)
				}
				files = `[{"index":"photos","filename":"one.jpg"},{"id":"` + checksum + `","index":"photos","filename":"one.jpg.xmp"}]`
			}
			databaseFile := filepath.Join(root, "database.db")
			writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"media","tags":["thing3"],"files":`+files+`}]}`)
			if !test.indexSidecar {
				copyXMPFixture(t, sidecar)
			}
			if test.changeSidecar {
				data, err := os.ReadFile(sidecar)
				if err != nil {
					t.Fatal(err)
				}
				data = []byte(strings.ReplaceAll(string(data), "thing3", "external"))
				if err := os.WriteFile(sidecar, data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(sidecar)
			if err != nil {
				t.Fatal(err)
			}
			eventsFile := filepath.Join(root, "events.db")
			writeMetaEvents(t, eventsFile,
				events.Action{Action: "addTag", Value: "hello"},
			)
			result, err := ExportMeta(MetaOptions{
				DatabaseFile: databaseFile, EventsFile: eventsFile,
				IndexFiles: []string{indexFile}, Exiftool: "/usr/bin/exiftool",
			})
			if err != nil || result.Written != 0 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			after, err := os.ReadFile(sidecar)
			if err != nil || !reflect.DeepEqual(after, before) {
				t.Fatalf("external sidecar changed: err=%v", err)
			}
		})
	}
}

func TestExportMetaMatchesIndexedSidecarBySourceIndex(t *testing.T) {
	root := t.TempDir()
	firstSource := filepath.Join(root, "first")
	secondSource := filepath.Join(root, "second")
	for _, source := range []string{firstSource, secondSource} {
		if err := os.Mkdir(source, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, "one.jpg"), []byte("one"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	secondSidecar := filepath.Join(secondSource, "one.jpg.xmp")
	copyXMPFixture(t, secondSidecar)
	firstIndex := filepath.Join(root, "first.idx")
	secondIndex := filepath.Join(root, "second.idx")
	for _, sourceIndex := range []struct {
		file string
		root string
	}{
		{file: firstIndex, root: firstSource},
		{file: secondIndex, root: secondSource},
	} {
		if _, err := galleryindex.Update(
			context.Background(), sourceIndex.root, sourceIndex.file,
			galleryindex.Options{Checksum: true},
		); err != nil {
			t.Fatal(err)
		}
	}
	firstSidecar := filepath.Join(firstSource, "one.jpg.xmp")
	copyXMPFixture(t, firstSidecar)
	firstBefore, err := os.ReadFile(firstSidecar)
	if err != nil {
		t.Fatal(err)
	}
	checksum, err := sha1File(secondSidecar)
	if err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	database := `{"type":"home-gallery/database@1.3.0","data":[{` +
		`"id":"media","tags":["thing3"],"files":[` +
		`{"index":"first","filename":"one.jpg"},` +
		`{"index":"second","filename":"one.jpg"},` +
		`{"id":"` + checksum + `","index":"second","filename":"one.jpg.xmp"}` +
		`]}]}`
	writeMetaDatabase(t, databaseFile, database)
	eventsFile := filepath.Join(root, "events.db")
	writeMetaEvents(t, eventsFile, events.Action{Action: "addTag", Value: "hello"})
	result, err := ExportMeta(MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		IndexFiles: []string{firstIndex, secondIndex}, Exiftool: "/usr/bin/exiftool",
	})
	if err != nil || result.Selected != 2 || result.Written != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	firstAfter, err := os.ReadFile(firstSidecar)
	if err != nil || !reflect.DeepEqual(firstAfter, firstBefore) {
		t.Fatalf("external first sidecar changed: err=%v", err)
	}
	secondTags, err := readExifTags("/usr/bin/exiftool", secondSidecar)
	if err != nil || !reflect.DeepEqual(
		metadataStringList(secondTags["Subject"]), []string{"thing3", "hello"},
	) {
		t.Fatalf("second sidecar tags=%#v err=%v", secondTags["Subject"], err)
	}
}

func TestExportMetaCreatesSidecarsForEverySameMediaFile(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.MkdirAll(filepath.Join(sourceDir, "2019"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.jpg", filepath.Join("2019", "one.jpg")} {
		if err := os.WriteFile(filepath.Join(sourceDir, name), []byte("same media"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"media","tags":[],"files":[{"index":"photos","filename":"one.jpg"},{"index":"photos","filename":"2019/one.jpg"}]}]}`)
	eventsFile := filepath.Join(root, "events.db")
	writeMetaEvents(t, eventsFile,
		events.Action{Action: "addTag", Value: "hello"},
	)
	result, err := ExportMeta(MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		IndexFiles: []string{indexFile}, Exiftool: "/usr/bin/exiftool",
	})
	if err != nil || result.Selected != 2 || result.Written != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	for _, name := range []string{"one.jpg.xmp", filepath.Join("2019", "one.jpg.xmp")} {
		tags, err := readExifTags(
			"/usr/bin/exiftool", filepath.Join(sourceDir, name),
		)
		if err != nil || !reflect.DeepEqual(metadataStringList(tags["Subject"]), []string{"hello"}) {
			t.Fatalf("%s tags=%#v err=%v", name, tags["Subject"], err)
		}
	}
}

func TestExportMetaDryRunAndNetZeroEventsDoNotModifySidecar(t *testing.T) {
	tests := []struct {
		name    string
		dryRun  bool
		actions []events.Action
	}{
		{
			name: "dry run", dryRun: true,
			actions: []events.Action{{Action: "addTag", Value: "hello"}},
		},
		{
			name: "net zero events",
			actions: []events.Action{
				{Action: "addTag", Value: "hello"},
				{Action: "removeTag", Value: "hello"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			sourceDir := filepath.Join(root, "photos")
			if err := os.Mkdir(sourceDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
				t.Fatal(err)
			}
			sidecar := filepath.Join(sourceDir, "one.xmp")
			copyXMPFixture(t, sidecar)
			before, err := os.ReadFile(sidecar)
			if err != nil {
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
			writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"media","tags":["thing3"],"files":[{"index":"photos","filename":"one.jpg"},{"id":"`+checksum+`","index":"photos","filename":"one.xmp"}]}]}`)
			eventsFile := filepath.Join(root, "events.db")
			writeMetaEvents(t, eventsFile, test.actions...)
			result, err := ExportMeta(MetaOptions{
				DatabaseFile: databaseFile, EventsFile: eventsFile,
				IndexFiles: []string{indexFile}, DryRun: test.dryRun,
				Exiftool: "/usr/bin/exiftool",
			})
			if err != nil || result.Written != 0 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			after, err := os.ReadFile(sidecar)
			if err != nil || !reflect.DeepEqual(after, before) {
				t.Fatalf("sidecar changed: err=%v", err)
			}
		})
	}
}

func TestExportMetaDoesNotCreateSidecarForNetZeroMetadata(t *testing.T) {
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
	writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","data":[{"id":"media","tags":[],"files":[{"index":"photos","filename":"one.jpg"}]}]}`)
	eventsFile := filepath.Join(root, "events.db")
	writeMetaEvents(t, eventsFile,
		events.Action{Action: "addTag", Value: "hello"},
		events.Action{Action: "removeTag", Value: "hello"},
	)
	result, err := ExportMeta(MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		IndexFiles: []string{indexFile}, Exiftool: "/usr/bin/exiftool",
	})
	if err != nil || result.Written != 0 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(sourceDir, "one.jpg.xmp")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty sidecar exists: %v", err)
	}
}

func copyXMPFixture(t *testing.T, destination string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "full.xmp"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeMetaEvents(t *testing.T, filename string, actions ...events.Action) {
	t.Helper()
	date := "2026-01-02T00:00:00.000Z"
	source := make([]events.Event, len(actions))
	for index, action := range actions {
		source[index] = events.Event{
			Type: "userAction", ID: "event-" + string(rune('a'+index)),
			Date: &date, TargetIDs: []string{"media"},
			Actions: []events.Action{action},
		}
	}
	if err := events.Append(filename, source); err != nil {
		t.Fatal(err)
	}
}

func metadataStringList(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{value}
	case []string:
		return value
	case []any:
		result := make([]string, len(value))
		for index, item := range value {
			result[index], _ = item.(string)
		}
		return result
	default:
		return nil
	}
}

func readMetaMaps(t *testing.T, filename string) []map[string]any {
	t.Helper()
	document, err := readDatabase(filename)
	if err != nil {
		t.Fatal(err)
	}
	entries := make([]map[string]any, len(document.Data))
	for index, raw := range document.Data {
		if err := json.Unmarshal(raw, &entries[index]); err != nil {
			t.Fatal(err)
		}
	}
	return entries
}

func readExifTags(exiftool, file string) (map[string]any, error) {
	run := func(args ...string) (map[string]any, error) {
		output, err := exec.Command(exiftool, args...).Output()
		if err != nil {
			return nil, err
		}
		var docs []map[string]any
		if err := json.Unmarshal(output, &docs); err != nil {
			return nil, err
		}
		if len(docs) == 0 {
			return map[string]any{}, nil
		}
		return docs[0], nil
	}
	tags, err := run("-json", "-struct", file)
	if err != nil {
		return nil, err
	}
	if numeric, err := run("-json", "-n", "-GPSLatitude", "-GPSLongitude", "-GPSPosition", file); err == nil {
		for _, tag := range []string{"GPSLatitude", "GPSLongitude", "GPSPosition"} {
			if value, ok := numeric[tag]; ok {
				tags[tag] = value
			}
		}
	}
	return tags, nil
}

func TestSidecarKeepsTheTextOfOtherPrograms(t *testing.T) {
	indexFile, _, sourceDir := newCommentSource(t)
	sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
	copyXMPFixture(t, sidecar)
	write := func(args ...string) {
		t.Helper()
		args = append(args, "-overwrite_original", sidecar)
		if output, err := exec.Command("/usr/bin/exiftool", args...).CombinedOutput(); err != nil {
			t.Fatalf("exiftool: %v: %s", err, output)
		}
	}
	write(
		"-XMP-dc:Description-x-default=Babička u řeky, 1961\nvlevo teta",
		"-XMP-dc:Description-cs-CZ=česky",
		"-XMP-dc:Subject+=Foreign", "-XMP-digiKam:TagsList+=People/Babi",
		"-XMP-lr:HierarchicalSubject+=People|Babi",
	)
	raw := []byte(`{"id":"x","files":[{"index":"photos","filename":"one.jpg"}]}`)
	source := []events.Event{}
	check := func(event events.Event, description string, tags ...string) {
		t.Helper()
		source = append(source, event)
		if err := WriteEntry(testRoots(t, indexFile), raw, source, "/usr/bin/exiftool"); err != nil {
			t.Fatal(err)
		}
		found, err := readExifTags("/usr/bin/exiftool", sidecar)
		if err != nil {
			t.Fatal(err)
		}
		if found["Description"] != description || found["Description-cs-CZ"] != "česky" ||
			found["GPSLatitude"] != -38.66418 || found["GPSLongitude"] != 143.10299 {
			t.Fatalf("after %s: %#v", event.ID, found)
		}
		for name, foreign := range map[string]string{
			"Subject": "Foreign", "TagsList": "People/Babi", "HierarchicalSubject": "People|Babi",
		} {
			want := append([]string{"thing3", foreign}, tags...)
			if got := metadataStringList(found[name]); !reflect.DeepEqual(got, want) {
				t.Fatalf("after %s: %s=%v, want %v", event.ID, name, got, want)
			}
		}
	}
	const foreign = "Babička u řeky, 1961\nvlevo teta"
	const date = "2026-01-02T00:00:00.000Z"
	check(commentEvent("t1", "", date, "addTag", "new"), foreign, "new")
	check(commentEvent("c1", "ana", date, "comment", "hello"),
		foreign+"\nana 2026-01-02: hello", "new")
	check(commentEvent("c2", "bo", date, "comment", "again"),
		foreign+"\nana 2026-01-02: hello\nbo 2026-01-02: again", "new")
	check(commentEvent("r1", "ana", date, "removeComment", "c1"),
		foreign+"\nbo 2026-01-02: again", "new")
	check(commentEvent("r2", "bo", date, "removeComment", "c2"), foreign, "new")
	check(commentEvent("t2", "", date, "removeTag", "new"), foreign)
}

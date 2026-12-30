package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	gallerypipeline "github.com/kronael/reveries/go/internal/pipeline"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/storage"
)

type importLifecycleLayout struct {
	sourceDir  string
	indexFile  string
	storageDir string
	database   string
	configFile string
}

type importReportWriter struct {
	lines chan string
}

func (writer *importReportWriter) Write(data []byte) (int, error) {
	writer.lines <- string(data)
	return len(data), nil
}

func TestCLIImportPublishesFirstBatch(t *testing.T) {
	runtime := testCLIRuntime(t)
	layout := newImportLifecycleLayout(t, runtime)
	for i := range 11 {
		filename := filepath.Join(layout.sourceDir, fmt.Sprintf("%02d.jpg", i))
		writeImportLifecycleImage(t, filename, fmt.Sprintf("#%06x", i*0x110b09))
	}
	setNativeToolPath(t, "ffmpeg", "exiftool")
	var calls, entriesDuringSecondBatch int
	probe := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSONResponse(t, writer, map[string]any{
				"name": "probe", "version": "1.0.0", "apiVersion": "1.0",
				"capabilities": []any{map[string]any{
					"name": "batch", "hooks": []string{"extractor"},
					"entrySuffix": "batch.json", "mediaTypes": []string{"image"},
					"fields": []any{map[string]any{"from": "ok", "to": "plugin.ok"}},
				}},
			})
		case "/extract.schema.json":
			writeJSONResponse(t, writer, map[string]any{"type": "object"})
		case "/ready":
			writeJSONResponse(t, writer, map[string]any{"ready": true})
		case "/extract":
			calls++
			if calls == 11 {
				_, entries, err := readDatabase(layout.database)
				if err != nil {
					t.Errorf("read database during second batch: %v", err)
				}
				entriesDuringSecondBatch = len(entries)
			}
			writeJSONResponse(t, writer, map[string]any{"ok": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer probe.Close()
	existing, err := os.ReadFile(layout.configFile)
	if err != nil {
		t.Fatal(err)
	}
	config := string(existing) + "pluginManager:\n  plugins:\n    - url: '" + probe.URL + "'\n"
	if err := os.WriteFile(layout.configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	err = runCLI(t.Context(), []string{
		"run", "import", "--config", layout.configFile,
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if entriesDuringSecondBatch != 10 {
		t.Fatalf("database entries during second batch = %d, want 10", entriesDuringSecondBatch)
	}
	if output.String() != "imported 11 files, extracted 11, database 11 entries\n" {
		t.Fatalf("import output = %q", output.String())
	}
	assertImportLifecycleState(t, layout, 11)
}

func TestCLIImportInitialUpdateAndFullPublishDurableState(t *testing.T) {
	runtime := testCLIRuntime(t)
	layout := newImportLifecycleLayout(t, runtime)
	writeImportLifecycleImage(
		t, filepath.Join(layout.sourceDir, "one.jpg"), "#cc3311",
	)
	setNativeToolPath(t, "ffmpeg", "exiftool")

	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"run", "import", "--config", layout.configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	wantInitial := "imported 1 files, extracted 1, database 1 entries\n"
	if output.String() != wantInitial {
		t.Fatalf("initial output = %q", output.String())
	}
	assertImportLifecycleState(t, layout, 1)

	writeImportLifecycleImage(
		t, filepath.Join(layout.sourceDir, "two.jpg"), "#1166cc",
	)
	output.Reset()
	if err := runCLI(context.Background(), []string{
		"run", "import", "--config", layout.configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if output.String() != "imported 1 files, extracted 1, database 2 entries\n" {
		t.Fatalf("update output = %q", output.String())
	}
	assertImportLifecycleState(t, layout, 2)

	before, err := os.Stat(layout.database)
	if err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if err := runCLI(context.Background(), []string{
		"run", "import", "--config", layout.configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if output.String() != "imported 0 files, extracted 0, database 2 entries\n" {
		t.Fatalf("full no-op output = %q", output.String())
	}
	after, err := os.Stat(layout.database)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() {
		t.Fatalf("no-op database changed: before=%v after=%v", before, after)
	}
	assertImportLifecycleState(t, layout, 2)
}

func TestCLIImportWatchPublishesAddedXMPSidecar(t *testing.T) {
	runtime := testCLIRuntime(t)
	layout := newImportLifecycleLayout(t, runtime)
	imageFile := filepath.Join(layout.sourceDir, "photo.jpg")
	writeImportLifecycleImage(t, imageFile, "#228844")
	setNativeToolPath(t, "ffmpeg", "exiftool")
	reports := &importReportWriter{lines: make(chan string, 8)}
	runtime.out = reports
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		done <- gallerypipeline.Watch(ctx, gallerypipeline.ImportOptions{
			Sources: []gallerypipeline.Source{{
				Directory: layout.sourceDir, IndexFile: layout.indexFile,
			}},
			StorageDir: layout.storageDir, DatabaseFile: layout.database,
		}, gallerypipeline.WatchOptions{
			PollInterval: 10 * time.Millisecond, Delay: 0, MaxDelay: 0,
			ImportOnStart: true,
		}, func(result gallerypipeline.ImportResult, runErr error) error {
			if runErr != nil {
				_, err := fmt.Fprintf(reports, "import failed: %v\n", runErr)
				return err
			}
			_, err := fmt.Fprintf(reports, "imported %d files, extracted %d, database %d entries\n", result.Indexed, result.Extracted, result.Entries)
			return err
		})
	}()
	first := waitImportReport(t, reports.lines)
	if first != "imported 1 files, extracted 1, database 1 entries\n" {
		cancel()
		t.Fatalf("startup report = %q", first)
	}
	_, entries, err := readDatabase(layout.database)
	if err != nil || len(entries) != 1 || len(entries[0].Fields["tags"].([]any)) != 0 {
		cancel()
		t.Fatalf("startup entries = %+v, error = %v", entries, err)
	}
	sidecarFile := imageFile + ".xmp"
	stagedSidecar := filepath.Join(runtime.workingDir, "photo.xmp")
	command := exec.Command(
		"/usr/bin/exiftool", "-o", stagedSidecar,
		"-XMP-dc:Subject=thing3", imageFile,
	)
	if output, err := command.CombinedOutput(); err != nil {
		cancel()
		t.Fatalf("create XMP sidecar: %v: %s", err, output)
	}
	if err := os.Rename(stagedSidecar, sidecarFile); err != nil {
		cancel()
		t.Fatal(err)
	}
	second := waitImportReport(t, reports.lines)
	if second != "imported 2 files, extracted 2, database 1 entries\n" {
		cancel()
		t.Fatalf("sidecar report = %q", second)
	}
	cancel()
	err = <-done
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("watch stop error = %T %v", err, err)
	}
	index, exists, err := galleryindex.Read(layout.indexFile)
	if err != nil || !exists || len(index.Data) != 2 {
		t.Fatalf("index = %+v, exists = %v, error = %v", index, exists, err)
	}
	var sidecar galleryindex.Entry
	for _, entry := range index.Data {
		if entry.Filename == "photo.jpg.xmp" {
			sidecar = entry
		}
	}
	if sidecar.SHA1Sum == "" {
		t.Fatal("sidecar is missing from the durable index")
	}
	artifactFile := storage.EntryFilename(
		layout.storageDir, sidecar.SHA1Sum, "exif.json",
	)
	artifact, err := os.ReadFile(artifactFile)
	if err != nil {
		t.Fatalf("sidecar exif artifact: %v", err)
	}
	if !strings.Contains(string(artifact), `"Subject":["thing3"]`) {
		t.Fatalf("sidecar exif artifact = %s", artifact)
	}
	_, entries, err = readDatabase(layout.database)
	var tags any
	if len(entries) == 1 {
		tags = entries[0].Fields["tags"]
	}
	if err != nil || len(entries) != 1 || !reflect.DeepEqual(
		tags, []any{"thing3"},
	) {
		t.Fatalf("updated tags = %#v, entries = %d, error = %v", tags, len(entries), err)
	}
}

func newImportLifecycleLayout(
	t *testing.T,
	runtime cliRuntime,
) importLifecycleLayout {
	t.Helper()
	layout := importLifecycleLayout{
		sourceDir:  filepath.Join(runtime.workingDir, "photos"),
		indexFile:  filepath.Join(runtime.workingDir, "photos.idx"),
		storageDir: filepath.Join(runtime.workingDir, "storage"),
		database:   filepath.Join(runtime.workingDir, "database.db"),
		configFile: filepath.Join(runtime.workingDir, "reveries.config.yml"),
	}
	if err := os.Mkdir(layout.sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := "sources:\n  - dir: '" + layout.sourceDir +
		"'\n    index: '" + layout.indexFile + "'\n" +
		"storage: {dir: '" + layout.storageDir + "'}\n" +
		"database: {file: '" + layout.database + "'}\n" +
		"extractor:\n  geoReverse: {geonames: ''}\n  apiServer: {url: ''}\n"
	if err := os.WriteFile(layout.configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return layout
}

func writeImportLifecycleImage(t *testing.T, filename, colour string) {
	t.Helper()
	command := exec.Command(
		"/usr/bin/convert", "-size", "128x128",
		"gradient:"+colour+"-#ffffff", "-quality", "100", filename,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create image: %v: %s", err, output)
	}
}

func assertImportLifecycleState(
	t *testing.T,
	layout importLifecycleLayout,
	wantEntries int,
) {
	t.Helper()
	index, exists, err := galleryindex.Read(layout.indexFile)
	if err != nil || !exists || len(index.Data) != wantEntries {
		t.Fatalf("index entries = %d, exists = %v, error = %v", len(index.Data), exists, err)
	}
	_, entries, err := readDatabase(layout.database)
	if err != nil || len(entries) != wantEntries {
		t.Fatalf("database entries = %d, error = %v", len(entries), err)
	}
	ids := make([]string, len(index.Data))
	for position, item := range index.Data {
		ids[position] = item.SHA1Sum
		if entries[position].Fields["type"] != "image" {
			t.Errorf("database type = %v", entries[position].Fields["type"])
		}
		for _, suffix := range []string{"exif.json", "image-preview-128.jpg"} {
			filename := storage.EntryFilename(layout.storageDir, item.SHA1Sum, suffix)
			if info, err := os.Stat(filename); err != nil || info.Size() == 0 {
				t.Errorf("artifact %s: info=%v error=%v", filename, info, err)
			}
		}
	}
	journals, err := filepath.Glob(layout.indexFile + ".*.journal")
	if err != nil || len(journals) != 0 {
		t.Fatalf("committed journals = %v, error = %v", journals, err)
	}
}

func waitImportReport(t *testing.T, reports <-chan string) string {
	t.Helper()
	select {
	case report := <-reports:
		return report
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for import report")
		return ""
	}
}

func TestCLIImportUsesCachedDescriptorWhileServiceIsDown(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeNativeImage(t, filepath.Join(sourceDir, "one.jpg"))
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
	if _, err := plugins.LoadServicesInto(context.Background(), plugins.NewExtensionRegistry(), []string{service.URL}, plugins.ServiceOptions{CacheFile: cacheFile}); err != nil {
		t.Fatal(err)
	}
	service.Close()
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := fmt.Sprintf(
		"sources:\n  - dir: %q\n    index: %q\nstorage:\n  dir: %q\ndatabase:\n  file: %q\npluginManager:\n  plugins:\n    - url: %q\n"+
			"extractor: {geoReverse: {geonames: ''}, apiServer: {url: ''}}\n",
		sourceDir, indexFile, storageDir, databaseFile, service.URL,
	)
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{"run", "import", "--config", configFile}, runtime); err != nil {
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

func TestCLIImportReturnsNonzeroForChildFailure(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "broken.jpg"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(runtime.workingDir, "storage")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := fmt.Sprintf(
		"sources:\n  - dir: %q\n    index: %q\nstorage:\n  dir: %q\ndatabase:\n  file: %q\nextractor: {geoReverse: {geonames: ''}}\n",
		sourceDir, filepath.Join(runtime.workingDir, "photos.idx"), storageDir,
		filepath.Join(runtime.workingDir, "database.db"),
	)
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runCLI(context.Background(), []string{"run", "import", "--config", configFile}, runtime)
	var exit *cliExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("error=%T %v", err, err)
	}
	manifest, readErr := os.ReadFile(filepath.Join(storageDir, "extraction-failures.ndjson"))
	if readErr != nil || !strings.Contains(string(manifest), "broken.jpg") {
		t.Fatalf("manifest=%q err=%v", manifest, readErr)
	}
}

func TestCLIImportKeepsGoingPastADamagedPhoto(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(sourceDir, "a-damaged.jpg")
	plasma := func() {
		t.Helper()
		output, err := exec.Command("/usr/bin/convert", "-size", "640x480", "-seed", "1",
			"plasma:", damaged).CombinedOutput()
		if err != nil {
			t.Fatalf("create native image: %v: %s", err, output)
		}
	}
	plasma()
	if err := os.Truncate(damaged, 400); err != nil {
		t.Fatal(err)
	}
	// more photos than the first index batch takes
	for number := range 12 {
		name := filepath.Join(sourceDir, fmt.Sprintf("good-%02d.jpg", number))
		output, err := exec.Command("/usr/bin/convert", "-size", "160x120",
			fmt.Sprintf("xc:#%02x6699", number*16), name).CombinedOutput()
		if err != nil {
			t.Fatalf("create native image: %v: %s", err, output)
		}
	}
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := fmt.Sprintf(
		"sources:\n  - dir: %q\n    index: %q\nstorage:\n  dir: %q\ndatabase:\n  file: %q\n"+
			"extractor: {geoReverse: {geonames: ''}, apiServer: {url: ''}}\n",
		sourceDir, filepath.Join(runtime.workingDir, "photos.idx"),
		filepath.Join(runtime.workingDir, "storage"), databaseFile,
	)
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func() (string, error) {
		t.Helper()
		var log bytes.Buffer
		runtime.err = &log
		err := runCLI(context.Background(), []string{"run", "import", "--config", configFile}, runtime)
		return log.String(), err
	}
	previews := func() (int, int) {
		t.Helper()
		_, entries, err := readDatabase(databaseFile)
		if err != nil {
			t.Fatal(err)
		}
		with := 0
		for _, entry := range entries {
			if strings.Contains(string(entry.Raw()), "image-preview-") {
				with++
			}
		}
		return len(entries), with
	}

	log, err := run()
	var exit *cliExitError
	if !errors.As(err, &exit) || exit.Code != 1 ||
		err.Error() != "cannot read 1 files: photos:a-damaged.jpg" {
		t.Fatalf("error=%v", err)
	}
	if strings.Count(log, "Cannot read photos:a-damaged.jpg: run ffmpeg:") != 1 {
		t.Fatalf("log=%s", log)
	}
	if entries, with := previews(); entries != 13 || with != 12 {
		t.Fatalf("entries=%d with previews=%d", entries, with)
	}
	if log, err = run(); err != nil || strings.Contains(log, "Cannot read") {
		t.Fatalf("unchanged file tried again: err=%v log=%s", err, log)
	}
	plasma()
	if log, err = run(); err != nil {
		t.Fatalf("err=%v log=%s", err, log)
	}
	if entries, with := previews(); entries != 13 || with != 13 {
		t.Fatalf("after repair entries=%d with previews=%d", entries, with)
	}
}

func writeNativeImage(t *testing.T, filename string) {
	t.Helper()
	command := exec.Command("/usr/bin/convert", "-size", "128x96", "gradient:#cc3311-#1166cc", filename)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create native image: %v: %s", err, output)
	}
}

func setNativeToolPath(t *testing.T, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatalf("required native tool %s: %v", name, err)
		}
		if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

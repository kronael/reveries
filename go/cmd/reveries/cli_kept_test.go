package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kronael/reveries/go/internal/events"
	galleryindex "github.com/kronael/reveries/go/internal/index"
)

func TestCLIExportMetaDryRunWritesNothing(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	writeContractFile(t, filepath.Join(sourceDir, "one.jpg"), "one")
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	writeContractGzip(t, filepath.Join(runtime.workingDir, "database.db"),
		`{"type":"home-gallery/database@1.3.0","created":"old",`+
			`"data":[{"id":"x","files":[{"index":"photos","filename":"one.jpg"}]}]}`)
	date := "2026-01-02T00:00:00.000Z"
	if err := events.Append(filepath.Join(runtime.workingDir, "events.db"), []events.Event{{
		Type: "userAction", ID: "tag", Date: &date, TargetIDs: []string{"x"},
		Actions: []events.Action{{Action: "addTag", Value: "red"}},
	}}); err != nil {
		t.Fatal(err)
	}
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"),
		"sources: [{dir: ./photos, index: ./photos.idx}]\n"+
			"database: {file: ./database.db}\nevents: {file: ./events.db}\n")
	sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
	if err := runCLI(context.Background(), []string{"export", "meta", "--dry-run"}, runtime); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sidecar); !os.IsNotExist(err) {
		t.Fatalf("--dry-run wrote the sidecar: %v", err)
	}
	later := []string{"export", "meta", "--changes-after", "2026-01-03T00:00:00Z"}
	if err := runCLI(context.Background(), later, runtime); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sidecar); !os.IsNotExist(err) {
		t.Fatalf("a change before --changes-after wrote the sidecar: %v", err)
	}
	earlier := []string{"export", "meta", "--changes-after", "2026-01-01T00:00:00Z"}
	if err := runCLI(context.Background(), earlier, runtime); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sidecar); err != nil {
		t.Fatal(err)
	}
}

func TestCLIImportSkipsAFolderWithGalleryignore(t *testing.T) {
	runtime := testCLIRuntime(t)
	layout := newImportLifecycleLayout(t, runtime)
	writeNativeImage(t, filepath.Join(layout.sourceDir, "public.jpg"))
	writeContractFile(t, filepath.Join(layout.sourceDir, "private", ".galleryignore"), "")
	writeImportLifecycleImage(t, filepath.Join(layout.sourceDir, "private", "hidden.jpg"), "#1166cc")
	if err := runCLI(context.Background(), []string{"run", "import", "--config", layout.configFile}, runtime); err != nil {
		t.Fatal(err)
	}
	_, entries, err := readDatabase(layout.database)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %d, error = %v", len(entries), err)
	}
}

func TestCLICancelledRunningImportReturnsSignalExitCode(t *testing.T) {
	// With one photo none waits when the import is cancelled.
	for _, photos := range []int{1, 2} {
		t.Run(strconv.Itoa(photos), func(t *testing.T) { cancelRunningImport(t, photos) })
	}
}

func cancelRunningImport(t *testing.T, photos int) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var interrupted atomic.Bool
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSONResponse(t, writer, map[string]any{
				"name": "slow", "version": "1.0.0", "apiVersion": "1.0",
				"capabilities": []any{map[string]any{
					"name": "slow", "hooks": []string{"extractor"},
					"entrySuffix": "slow.json", "mediaTypes": []string{"image"},
				}},
			})
		case "/extract.schema.json":
			writeJSONResponse(t, writer, map[string]any{"type": "object"})
		case "/ready":
			writeJSONResponse(t, writer, map[string]any{"ready": true})
		case "/extract":
			// the server sees the client leave only after the body is read
			_, _ = io.Copy(io.Discard, request.Body)
			if interrupted.Swap(true) {
				writeJSONResponse(t, writer, map[string]any{})
				return
			}
			cancel()
			<-request.Context().Done()
		default:
			http.NotFound(writer, request)
		}
	}))
	defer service.Close()
	runtime := testCLIRuntime(t)
	layout := newImportLifecycleLayout(t, runtime)
	writeNativeImage(t, filepath.Join(layout.sourceDir, "one.jpg"))
	if photos > 1 {
		writeImportLifecycleImage(t, filepath.Join(layout.sourceDir, "two.jpg"), "#1166cc")
	}
	writeContractFile(t, layout.configFile,
		string(mustReadFile(t, layout.configFile))+"pluginManager: {plugins: [{url: '"+service.URL+"'}]}\n")
	err := runCLI(ctx, []string{"run", "import", "--config", layout.configFile}, runtime)
	var exit *cliExitError
	if !errors.As(err, &exit) || exit.Code != 130 {
		t.Fatalf("error = %v", err)
	}
	failures := filepath.Join(layout.storageDir, "extraction-failures.ndjson")
	if _, err := os.Stat(failures); !os.IsNotExist(err) {
		t.Errorf("a cancelled photo is recorded as failed: %v", err)
	}
	var out strings.Builder
	runtime.out = &out
	if err := runCLI(context.Background(), []string{"run", "import", "--config", layout.configFile}, runtime); err != nil ||
		!strings.Contains(out.String(), "extracted "+strconv.Itoa(photos)+",") {
		t.Errorf("the next import: %v, %s", err, out.String())
	}
}

// A folder that is away is named by the import; a file is no folder at all.
func TestCLIRefusesAPhotoFolderThatIsAFile(t *testing.T) {
	for _, args := range [][]string{{"serve"}, {"run", "import"}} {
		runtime := testCLIRuntime(t)
		writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"),
			"sources: [./photos]\n")
		writeContractFile(t, filepath.Join(runtime.workingDir, "photos"), "")
		err := runCLI(context.Background(), args, runtime)
		if err == nil || !strings.Contains(err.Error(), "sources[0].dir") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

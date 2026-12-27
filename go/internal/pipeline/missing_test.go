package pipeline

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/plugins"
)

type previewRunner struct{ importRunner }

func (runner previewRunner) Run(ctx context.Context, name string, arguments ...string) ([]byte, error) {
	if name == "exiftool" {
		return []byte(`[{"ImageWidth":1920,"ImageHeight":960}]`), nil
	}
	return runner.importRunner.Run(ctx, name, arguments...)
}

type visionStub struct {
	hasText     bool
	failObjects bool
	failText    atomic.Bool
	version     string
	detector    string
	faces       atomic.Int32
	objects     atomic.Int32
	texts       atomic.Int32
}

func (stub *visionStub) services(t *testing.T) *plugins.Services {
	t.Helper()
	capability := func(name string) string {
		return `{"name":"` + name + `","hooks":["extractor","database"],"entrySuffix":"` + name + `.json","mediaTypes":["image"],` +
			`"fields":[{"from":"data","to":"plugin.inferenceVision.` + name + `.data"}]}`
	}
	capabilities := capability("objects")
	if stub.hasText {
		capabilities += "," + capability("text")
	}
	if stub.detector != "" {
		capabilities += "," + capability("faces")
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			_, _ = writer.Write([]byte(`{"name":"inferenceVision","version":"` + cmp.Or(stub.version, "1.2.0") + `","apiVersion":"1.0","capabilities":[` + capabilities + `]}`))
		case "/extract.schema.json":
			_, _ = writer.Write([]byte(`{"type":"object"}`))
		case "/ready":
			_, _ = writer.Write([]byte(`{"ready":"OK"}`))
		case "/extract":
			if request.URL.Query().Get("capability") == "objects" {
				stub.objects.Add(1)
				if stub.failObjects {
					http.Error(writer, "no", http.StatusInternalServerError)
					return
				}
				_, _ = writer.Write([]byte(`{"data":[]}`))
				return
			}
			if request.URL.Query().Get("capability") == "faces" {
				stub.faces.Add(1)
				_, _ = writer.Write([]byte(`{"runtimeVersion":"` + stub.detector + `","data":[]}`))
				return
			}
			stub.texts.Add(1)
			if stub.failText.Load() {
				http.Error(writer, "no", http.StatusInternalServerError)
				return
			}
			_, _ = writer.Write([]byte(`{"data":"PRAHA"}`))
		}
	}))
	t.Cleanup(server.Close)
	services, err := plugins.LoadServicesInto(context.Background(), plugins.NewExtensionRegistry(), []string{server.URL}, plugins.ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return services
}

func countTexts(t *testing.T, databaseFile string) int {
	t.Helper()
	handle, err := os.Open(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close() //nolint:errcheck // read only
	reader, err := gzip.NewReader(handle)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Count(data, []byte(`"PRAHA"`))
}

func TestImportAddsOnlyTheMissingTextToPhotosItAlreadyHas(t *testing.T) {
	root := t.TempDir()
	photos := filepath.Join(root, "photos")
	if err := os.Mkdir(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	const count = missingBatch + 5
	for index := range count {
		name := filepath.Join(photos, fmt.Sprintf("%03d.jpg", index))
		if err := os.WriteFile(name, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := &visionStub{}
	logged := []string{}
	options := ImportOptions{
		Sources:    []Source{{Directory: photos, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: previewRunner{}, Services: before.services(t),
		Logf: func(format string, values ...any) { logged = append(logged, fmt.Sprintf(format, values...)) },
	}
	if _, err := Import(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	if before.objects.Load() != count || countTexts(t, options.DatabaseFile) != 0 {
		t.Fatalf("objects = %d, texts = %d", before.objects.Load(), countTexts(t, options.DatabaseFile))
	}

	after := &visionStub{hasText: true}
	after.failText.Store(true)
	options.Services = after.services(t)
	if _, err := Import(context.Background(), options); err != nil {
		t.Fatalf("a failing text service failed the import: %v", err)
	}
	if after.texts.Load() != missingBatch || len(logged) != 1 {
		t.Fatalf("requests = %d, log = %q", after.texts.Load(), logged)
	}

	after.failText.Store(false)
	after.texts.Store(0)
	result, err := Import(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if after.texts.Load() != count || result.Extracted != count || !result.Changed || countTexts(t, options.DatabaseFile) != count {
		t.Fatalf("requests = %d, result = %+v, texts = %d", after.texts.Load(), result, countTexts(t, options.DatabaseFile))
	}
	if after.objects.Load() != 0 {
		t.Fatalf("objects were computed again %d times", after.objects.Load())
	}
	if result, err = Import(context.Background(), options); err != nil || result.Extracted != 0 || result.Changed || after.texts.Load() != count {
		t.Fatalf("settled import = %+v, %v, requests = %d", result, err, after.texts.Load())
	}
}

func TestImportPublishesTheFieldsThatWorkWhenAnotherFails(t *testing.T) {
	root := t.TempDir()
	photos := filepath.Join(root, "photos")
	if err := os.Mkdir(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(photos, "a.jpg"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	options := ImportOptions{
		Sources:    []Source{{Directory: photos, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: previewRunner{},
	}
	if _, err := Import(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	stub := &visionStub{hasText: true, failObjects: true}
	options.Services = stub.services(t)
	if _, err := Import(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	if countTexts(t, options.DatabaseFile) != 1 {
		t.Fatal("the text of the photo is not in the database")
	}
}

func TestImportRepeatsOldFacesOnce(t *testing.T) {
	root := t.TempDir()
	photos := filepath.Join(root, "photos")
	if err := os.Mkdir(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	const count = missingBatch + 5
	for index := range count {
		name := filepath.Join(photos, fmt.Sprintf("%03d.jpg", index))
		if err := os.WriteFile(name, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := &visionStub{version: "1.2.0", detector: "detector/2:old"}
	options := ImportOptions{
		Sources:    []Source{{Directory: photos, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: previewRunner{}, Services: old.services(t),
	}
	for range 2 {
		if _, err := Import(context.Background(), options); err != nil {
			t.Fatal(err)
		}
	}
	if old.faces.Load() != count {
		t.Fatalf("old requests = %d", old.faces.Load())
	}

	newer := &visionStub{version: "1.3.0", detector: "detector/3:new"}
	options.Services = newer.services(t)
	result, err := Import(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if newer.faces.Load() != count || result.Extracted != count || newer.objects.Load() != 0 {
		t.Fatalf("requests = %d, objects = %d, result = %+v", newer.faces.Load(), newer.objects.Load(), result)
	}
	if result, err = Import(context.Background(), options); err != nil || result.Extracted != 0 || newer.faces.Load() != count {
		t.Fatalf("settled import = %+v, %v, requests = %d", result, err, newer.faces.Load())
	}
}

// An older service after a rollback, or a foreign one, answers what counts as
// old. Asking it again cannot help until its version changes.
func TestImportAsksOnceForFacesThatStayOld(t *testing.T) {
	for _, detector := range []string{"old", "detector/2:back"} {
		t.Run(detector, func(t *testing.T) {
			root := t.TempDir()
			photos := filepath.Join(root, "photos")
			if err := os.Mkdir(photos, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(photos, "a.jpg"), []byte("a"), 0o644); err != nil {
				t.Fatal(err)
			}
			stub := &visionStub{version: "1.3.0", detector: detector}
			options := ImportOptions{
				Sources:    []Source{{Directory: photos, IndexFile: filepath.Join(root, "photos.idx")}},
				StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
				Runner: previewRunner{}, Services: stub.services(t),
			}
			run := func(asked int32) {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if _, err := Import(ctx, options); err != nil || stub.faces.Load() != asked {
					t.Fatalf("import = %v, requests = %d, want %d", err, stub.faces.Load(), asked)
				}
			}
			run(1)
			run(1)
			stub = &visionStub{version: "1.4.0", detector: detector}
			options.Services = stub.services(t)
			run(1)
			run(1)
		})
	}
}

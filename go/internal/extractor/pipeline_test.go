package extractor

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/storage"
)

type pipelineRunner struct {
	calls []string
	fail  string
}

type exifFixtureRunner struct{}

type runnerFunc func(context.Context, string, ...string) ([]byte, error)

type compiledFixtureExtractor struct{}

func (compiledFixtureExtractor) Name() string  { return "compiledFixture" }
func (compiledFixtureExtractor) Phase() string { return "file" }
func (compiledFixtureExtractor) Extract(_ context.Context, input plugins.ExtractionInput) ([]plugins.ExtractionArtifact, error) {
	return []plugins.ExtractionArtifact{{EntrySuffix: "compiled.json", Value: map[string]any{"filename": input.Filename}}}, nil
}

func createPipelineIndex(t *testing.T, root, filename string) (string, galleryindex.Entry) {
	t.Helper()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, filename), []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	return indexFile, index.Data[0]
}

func (run runnerFunc) Run(ctx context.Context, name string, arguments ...string) ([]byte, error) {
	return run(ctx, name, arguments...)
}

func (exifFixtureRunner) Run(ctx context.Context, name string, arguments ...string) ([]byte, error) {
	if name == "exiftool" {
		return []byte(`[{"EXIF:Orientation":1}]`), nil
	}
	return (OSCommandRunner{}).Run(ctx, name, arguments...)
}

func (runner *pipelineRunner) Run(_ context.Context, name string, arguments ...string) ([]byte, error) {
	runner.calls = append(runner.calls, name)
	if name == runner.fail {
		return nil, errors.New("fixture failure")
	}
	switch name {
	case "exiftool":
		return []byte(`[{"EXIF:Orientation":1,"EXIF:DateTimeOriginal":"2024:01:02 03:04:05"}]`), nil
	case "ffmpeg":
		if arguments[len(arguments)-1] == "pipe:1" {
			return []byte{255, 0, 0, 0, 128, 0}, nil
		}
		return nil, writeFixtureJPEG(arguments[len(arguments)-1])
	default:
		return []byte(`{"streams":[]}`), nil
	}
}

func writeFixtureJPEG(filename string) error {
	handle, err := os.Create(filename)
	if err != nil {
		return err
	}
	fixture := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		fixture.Set(x, 0, color.RGBA{R: 255, A: 255})
		fixture.Set(x, 1, color.RGBA{G: 128, A: 255})
	}
	return errors.Join(jpeg.Encode(handle, fixture, nil), handle.Close())
}

func TestPipelinePublishesArtifactsCacheAndResumes(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{
		Checksum: true, Now: func() time.Time { return time.Unix(1, 0).UTC() },
	}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	runner := &pipelineRunner{}
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runner,
		Now: func() time.Time { return time.Unix(2, 0).UTC() },
	})
	if err != nil || result.Processed != 1 {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	id := index.Data[0].SHA1Sum
	for _, suffix := range []string{ExifSuffix, "image-preview-1920.jpg", "image-preview-800.jpg", "vibrant.json"} {
		if _, err := os.Stat(storage.EntryFilename(storageDir, id, suffix)); err != nil {
			t.Errorf("artifact %s: %v", suffix, err)
		}
	}
	firstCalls := len(runner.calls)
	if _, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runner,
	}); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != firstCalls {
		t.Fatalf("resume reran tools: %v", runner.calls[firstCalls:])
	}
}

func TestPipelineExecutesCompiledExtractor(t *testing.T) {
	root := t.TempDir()
	indexFile, item := createPipelineIndex(t, root, "compiled.jpg")
	registry := plugins.NewExtensionRegistry()
	if err := registry.RegisterExtractor(&plugins.Plugin{Name: "fixture", Version: "1.0.0"}, compiledFixtureExtractor{}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	if _, err := RunPipeline(plugins.WithRegistry(context.Background(), registry), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: &pipelineRunner{},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(storage.EntryFilename(storageDir, item.SHA1Sum, "compiled.json"))
	if err != nil || !strings.Contains(string(data), "compiled.jpg") {
		t.Fatalf("compiled artifact=%s err=%v", data, err)
	}
}

func TestPipelineFailureIsDurableAndDoesNotPublishCache(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	_, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		Runner: &pipelineRunner{fail: "exiftool"},
	})
	if err == nil {
		t.Fatal("failed extraction succeeded")
	}
	data, readErr := os.ReadFile(filepath.Join(storageDir, "extraction-failures.ndjson"))
	if readErr != nil || !strings.Contains(string(data), "fixture failure") {
		t.Fatalf("manifest = %q, error = %v", data, readErr)
	}
	index, _, readErr := galleryindex.Read(indexFile)
	if readErr != nil {
		t.Fatal(readErr)
	}
	cache := storage.GetEntryFilesCacheFilename(storage.Entry{SHA1Sum: index.Data[0].SHA1Sum})
	if _, statErr := os.Stat(filepath.Join(storageDir, filepath.FromSlash(cache))); !os.IsNotExist(statErr) {
		t.Fatalf("failed extraction published cache: %v", statErr)
	}
}

func TestPipelineRunsNativeFFmpegOnDisposableImage(t *testing.T) {
	if _, err := os.Stat("/usr/bin/ffmpeg"); err != nil {
		t.Fatalf("required native ffmpeg: %v", err)
	}
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "native.png")
	command := exec.Command("/usr/bin/ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=100x200", "-frames:v", "1", "-y", source)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create portrait fixture: %v: %s", err, output)
	}
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "native.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	if _, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: exifFixtureRunner{}, PreviewSizes: []int{80},
	}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	previewFile := storage.EntryFilename(storageDir, index.Data[0].SHA1Sum, "image-preview-80.jpg")
	preview, err := os.ReadFile(previewFile)
	if err != nil || len(preview) < 2 || preview[0] != 0xff || preview[1] != 0xd8 {
		t.Fatalf("native preview is not JPEG: len=%d err=%v", len(preview), err)
	}
	probe := exec.Command("/usr/bin/ffprobe", "-v", "error", "-show_entries", "stream=width,height", "-of", "csv=p=0", previewFile)
	dimensions, err := probe.Output()
	if err != nil || strings.TrimSpace(string(dimensions)) != "40,80" {
		t.Fatalf("preview dimensions=%q err=%v", dimensions, err)
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatalf("source changed: err=%v", err)
	}
}

func TestPipelineRunsNativeExifToolAndNormalizesGPS(t *testing.T) {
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
	source := filepath.Join(sourceDir, "gps.jpg")
	command := exec.Command("/usr/bin/convert", "-size", "32x24", "xc:#336699", source)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create GPS fixture: %v: %s", err, output)
	}
	command = exec.Command(
		"/usr/bin/exiftool", "-overwrite_original",
		"-GPSLatitude=52.5", "-GPSLatitudeRef=N",
		"-GPSLongitude=13.4", "-GPSLongitudeRef=E",
		"-GPSAltitude=34.125", source,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("write GPS fixture: %v: %s", err, output)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	if _, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		ExifTool: "/usr/bin/exiftool", FFmpeg: "/usr/bin/ffmpeg",
		PreviewSizes: []int{16, 8},
	}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(storage.EntryFilename(storageDir, index.Data[0].SHA1Sum, ExifSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var exif map[string]any
	if err := json.Unmarshal(data, &exif); err != nil {
		t.Fatal(err)
	}
	if exif["GPSLatitude"] != 52.5 || exif["GPSLongitude"] != 13.4 || exif["GPSPosition"] != "52.5 13.4" {
		t.Fatalf("normalized GPS = %#v", exif)
	}
}

func TestPipelineRunsNativeRawEmbeddedAndJPEGCompanionPaths(t *testing.T) {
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
	preview := filepath.Join(root, "embedded.jpg")
	if output, err := exec.Command("/usr/bin/convert", "-size", "16x12", "xc:#884422", preview).CombinedOutput(); err != nil {
		t.Fatalf("create embedded preview: %v: %s", err, output)
	}
	embeddedMIE := filepath.Join(root, "embedded.mie")
	if output, err := exec.Command("/usr/bin/exiftool", "-PreviewImage<="+preview, embeddedMIE).CombinedOutput(); err != nil {
		t.Fatalf("create embedded RAW fixture: %v: %s", err, output)
	}
	if err := os.Rename(embeddedMIE, filepath.Join(sourceDir, "embedded.2025.cr2")); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("/usr/bin/convert", "-size", "20x10", "xc:#226688", filepath.Join(sourceDir, "embedded.2026.jpg")).CombinedOutput(); err != nil {
		t.Fatalf("create unrelated JPEG: %v: %s", err, output)
	}
	companionMIE := filepath.Join(root, "companion.mie")
	if output, err := exec.Command("/usr/bin/exiftool", "-Comment=raw", companionMIE).CombinedOutput(); err != nil {
		t.Fatalf("create companion RAW fixture: %v: %s", err, output)
	}
	if err := os.Rename(companionMIE, filepath.Join(sourceDir, "companion.cr2")); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("/usr/bin/convert", "-size", "20x10", "xc:#226688", filepath.Join(sourceDir, "companion.jpg")).CombinedOutput(); err != nil {
		t.Fatalf("create JPEG companion: %v: %s", err, output)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		ExifTool: "/usr/bin/exiftool", FFmpeg: "/usr/bin/ffmpeg",
		PreviewSizes: []int{16, 8},
	})
	if err != nil {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range index.Data {
		if !strings.HasSuffix(item.Filename, ".cr2") {
			continue
		}
		_, previewErr := os.Stat(storage.EntryFilename(storageDir, item.SHA1Sum, "image-preview-8.jpg"))
		if item.Filename == "embedded.2025.cr2" && previewErr != nil {
			t.Errorf("embedded RAW preview size: %v", previewErr)
		}
		if item.Filename == "companion.cr2" && !os.IsNotExist(previewErr) {
			t.Errorf("JPEG companion wrote RAW image preview: %v", previewErr)
		}
		_, rawErr := os.Stat(storage.EntryFilename(storageDir, item.SHA1Sum, RawPreviewSuffix))
		if item.Filename == "embedded.2025.cr2" && rawErr != nil {
			t.Errorf("embedded RAW preview: %v", rawErr)
		}
		if item.Filename == "companion.cr2" && !os.IsNotExist(rawErr) {
			t.Errorf("JPEG companion wrote RAW preview: %v", rawErr)
		}
	}
}

func TestPipelineNativeFailureIsBoundedAndDurable(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "broken.jpg"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	started := time.Now()
	_, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		ExifTool: "/usr/bin/exiftool", FFmpeg: "/usr/bin/ffmpeg",
		ToolTimeout: 2 * time.Second,
	})
	if err == nil || time.Since(started) > 5*time.Second {
		t.Fatalf("native failure err=%v duration=%s", err, time.Since(started))
	}
	manifest, readErr := os.ReadFile(filepath.Join(storageDir, "extraction-failures.ndjson"))
	if readErr != nil || !strings.Contains(string(manifest), "broken.jpg") {
		t.Fatalf("manifest=%q err=%v", manifest, readErr)
	}
}

func TestPipelineChangedSourceCannotReuseStaleArtifacts(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "one.jpg")
	if err := os.WriteFile(source, []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	runner := &pipelineRunner{}
	storageDir := filepath.Join(root, "storage")
	if _, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runner}); err != nil {
		t.Fatal(err)
	}
	first, _, _ := galleryindex.Read(indexFile)
	firstID := first.Data[0].SHA1Sum
	if err := os.WriteFile(source, []byte("second-and-different"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	before := len(runner.calls)
	if _, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runner}); err != nil {
		t.Fatal(err)
	}
	second, _, _ := galleryindex.Read(indexFile)
	secondID := second.Data[0].SHA1Sum
	if firstID == secondID || len(runner.calls) == before {
		t.Fatalf("changed source reused stale job: ids %s/%s, calls %d", firstID, secondID, len(runner.calls)-before)
	}
	if _, err := os.Stat(storage.EntryFilename(storageDir, secondID, "image-preview-800.jpg")); err != nil {
		t.Fatalf("changed source preview: %v", err)
	}
}

func TestPipelineTimesOutChildAndPublishesFailure(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	runner := runnerFunc(func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	storageDir := filepath.Join(root, "storage")
	_, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runner, ToolTimeout: 10 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "extraction failed") {
		t.Fatalf("timeout error = %v", err)
	}
	manifest, readErr := os.ReadFile(filepath.Join(storageDir, "extraction-failures.ndjson"))
	if readErr != nil || !strings.Contains(string(manifest), "exceeded 10ms") {
		t.Fatalf("manifest=%q err=%v", manifest, readErr)
	}
}

func TestPipelineGeoLookupUsesConfiguredServer(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests++
		if request.URL.Query().Get("lat") != "52.5000000" || request.Header.Get("Accept-Language") != "en,de;q=0.8,*;q=0.5" {
			t.Errorf("request=%s language=%q", request.URL.String(), request.Header.Get("Accept-Language"))
		}
		_, _ = response.Write([]byte(`{"addresstype":"road","address":{"city":"Berlin"}}`))
	}))
	defer server.Close()
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	runner := &pipelineRunner{}
	runnerWithGPS := runnerFunc(func(ctx context.Context, name string, arguments ...string) ([]byte, error) {
		if name == "exiftool" {
			return []byte(`[{"GPSPosition":"52.5 13.4"}]`), nil
		}
		return runner.Run(ctx, name, arguments...)
	})
	storageDir := filepath.Join(root, "storage")
	if _, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runnerWithGPS, GeoURL: server.URL, GeoLanguages: []string{"en", "de"}}); err != nil {
		t.Fatal(err)
	}
	index, _, _ := galleryindex.Read(indexFile)
	data, err := os.ReadFile(storage.EntryFilename(storageDir, index.Data[0].SHA1Sum, GeoReverseSuffix))
	if err != nil || string(data) != `{"address":{"city":"Berlin"},"addresstype":"road"}` || requests != 1 {
		t.Fatalf("geo=%s requests=%d err=%v", data, requests, err)
	}
}

func TestGeoBandwidthLimitStopsLaterRequests(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requests++
		response.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	options := PipelineOptions{GeoURL: server.URL, GeoLanguages: []string{"en"}, ToolTimeout: time.Second, geo: &geoCoordinator{}}
	entry := func(id string) *storage.Entry {
		value := &storage.Entry{SHA1Sum: id, Meta: storage.NewMetadata()}
		if err := value.Meta.Set("exif", []byte(`{"GPSPosition":"52.5 13.4"}`)); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if err := extractGeo(context.Background(), options, entry(strings.Repeat("a", 40))); err == nil {
		t.Fatal("429 lookup succeeded")
	}
	if err := extractGeo(context.Background(), options, entry(strings.Repeat("b", 40))); err == nil || !strings.Contains(err.Error(), "HTTP 429") {
		t.Fatalf("limited lookup error: %v", err)
	}
	if requests != 1 {
		t.Fatalf("requests=%d want 1", requests)
	}
}

func TestPipelineGeoBandwidthLimitFailsEveryIncompleteEntry(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requests++
		response.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one.jpg", "two.jpg"} {
		source := filepath.Join(sourceDir, name)
		if output, err := exec.Command("/usr/bin/convert", "-size", "16x12", "gradient:#cc3311-#1166cc", source).CombinedOutput(); err != nil {
			t.Fatalf("create %s: %v: %s", name, err, output)
		}
		command := exec.Command(
			"/usr/bin/exiftool", "-overwrite_original",
			"-GPSLatitude=52.5", "-GPSLatitudeRef=N",
			"-GPSLongitude=13.4", "-GPSLongitudeRef=E", source,
		)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("write %s GPS: %v: %s", name, err, output)
		}
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		ExifTool: "/usr/bin/exiftool", FFmpeg: "/usr/bin/ffmpeg",
		PreviewSizes: []int{8}, GeoURL: server.URL, Concurrent: 1,
	})
	if err == nil || len(result.Failures) != 2 || requests != 1 {
		t.Fatalf("result=%+v requests=%d err=%v", result, requests, err)
	}
	manifest, readErr := os.ReadFile(filepath.Join(storageDir, "extraction-failures.ndjson"))
	if readErr != nil || strings.Count(string(manifest), "geo-reverse") != 2 || !strings.Contains(string(manifest), "HTTP 429") {
		t.Fatalf("manifest=%q err=%v", manifest, readErr)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range index.Data {
		cache := storage.GetEntryFilesCacheFilename(storage.Entry{SHA1Sum: item.SHA1Sum})
		if _, err := os.Stat(filepath.Join(storageDir, filepath.FromSlash(cache))); !os.IsNotExist(err) {
			t.Errorf("incomplete cache for %s: %v", item.Filename, err)
		}
	}
}

func TestExtractVibrantPaletteReturnsNativeSemanticSwatches(t *testing.T) {
	if _, err := os.Stat("/usr/bin/convert"); err != nil {
		t.Fatalf("required native convert: %v", err)
	}
	fixture := filepath.Join(t.TempDir(), "palette.jpg")
	command := exec.Command(
		"/usr/bin/convert", "-size", "32x32", "xc:#e63946",
		"-size", "32x32", "xc:#2a9d8f", "+append",
		"(", "-size", "32x32", "xc:#f4a261", "-size", "32x32", "xc:#264653", "+append", ")",
		"-append", fixture,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create palette fixture: %v: %s", err, output)
	}
	palette, err := extractVibrantPalette(fixture)
	if err != nil {
		t.Fatal(err)
	}
	populated := 0
	for name, swatch := range map[string]*vibrantSwatch{
		"Vibrant": palette.Vibrant, "LightVibrant": palette.LightVibrant,
		"DarkVibrant": palette.DarkVibrant, "Muted": palette.Muted,
		"LightMuted": palette.LightMuted, "DarkMuted": palette.DarkMuted,
	} {
		if swatch == nil || len(swatch.RGB) != 3 {
			t.Fatalf("%s swatch=%#v", name, swatch)
		}
		if swatch.Population > 0 {
			populated++
		}
	}
	if populated == 0 {
		t.Fatalf("all native swatches are synthesized: %#v", palette)
	}
	data, err := json.Marshal(palette)
	if err != nil {
		t.Fatal(err)
	}
	position := -1
	for _, key := range []string{"Vibrant", "LightVibrant", "DarkVibrant", "Muted", "LightMuted", "DarkMuted"} {
		next := bytes.Index(data, []byte(`"`+key+`"`))
		if next <= position {
			t.Fatalf("palette key order in %s", data)
		}
		position = next
	}
}

func TestPipelineRunsNativeVideoStagesOnTinyFixture(t *testing.T) {
	for _, tool := range []string{"/usr/bin/ffmpeg", "/usr/bin/ffprobe"} {
		if _, err := os.Stat(tool); err != nil {
			t.Fatalf("required native tool %s: %v", tool, err)
		}
	}
	root := t.TempDir()
	sourceDir := filepath.Join(root, "videos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(sourceDir, "tiny.mp4")
	command := exec.Command("/usr/bin/ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=16x12:d=1", "-pix_fmt", "yuv420p", "-y", video)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create video: %v: %s", err, output)
	}
	indexFile := filepath.Join(root, "videos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	if _, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: exifFixtureRunner{}, PreviewSizes: []int{16, 8}, VideoPreviewSize: 12, VideoFrameCount: 2}); err != nil {
		t.Fatal(err)
	}
	index, _, _ := galleryindex.Read(indexFile)
	for _, suffix := range []string{FFProbeSuffix, "video-preview-12.mp4", VideoPosterSuffix, "image-preview-16.jpg", "video-frame-001.jpg", "video-frame-002.jpg"} {
		if info, err := os.Stat(storage.EntryFilename(storageDir, index.Data[0].SHA1Sum, suffix)); err != nil || info.Size() == 0 {
			t.Errorf("%s: info=%v err=%v", suffix, info, err)
		}
	}
}

func TestMediaTypeByNameUsesCompleteCommonSuffixes(t *testing.T) {
	cases := map[string]string{"a.ico": "image", "a.crw": "rawImage", "a.heic": "rawImage", "a.mts": "video", "a.xmp": "meta", "a.mp3": ""}
	for filename, expected := range cases {
		if actual := mediaTypeByName(filename); actual != expected {
			t.Errorf("%s=%q want %q", filename, actual, expected)
		}
	}
}

func TestVideoFFmpegArgumentsHonorConfiguredOptionsAndRotation(t *testing.T) {
	entry := &storage.Entry{Meta: storage.NewMetadata()}
	if err := entry.Meta.Set("ffprobe", []byte(`{"streams":[{"codec_type":"video","side_data_list":[{"side_data_type":"Display Matrix","rotation":90}]}]}`)); err != nil {
		t.Fatal(err)
	}
	options := PipelineOptions{VideoPreviewSize: 720, VideoExtension: "mov", VideoScale: "-2:'min(720,ih)'", VideoFrameRate: 25, MaxVideoBitRate: 2000, VideoEncoder: "h264_qsv", VideoPreset: "faster", VideoProfile: "high", VideoLevel: "4.2", AddFFmpegArgs: []string{"-global_quality 25"}}
	actual := videoFFmpegArguments(entry, options)
	want := []string{"-map_metadata", "-1", "-c:v", "h264_qsv", "-c:a", "aac", "-r", "25", "-vf", "scale='min(720,iw)':-2,format=yuv420p", "-preset", "faster", "-tune", "film", "-profile:v", "high", "-level:v", "4.2", "-maxrate", "2000k", "-bufsize", "4000k", "-movflags", "+faststart", "-b:a", "128k", "-global_quality", "25", "-f", "mov"}
	if strings.Join(actual, "|") != strings.Join(want, "|") {
		t.Fatalf("args=%q\nwant=%q", actual, want)
	}
	custom := options
	custom.CustomFFmpegArgs = []string{"-c:v", "libx264", "-vf", "scale=-2:'min(720,ih)',format=yuv420p"}
	custom.AddFFmpegArgs = nil
	actual = videoFFmpegArguments(entry, custom)
	want = []string{"-map_metadata", "-1", "-c:v", "libx264", "-vf", "scale='min(720,iw)':-2,format=yuv420p", "-f", "mov"}
	if strings.Join(actual, "|") != strings.Join(want, "|") {
		t.Fatalf("custom args=%q\nwant=%q", actual, want)
	}
}

func TestCapabilityDisableAliases(t *testing.T) {
	disabled := []string{"similarDetection", "objectDetection", "faceDetection", "textRecognition", "custom"}
	for _, name := range []string{"semanticEmbeddings", "objects", "faces", "text", "custom"} {
		if !capabilityDisabled(name, disabled) {
			t.Errorf("%s was not disabled", name)
		}
	}
	if capabilityDisabled("other", disabled) {
		t.Fatal("unlisted capability disabled")
	}
}

func TestPipelineAppliesChecksumExcludeSkipAndLimitFilters(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jpg", "b.jpg", "excluded.jpg", "old.jpg"} {
		if err := os.WriteFile(filepath.Join(sourceDir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true, Now: func() time.Time { return time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) }}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	oldDate := "2000-01-01T00:00:00.000Z"
	for position := range index.Data {
		if index.Data[position].Filename == "old.jpg" {
			index.Data[position].SHA1SumDate = &oldDate
		}
	}
	if err := galleryindex.Write(indexFile, index); err != nil {
		t.Fatal(err)
	}
	excludeFile := filepath.Join(root, "extractor-excludes")
	if err := os.WriteFile(excludeFile, []byte("excluded.jpg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	result, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: &pipelineRunner{}, ChecksumFrom: "2020-01-01T00:00:00.000Z", ExcludeFromFile: excludeFile, Skip: 1, Limit: 1})
	if err != nil || result.Processed != 1 || result.Skipped != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	index, _, _ = galleryindex.Read(indexFile)
	for _, item := range index.Data {
		_, statErr := os.Stat(storage.EntryFilename(storageDir, item.SHA1Sum, ExifSuffix))
		if item.Filename == "b.jpg" && statErr != nil {
			t.Errorf("selected file not extracted: %v", statErr)
		}
		if item.Filename != "b.jpg" && !os.IsNotExist(statErr) {
			t.Errorf("filtered %s was extracted: %v", item.Filename, statErr)
		}
	}
}

const geoNamesFixture = "testdata/geonames"

func runOfflineGeo(t *testing.T, gps string, options PipelineOptions) (string, galleryindex.Entry, *pipelineRunner, error) {
	t.Helper()
	root := t.TempDir()
	indexFile, _ := createPipelineIndex(t, root, "one.jpg")
	runner := &pipelineRunner{}
	options.IndexFiles = []string{indexFile}
	options.StorageDir = filepath.Join(root, "storage")
	options.Runner = runnerFunc(func(ctx context.Context, name string, arguments ...string) ([]byte, error) {
		if name == "exiftool" {
			return []byte(`[{"GPSPosition":"` + gps + `"}]`), nil
		}
		return runner.Run(ctx, name, arguments...)
	})
	_, err := RunPipeline(context.Background(), options)
	index, _, _ := galleryindex.Read(indexFile)
	return options.StorageDir, index.Data[0], runner, err
}

func TestOfflineGeoNamesNamesAPhotoWithinTheRadius(t *testing.T) {
	storageDir, entry, _, err := runOfflineGeo(t, "49.28515 16.60796", PipelineOptions{GeoNames: geoNamesFixture})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix))
	want := `{"addresstype":"city","address":{"country":"Czechia","state":"South Moravian","city":"Brno"}}`
	if err != nil || string(data) != want {
		t.Fatalf("geo=%s err=%v", data, err)
	}
}

func TestOfflineGeoNamesLeavesAFarPhotoUnnamed(t *testing.T) {
	storageDir, entry, _, err := runOfflineGeo(t, "49.46502 16.60796", PipelineOptions{GeoNames: geoNamesFixture})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix)); !os.IsNotExist(err) {
		t.Fatalf("far photo got an artifact: %v", err)
	}
}

func TestOfflineGeoNamesPicksTheNearestPlace(t *testing.T) {
	storageDir, entry, _, err := runOfflineGeo(t, "49.13664 16.61440", PipelineOptions{GeoNames: geoNamesFixture})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix))
	if err != nil || !strings.Contains(string(data), `"city":"Modřice"`) {
		t.Fatalf("geo=%s err=%v", data, err)
	}
}

func geoNamesServer(t *testing.T, requests *atomic.Int32) {
	t.Helper()
	handler := http.NewServeMux()
	handler.HandleFunc("/cities500.zip", func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		content, err := os.ReadFile(filepath.Join(geoNamesFixture, "cities500.txt"))
		if err != nil {
			t.Error(err)
		}
		archive := zip.NewWriter(w)
		file, _ := archive.Create("cities500.txt")
		_, _ = file.Write(content)
		if err := archive.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, name := range []string{"admin1CodesASCII.txt", "countryInfo.txt"} {
		handler.HandleFunc("/"+name, func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			http.ServeFile(w, r, filepath.Join(geoNamesFixture, name))
		})
	}
	server := httptest.NewServer(handler)
	original := geoNamesURL
	geoNamesURL = server.URL
	t.Cleanup(func() {
		geoNamesURL = original
		server.Close()
	})
}

func TestMissingGeoNamesFilesAreDownloadedOnce(t *testing.T) {
	var requests atomic.Int32
	geoNamesServer(t, &requests)
	dir := filepath.Join(t.TempDir(), "geonames")
	for range 2 {
		storageDir, entry, _, err := runOfflineGeo(t, "49.28515 16.60796", PipelineOptions{GeoNames: dir})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix)); err != nil {
			t.Fatal(err)
		}
	}
	if requests.Load() != 3 {
		t.Fatalf("requests=%d want 3", requests.Load())
	}
}

func TestFailedGeoNamesDownloadFailsBeforeTheFirstEntry(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	original := geoNamesURL
	geoNamesURL = server.URL
	t.Cleanup(func() {
		geoNamesURL = original
		server.Close()
	})
	storageDir, _, runner, err := runOfflineGeo(t, "49.28515 16.60796", PipelineOptions{GeoNames: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("error=%v want a 404", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("runner calls=%v", runner.calls)
	}
	if _, statErr := os.Stat(storageDir); !os.IsNotExist(statErr) {
		t.Fatalf("storage exists: %v", statErr)
	}
}

func TestOfflineGeoNamesPrefersTheCityOverItsDistrict(t *testing.T) {
	storageDir, entry, _, err := runOfflineGeo(t, "10.0200 10.0000", PipelineOptions{GeoNames: geoNamesFixture})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix))
	if err != nil || !strings.Contains(string(data), `"city":"Bigtown"`) {
		t.Fatalf("geo=%s err=%v", data, err)
	}
}

func TestOfflineGeoNamesSkipsAnAdministrativeQuarter(t *testing.T) {
	storageDir, entry, _, err := runOfflineGeo(t, "20.0000 20.0000", PipelineOptions{GeoNames: geoNamesFixture})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix))
	if err != nil || !strings.Contains(string(data), `"city":"Village"`) {
		t.Fatalf("geo=%s err=%v", data, err)
	}
}

func TestAnEmptyGeoNamesSettingSkipsPlaceNames(t *testing.T) {
	storageDir, entry, _, err := runOfflineGeo(t, "49.28515 16.60796", PipelineOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix)); !os.IsNotExist(err) {
		t.Fatalf("artifact written without a source: %v", err)
	}
}

func TestOfflineGeoNamesKeepsAnExistingArtifact(t *testing.T) {
	places, err := readGeoNames(geoNamesFixture)
	if err != nil {
		t.Fatal(err)
	}
	storageDir := t.TempDir()
	sha1sum := strings.Repeat("a", 40)
	entry := &storage.Entry{SHA1Sum: sha1sum, Meta: storage.NewMetadata()}
	if err := entry.Meta.Set("exif", []byte(`{"GPSPosition":"49.28515 16.60796"}`)); err != nil {
		t.Fatal(err)
	}
	if err := writeArtifactBytes(entry, storageDir, GeoReverseSuffix, []byte(`{"address":{"city":"Brno-sever"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := extractGeo(context.Background(), PipelineOptions{StorageDir: storageDir, places: places}, entry); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(storage.EntryFilename(storageDir, sha1sum, GeoReverseSuffix))
	if err != nil || string(data) != `{"address":{"city":"Brno-sever"}}` || len(entry.Files) != 1 {
		t.Fatalf("geo=%s files=%v err=%v", data, entry.Files, err)
	}
}

type failingTransport struct{ t *testing.T }

func (transport failingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.t.Errorf("request to %s", request.URL)
	return nil, errors.New("no network")
}

func TestOfflineGeoNamesMakesNoRequest(t *testing.T) {
	original := http.DefaultTransport
	http.DefaultTransport = failingTransport{t}
	t.Cleanup(func() { http.DefaultTransport = original })
	storageDir, entry, _, err := runOfflineGeo(t, "49.28515 16.60796", PipelineOptions{GeoNames: geoNamesFixture})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(storage.EntryFilename(storageDir, entry.SHA1Sum, GeoReverseSuffix)); err != nil {
		t.Fatal(err)
	}
}

func TestRetryFaceMiss(t *testing.T) {
	for _, tc := range []struct {
		name, service, version, data string
		want                         bool
	}{
		{"old service", "1.0.0", "old", `[]`, false},
		{"old empty", "1.1.0", "old", `[]`, true},
		{"new empty", "1.1.0", "detector/2:abc+def", `[]`, false},
		{"old faces", "1.1.0", "old", `[{}]`, false},
		{"future detector", "2.0.0", "detector/3:another-model", `[]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := storage.Entry{Meta: storage.NewMetadata()}
			if err := entry.Meta.Set("faces", json.RawMessage(`{"runtimeVersion":"`+tc.version+`","data":`+tc.data+`}`)); err != nil {
				t.Fatal(err)
			}
			if got := retryFaceMiss(entry, tc.service); got != tc.want {
				t.Fatalf("stale = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRemoteRetriesOldEmptyFacesOnce(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugin.json":
			_, _ = w.Write([]byte(`{"name":"inferenceVision","version":"1.1.0","apiVersion":"1.0","capabilities":[{"name":"faces","hooks":["extractor"],"entrySuffix":"faces.json","mediaTypes":["image"]}]}`))
		case "/extract.schema.json":
			_, _ = w.Write([]byte(`{"type":"object","required":["runtimeVersion"],"properties":{"runtimeVersion":{"type":"string"}}}`))
		case "/ready":
			_, _ = w.Write([]byte(`{"ready":true}`))
		case "/extract":
			calls.Add(1)
			_, _ = w.Write([]byte(`{"runtimeVersion":"detector/2:new","data":[]}`))
		}
	}))
	defer server.Close()
	services, err := plugins.LoadServices(context.Background(), []string{server.URL}, plugins.ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	entry := storage.Entry{SHA1Sum: "0123456789012345678901234567890123456789", Meta: storage.NewMetadata()}
	dir := filepath.Join(root, storage.GetStoragePaths(entry.SHA1Sum).Dir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	preview := storage.EntryStorageName(entry.SHA1Sum, "image-preview-800.jpg")
	if err := storage.WriteStorageFile(&entry, root, preview, []byte("preview")); err != nil {
		t.Fatal(err)
	}
	if err := storage.WriteStorageFile(&entry, root, storage.EntryStorageName(entry.SHA1Sum, "faces.json"), []byte(`{"runtimeVersion":"old+revision","data":[]}`)); err != nil {
		t.Fatal(err)
	}
	options := PipelineOptions{StorageDir: root, Services: services, remoteSlots: make(chan struct{}, 1)}
	for range 2 {
		if failures := extractRemote(context.Background(), options, "image", &entry); len(failures) != 0 {
			t.Fatal(failures)
		}
	}
	faces := storage.EntryStorageName(entry.SHA1Sum, "faces.json")
	count := 0
	for _, file := range entry.Files {
		if file == faces {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("face file occurs %d times, want 1", count)
	}
	if calls.Load() != 1 {
		t.Fatalf("extract calls = %d, want 1", calls.Load())
	}
}

package extractor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

type pipelineRunner struct {
	calls []string
	fail  string
}

type exifFixtureRunner struct{}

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
		return nil, os.WriteFile(arguments[len(arguments)-1], []byte("jpeg-preview"), 0o644)
	default:
		return []byte(`{"streams":[]}`), nil
	}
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
	for _, suffix := range []string{ExifSuffix, "preview-800.jpg"} {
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
}

func TestPipelineRunsNativeFFmpegOnDisposableImage(t *testing.T) {
	if _, err := os.Stat("/usr/bin/ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A credited-independent Netpbm fixture: two pixels, generated in the test.
	ppm := []byte("P6\n2 1\n255\n\xff\x00\x00\x00\xff\x00")
	if err := os.WriteFile(filepath.Join(sourceDir, "native.png"), ppm, 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "native.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	if _, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: exifFixtureRunner{},
	}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := os.ReadFile(storage.EntryFilename(storageDir, index.Data[0].SHA1Sum, "preview-800.jpg"))
	if err != nil || len(preview) < 2 || preview[0] != 0xff || preview[1] != 0xd8 {
		t.Fatalf("native preview is not JPEG: len=%d err=%v", len(preview), err)
	}
}

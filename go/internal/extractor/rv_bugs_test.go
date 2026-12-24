package extractor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/storage"
)

// The extraction failures file follows the umask so another account can read it.
func TestFailuresFilePermissionsFollowUmask(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	dir := t.TempDir()
	if err := writeFailures(dir, []Failure{{Entry: "one.jpg"}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "extraction-failures.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("failures file mode = %v, want 0644 under umask 022", info.Mode().Perm())
	}
}

// A video transcode through renderTranscode gets at least a ten-minute
// budget, not the 30 s default ToolTimeout that nothing configures.
func TestVideoTranscodeIsNotCappedByTheDefaultToolTimeout(t *testing.T) {
	var budget time.Duration
	options := PipelineOptions{Runner: runnerFunc(func(ctx context.Context, _ string, arguments ...string) ([]byte, error) {
		if deadline, ok := ctx.Deadline(); ok {
			budget = time.Until(deadline)
		}
		return nil, os.WriteFile(arguments[len(arguments)-1], []byte("x"), 0o644)
	})}
	setPipelineDefaults(&options)
	options.StorageDir = t.TempDir()
	entry := &storage.Entry{SHA1Sum: "0123456789abcdef"}
	if err := renderTranscode(context.Background(), options, entry, "video.mp4", options.FFmpeg, "-i", "in"); err != nil {
		t.Fatal(err)
	}
	if budget != 0 && budget < 10*time.Minute {
		t.Fatalf("video transcode budget is %s, want at least 10m", budget)
	}
}

func TestStillRenderKeepsTheToolTimeout(t *testing.T) {
	var budget time.Duration
	options := PipelineOptions{Runner: runnerFunc(func(ctx context.Context, _ string, arguments ...string) ([]byte, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("still render has no deadline")
		}
		budget = time.Until(deadline)
		return nil, os.WriteFile(arguments[len(arguments)-1], []byte("x"), 0o644)
	})}
	setPipelineDefaults(&options)
	if _, err := renderFile(context.Background(), options, ".jpg", options.FFmpeg, "-i", "in"); err != nil {
		t.Fatal(err)
	}
	if budget > defaultToolTimeout {
		t.Fatalf("still render budget is %s, want at most %s", budget, defaultToolTimeout)
	}
}

var previewScaleArgument = regexp.MustCompile(`min\((\d+),iw\)`)

// previewWidthRunner answers exiftool with a bare orientation and renders
// every preview as a JPEG exactly as wide as the requested scale.
func previewWidthRunner(ctx context.Context, name string, arguments ...string) ([]byte, error) {
	if name == "exiftool" {
		return []byte(`[{"EXIF:Orientation":1}]`), nil
	}
	width := 16
	for _, argument := range arguments {
		if match := previewScaleArgument.FindStringSubmatch(argument); match != nil {
			width, _ = strconv.Atoi(match[1])
		}
	}
	handle, err := os.Create(arguments[len(arguments)-1])
	if err != nil {
		return nil, err
	}
	return nil, errors.Join(jpeg.Encode(handle, image.NewRGBA(image.Rect(0, 0, width, width/2)), nil), handle.Close())
}

func previewWidthService(t *testing.T, previewSize int) (*httptest.Server, func() []int) {
	t.Helper()
	var mutex sync.Mutex
	widths := []int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugin.json":
			_ = json.NewEncoder(w).Encode(plugins.RemoteDescriptor{
				Name: "probe", Version: "1.0.0", APIVersion: "1.0",
				Capabilities: []plugins.RemoteCapability{{
					Name: "probe", Hooks: []string{"extractor"}, EntrySuffix: "probe.json", MediaTypes: []string{"image"},
					PreviewSize: previewSize,
				}},
			})
		case "/extract.schema.json":
			_, _ = w.Write([]byte(`{"type":"object"}`))
		case "/ready":
			_, _ = w.Write([]byte(`{"ready":true}`))
		case "/extract":
			body, _ := io.ReadAll(r.Body)
			config, err := jpeg.DecodeConfig(bytes.NewReader(body))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mutex.Lock()
			widths = append(widths, config.Width)
			mutex.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"width": config.Width})
		}
	}))
	t.Cleanup(server.Close)
	return server, func() []int {
		mutex.Lock()
		defer mutex.Unlock()
		return append([]int{}, widths...)
	}
}

// A service plugin receives the preview size it declares, 800 px by default,
// whether or not the previews already exist from an earlier run.
func TestRemoteServiceReceivesItsPreviewSizeOnFreshAndResumedRuns(t *testing.T) {
	for _, test := range []struct {
		name           string
		resumed        bool
		declared, want int
	}{
		{"fresh", false, 0, 800},
		{"resumed", true, 0, 800},
		{"declared", false, 1920, 1920},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			indexFile, _ := createPipelineIndex(t, root, "one.jpg")
			storageDir := filepath.Join(root, "storage")
			runner := runnerFunc(previewWidthRunner)
			if test.resumed {
				if _, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runner}); err != nil {
					t.Fatal(err)
				}
			}
			server, widths := previewWidthService(t, test.declared)
			services, err := plugins.LoadServices(context.Background(), []string{server.URL}, plugins.ServiceOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RunPipeline(context.Background(), PipelineOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, Runner: runner, Services: services}); err != nil {
				t.Fatal(err)
			}
			if got := widths(); len(got) != 1 || got[0] != test.want {
				t.Fatalf("service received preview widths %v, want [%d]", got, test.want)
			}
		})
	}
}

// Extractor excludes follow gitignore semantics as the schema documents:
// a bare "*.png" matches at any depth, "thumbs/" matches a directory at any
// depth, and "!keep.png" re-includes.
func TestExtractorExcludesMatchNestedFiles(t *testing.T) {
	item := func(name string) galleryindex.Entry {
		return galleryindex.Entry{IsFile: true, SHA1Sum: "x", Size: 1, Filename: name}
	}
	excludes, err := extractionExcludes([]string{"*.png", "thumbs/", "!keep.png"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"d/x.png":        false,
		"a/thumbs/x.jpg": false,
		"d/keep.png":     true,
		"d/x.jpg":        true,
		"a/thumbs.jpg":   true,
	} {
		if got := eligibleItem(item(name), "", excludes); got != want {
			t.Errorf("eligibleItem(%s) = %t, want %t", name, got, want)
		}
	}
}

// renderTranscode moves a rendered artifact into storage without holding all
// of it in memory, so a 64 MiB transcode allocates far less than 64 MiB.
func TestRenderTranscodeDoesNotBufferTheWholeOutput(t *testing.T) {
	const size = 64 << 20
	options := PipelineOptions{Runner: runnerFunc(func(_ context.Context, _ string, arguments ...string) ([]byte, error) {
		handle, err := os.OpenFile(arguments[len(arguments)-1], os.O_WRONLY, 0)
		if err != nil {
			return nil, err
		}
		return nil, errors.Join(handle.Truncate(size), handle.Close())
	})}
	setPipelineDefaults(&options)
	options.StorageDir = t.TempDir()
	entry := &storage.Entry{SHA1Sum: "0123456789abcdef"}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := renderTranscode(context.Background(), options, entry, "video.mp4", options.FFmpeg, "-i", "in"); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 16<<20 {
		t.Fatalf("rendering a %d MiB artifact allocated %d MiB, want under 16 MiB", size>>20, grew>>20)
	}
	info, err := os.Stat(storage.EntryFilename(options.StorageDir, entry.SHA1Sum, "video.mp4"))
	if err != nil || info.Size() != size || len(entry.Files) != 1 {
		t.Fatalf("stored artifact %v, %v, entry files %v", info, err, entry.Files)
	}
}

// With no preview of 800 px or less and no poster, the services receive the
// smallest image preview.
func TestInferencePreviewFallsBackToTheSmallestLargerPreview(t *testing.T) {
	for name, test := range map[string]struct {
		files []string
		want  string
	}{
		"only larger":      {[]string{"a-image-preview-1920.jpg", "a-image-preview-1280.jpg"}, "a-image-preview-1280.jpg"},
		"small wins":       {[]string{"a-image-preview-1280.jpg", "a-image-preview-320.jpg"}, "a-image-preview-320.jpg"},
		"poster beats big": {[]string{"a-image-preview-1280.jpg", "a-video-poster.jpg"}, "a-video-poster.jpg"},
		"none":             {[]string{"a-exif.json"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			want := ""
			if test.want != "" {
				want = filepath.Join("dir", test.want)
			}
			if got := inferencePreview(&storage.Entry{Files: test.files}, "dir", inferencePreviewSize); got != want {
				t.Fatalf("inferencePreview = %q, want %q", got, want)
			}
		})
	}
}

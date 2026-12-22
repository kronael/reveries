package extractor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/storage"
)

const (
	nativeDNGFixture  = "native-mosaic.dng"
	nativeHEICFixture = "native-quadrants.heic"
	nativeWebPFixture = "native-quadrants.webp"
)

type nativeConcurrencyRunner struct {
	mutex   sync.Mutex
	active  int
	maximum int
}

type nativeRecordingRunner struct {
	mutex    sync.Mutex
	commands []string
}

func (runner *nativeConcurrencyRunner) Run(
	ctx context.Context,
	name string,
	arguments ...string,
) ([]byte, error) {
	runner.mutex.Lock()
	runner.active++
	runner.maximum = max(runner.maximum, runner.active)
	runner.mutex.Unlock()

	output, err := (OSCommandRunner{}).Run(ctx, name, arguments...)

	runner.mutex.Lock()
	runner.active--
	runner.mutex.Unlock()
	return output, err
}

func (runner *nativeConcurrencyRunner) Maximum() int {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	return runner.maximum
}

func (runner *nativeRecordingRunner) Run(
	ctx context.Context,
	name string,
	arguments ...string,
) ([]byte, error) {
	runner.mutex.Lock()
	runner.commands = append(runner.commands, name)
	runner.mutex.Unlock()
	return (OSCommandRunner{}).Run(ctx, name, arguments...)
}

func (runner *nativeRecordingRunner) Used(name string) bool {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	return slices.Contains(runner.commands, name)
}

func TestNativeCodecFixturesHaveExactFormatsAndDimensions(t *testing.T) {
	requireNativeTools(t, "exiftool")
	fixtures := []struct {
		name       string
		digest     string
		fileType   string
		mimeType   string
		width      float64
		height     float64
		widthKey   string
		heightKey  string
		magicStart string
	}{
		{
			name: nativeHEICFixture, digest: "6d39e28dc4b85d5c9e4905bd21ea35d81eeb65fd4c23d8b4694f3d4553b0c7b3",
			fileType: "HEIC", mimeType: "image/heic", width: 2304, height: 1728,
			widthKey: "File:ImageWidth", heightKey: "File:ImageHeight", magicStart: "ftyp",
		},
		{
			name: nativeWebPFixture, digest: "b2c632d44d920a8dae3a0819022f9b29f362e9f46e6fa8e3335fb684f5313598",
			fileType: "WEBP", mimeType: "image/webp", width: 2400, height: 1600,
			widthKey: "RIFF:ImageWidth", heightKey: "RIFF:ImageHeight", magicStart: "RIFF",
		},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.fileType, func(t *testing.T) {
			filename := nativeFixture(fixture.name)
			data := readNativeFile(t, filename)
			if nativeDigest(data) != fixture.digest {
				t.Fatalf("fixture digest = %s", nativeDigest(data))
			}
			if fixture.magicStart == "ftyp" {
				if len(data) < 12 || string(data[4:8]) != fixture.magicStart {
					t.Fatalf("HEIC box header = %x", data[:min(len(data), 12)])
				}
			} else if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
				t.Fatalf("WebP header = %x", data[:min(len(data), 12)])
			}
			document := nativeExifDocument(
				t, "-G1", "-FileType", "-MIMEType", "-ImageWidth", "-ImageHeight", filename,
			)
			wantType := fixture.fileType
			if wantType == "WEBP" && document["File:FileType"] == "WEBP (lossless)" {
				wantType = "WEBP (lossless)"
			}
			assertNativeValue(t, document, "File:FileType", wantType)
			assertNativeValue(t, document, "File:MIMEType", fixture.mimeType)
			assertNativeValue(t, document, fixture.widthKey, fixture.width)
			assertNativeValue(t, document, fixture.heightKey, fixture.height)
		})
	}
}

func TestNativeDNGFixtureHasSensorMosaicAndEmbeddedJPEG(t *testing.T) {
	requireNativeTools(t, "exiftool")
	filename := nativeFixture(nativeDNGFixture)
	data := readNativeFile(t, filename)
	if nativeDigest(data) != "488d69a3b7e20d4698ea0a50b294401341d8329d3dc6632b51d6bd91501c85c8" {
		t.Fatalf("fixture digest = %s", nativeDigest(data))
	}
	if len(data) < 8 || string(data[:4]) != "II*\x00" {
		t.Fatalf("DNG TIFF header = %x", data[:min(len(data), 8)])
	}
	document := nativeExifDocument(
		t, "-G1", "-validate", "-FileType", "-MIMEType", "-DNGVersion",
		"-IFD0:ImageWidth", "-IFD0:ImageHeight", "-SubIFD:ImageWidth",
		"-SubIFD:ImageHeight", "-SubIFD:BitsPerSample",
		"-SubIFD:PhotometricInterpretation", "-SubIFD:CFARepeatPatternDim",
		"-SubIFD:BlackLevel", "-SubIFD:WhiteLevel", filename,
	)
	want := map[string]any{
		"ExifTool:Validate":                "OK",
		"File:FileType":                    "DNG",
		"File:MIMEType":                    "image/x-adobe-dng",
		"IFD0:DNGVersion":                  "1.4.0.0",
		"IFD0:ImageWidth":                  float64(1024),
		"IFD0:ImageHeight":                 float64(768),
		"SubIFD:ImageWidth":                float64(32),
		"SubIFD:ImageHeight":               float64(24),
		"SubIFD:BitsPerSample":             float64(16),
		"SubIFD:PhotometricInterpretation": "Color Filter Array",
		"SubIFD:CFARepeatPatternDim":       "2 2",
		"SubIFD:BlackLevel":                float64(64),
		"SubIFD:WhiteLevel":                float64(4095),
	}
	for name, value := range want {
		assertNativeValue(t, document, name, value)
	}
	embedded := nativeCommand(t, "exiftool", "-b", "-PreviewImage", filename)
	if nativeDigest(embedded) != "bb098e469443fe44a8629d085013beee343250ec8046a7a406a0c679a0f367b1" {
		t.Fatalf("embedded preview digest = %s", nativeDigest(embedded))
	}
	assertNativeJPEGData(t, embedded, image.Pt(1024, 768))
}

func TestPipelineWebPProducesBoundedJPEGPreview(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	copyNativeFixture(t, sourceDir, nativeWebPFixture, "photo.webp")
	entries := updateNativeIndex(t, sourceDir, indexFile)
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		PreviewSizes: []int{1920},
	})
	if err != nil || result.Processed != 1 || len(result.Failures) != 0 {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	entry := entries["photo.webp"]
	assertNativeArtifacts(t, storageDir, entry, ExifSuffix, "image-preview-1920.jpg", "vibrant.json")
	preview := storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-1920.jpg")
	assertNativeJPEGFile(t, preview, image.Pt(1920, 1280))
	assertNativeQuadrants(t, preview)
}

func TestPipelineHEICProducesRawMetadataAndConfiguredPreviews(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	copyNativeFixture(t, sourceDir, nativeHEICFixture, "photo.heic")
	entries := updateNativeIndex(t, sourceDir, indexFile)
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		PreviewSizes: []int{2048, 1024},
	})
	if err != nil {
		t.Fatalf("HEIC production decoder result = %+v, error = %v", result, err)
	}
	entry := entries["photo.heic"]
	assertNativeArtifacts(
		t, storageDir, entry, ExifSuffix, RawPreviewSuffix, RawPreviewExifSuffix,
		"image-preview-2048.jpg", "image-preview-1024.jpg", "vibrant.json",
	)
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, RawPreviewSuffix),
		image.Pt(2048, 1536),
	)
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-2048.jpg"),
		image.Pt(2048, 1536),
	)
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-1024.jpg"),
		image.Pt(1024, 768),
	)
	assertNativeRawPreviewExif(t, storageDir, entry, 2048, 1536)
}

func TestPipelineDNGExtractsEmbeddedJPEGAndMetadata(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	copyNativeFixture(t, sourceDir, nativeDNGFixture, "photo.dng")
	entries := updateNativeIndex(t, sourceDir, indexFile)
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		PreviewSizes: []int{800, 320, 128},
	})
	if err != nil {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	entry := entries["photo.dng"]
	assertNativeArtifacts(
		t, storageDir, entry, ExifSuffix, RawPreviewSuffix, RawPreviewExifSuffix,
		"image-preview-800.jpg", "image-preview-320.jpg", "image-preview-128.jpg",
		"vibrant.json",
	)
	rawPreview := storage.EntryFilename(storageDir, entry.SHA1Sum, RawPreviewSuffix)
	digest := nativeDigest(readNativeFile(t, rawPreview))
	if digest != "bb098e469443fe44a8629d085013beee343250ec8046a7a406a0c679a0f367b1" {
		t.Fatalf("raw preview digest = %s", digest)
	}
	assertNativeJPEGFile(t, rawPreview, image.Pt(1024, 768))
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-800.jpg"),
		image.Pt(800, 600),
	)
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-320.jpg"),
		image.Pt(320, 240),
	)
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-128.jpg"),
		image.Pt(128, 96),
	)
	assertNativeRawPreviewExif(t, storageDir, entry, 1024, 768)
}

func TestPipelineDNGDoesNotUpscaleEmbeddedPreview(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	copyNativeFixture(t, sourceDir, nativeDNGFixture, "photo.dng")
	entries := updateNativeIndex(t, sourceDir, indexFile)
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		PreviewSizes: []int{1920, 1280, 800},
	})
	if err != nil {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	entry := entries["photo.dng"]
	assertNativeArtifactAbsent(t, storageDir, entry, "image-preview-1920.jpg")
	assertNativeArtifactAbsent(t, storageDir, entry, "image-preview-1280.jpg")
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-800.jpg"),
		image.Pt(800, 600),
	)
}

func TestPipelineRawCompanionOwnsPreviewArtifacts(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	cases := []struct {
		name      string
		fixture   string
		extension string
	}{
		{name: "HEIC", fixture: nativeHEICFixture, extension: ".heic"},
		{name: "DNG", fixture: nativeDNGFixture, extension: ".dng"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
			copyNativeFixture(t, sourceDir, testCase.fixture, "pair"+testCase.extension)
			writeNativeJPEG(t, filepath.Join(sourceDir, "pair.jpg"), image.Rect(0, 0, 320, 240))
			entries := updateNativeIndex(t, sourceDir, indexFile)
			result, err := RunPipeline(context.Background(), PipelineOptions{
				IndexFiles: []string{indexFile}, StorageDir: storageDir,
				PreviewSizes: []int{128},
			})
			if err != nil {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			rawEntry := entries["pair"+testCase.extension]
			assertNativeArtifacts(t, storageDir, rawEntry, ExifSuffix)
			companion := entries["pair.jpg"]
			assertNativeArtifacts(
				t, storageDir, companion, ExifSuffix, "image-preview-128.jpg", "vibrant.json",
			)
			assertNativeJPEGFile(
				t, storage.EntryFilename(storageDir, companion.SHA1Sum, "image-preview-128.jpg"),
				image.Pt(128, 96),
			)
		})
	}
}

func TestPipelineHonorsConfiguredImagePreviewSizes(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	writeNativeJPEG(t, filepath.Join(sourceDir, "photo.jpg"), image.Rect(0, 0, 1200, 600))
	entries := updateNativeIndex(t, sourceDir, indexFile)
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		PreviewSizes: []int{640, 256},
	})
	if err != nil {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	entry := entries["photo.jpg"]
	assertNativeArtifacts(
		t, storageDir, entry, ExifSuffix, "image-preview-640.jpg",
		"image-preview-256.jpg", "vibrant.json",
	)
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-640.jpg"),
		image.Pt(640, 320),
	)
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-256.jpg"),
		image.Pt(256, 128),
	)
}

func TestPipelineSmallImageDoesNotUpscale(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	writeNativeJPEG(t, filepath.Join(sourceDir, "photo.jpg"), image.Rect(0, 0, 640, 480))
	entries := updateNativeIndex(t, sourceDir, indexFile)
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
	})
	if err != nil {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	entry := entries["photo.jpg"]
	assertNativeArtifacts(
		t, storageDir, entry, ExifSuffix, "image-preview-320.jpg",
		"image-preview-128.jpg", "vibrant.json",
	)
	assertNativeArtifactAbsent(t, storageDir, entry, "image-preview-800.jpg")
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-320.jpg"),
		image.Pt(320, 240),
	)
}

func TestPipelineUsesConfiguredNativeImageResizer(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	for _, backend := range []string{"convert", "vipsthumbnail"} {
		t.Run(backend, func(t *testing.T) {
			if _, err := exec.LookPath(backend); err != nil {
				t.Skipf("required native tool %s: %v", backend, err)
			}
			sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
			writeNativeJPEG(
				t, filepath.Join(sourceDir, "photo.jpg"), image.Rect(0, 0, 1200, 600),
			)
			entries := updateNativeIndex(t, sourceDir, indexFile)
			runner := &nativeRecordingRunner{}
			result, err := RunPipeline(context.Background(), PipelineOptions{
				IndexFiles: []string{indexFile}, StorageDir: storageDir,
				PreviewSizes: []int{640, 256}, UseNative: []string{backend}, Runner: runner,
			})
			if err != nil {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			if !runner.Used(backend) {
				t.Fatalf("native commands = %v, want %s", runner.commands, backend)
			}
			entry := entries["photo.jpg"]
			assertNativeArtifacts(
				t, storageDir, entry, ExifSuffix, "image-preview-640.jpg",
				"image-preview-256.jpg", "vibrant.json",
			)
			assertNativeJPEGFile(
				t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-640.jpg"),
				image.Pt(640, 320),
			)
		})
	}
}

func TestPipelineConcurrentOneBoundsNativeCommands(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	writeNativeJPEG(t, filepath.Join(sourceDir, "one.jpg"), image.Rect(0, 0, 320, 240))
	writeNativeJPEG(t, filepath.Join(sourceDir, "two.jpg"), image.Rect(0, 0, 240, 320))
	entries := updateNativeIndex(t, sourceDir, indexFile)
	runner := &nativeConcurrencyRunner{}
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		PreviewSizes: []int{128}, Concurrent: 1, Runner: runner,
	})
	if err != nil || result.Processed != 2 {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	if maximum := runner.Maximum(); maximum != 1 {
		t.Fatalf("maximum native command concurrency = %d", maximum)
	}
	for name, dimensions := range map[string]image.Point{
		"one.jpg": image.Pt(128, 96), "two.jpg": image.Pt(96, 128),
	} {
		entry := entries[name]
		assertNativeJPEGFile(
			t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-128.jpg"),
			dimensions,
		)
	}
}

func TestPipelineHonorsConfiguredVideoDimensionsAndFrameRate(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg", "ffprobe")
	cases := []struct {
		name       string
		sourceSize string
		scale      string
		want       image.Point
	}{
		{name: "preview size and frame rate", sourceSize: "1280x720", want: image.Pt(1138, 640)},
		{
			name: "minimum and maximum scale", sourceSize: "1920x1080",
			scale: "-2:'min(ih,max(320,min(640,ih*.5)))'", want: image.Pt(960, 540),
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
			source := filepath.Join(sourceDir, "video.mp4")
			createNativeVideo(t, source, testCase.sourceSize)
			entries := updateNativeIndex(t, sourceDir, indexFile)
			result, err := RunPipeline(context.Background(), PipelineOptions{
				IndexFiles: []string{indexFile}, StorageDir: storageDir,
				PreviewSizes: []int{128}, VideoPreviewSize: 640,
				VideoFrameRate: 25, VideoFrameCount: 1, VideoScale: testCase.scale,
			})
			if err != nil {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			entry := entries["video.mp4"]
			assertNativeArtifacts(
				t, storageDir, entry, ExifSuffix, FFProbeSuffix, "video-preview-640.mp4",
				VideoPosterSuffix, "image-preview-128.jpg", "video-frame-001.jpg", "vibrant.json",
			)
			preview := storage.EntryFilename(storageDir, entry.SHA1Sum, "video-preview-640.mp4")
			dimensions, frameRate := nativeVideoProbe(t, preview)
			if dimensions != testCase.want || frameRate != "25/1" {
				t.Fatalf("video stream = %dx%d at %s", dimensions.X, dimensions.Y, frameRate)
			}
		})
	}
}

func TestPipelineSmallVideoPosterDoesNotUpscale(t *testing.T) {
	requireNativeTools(t, "exiftool", "ffmpeg", "ffprobe")
	sourceDir, indexFile, storageDir := newNativePipelineDirs(t)
	createNativeVideo(t, filepath.Join(sourceDir, "video.mp4"), "640x360")
	entries := updateNativeIndex(t, sourceDir, indexFile)
	result, err := RunPipeline(context.Background(), PipelineOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		VideoPreviewSize: 320, VideoFrameCount: 1,
	})
	if err != nil {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	entry := entries["video.mp4"]
	assertNativeArtifacts(
		t, storageDir, entry, ExifSuffix, FFProbeSuffix, "video-preview-320.mp4",
		VideoPosterSuffix, "image-preview-320.jpg", "image-preview-128.jpg",
		"video-frame-001.jpg", "vibrant.json",
	)
	assertNativeArtifactAbsent(t, storageDir, entry, "image-preview-800.jpg")
	assertNativeJPEGFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, "image-preview-320.jpg"),
		image.Pt(320, 180),
	)
}

func nativeFixture(name string) string {
	return filepath.Join("testdata", name)
}

func requireNativeTools(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("required native tool %s: %v", name, err)
		}
	}
}

func readNativeFile(t *testing.T, filename string) []byte {
	t.Helper()
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func nativeDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func nativeCommand(t *testing.T, name string, arguments ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := (OSCommandRunner{}).Run(ctx, name, arguments...)
	if err != nil {
		t.Fatal(err)
	}
	return output
}

func nativeExifDocument(t *testing.T, arguments ...string) map[string]any {
	t.Helper()
	output := nativeCommand(t, "exiftool", append([]string{"-json"}, arguments...)...)
	var documents []map[string]any
	if err := json.Unmarshal(output, &documents); err != nil {
		t.Fatal(err)
	}
	if len(documents) != 1 {
		t.Fatalf("ExifTool documents = %d", len(documents))
	}
	return documents[0]
}

func assertNativeValue(t *testing.T, document map[string]any, name string, want any) {
	t.Helper()
	if got, ok := document[name]; !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %#v, want %#v", name, got, want)
	}
}

func assertNativeJPEGData(t *testing.T, data []byte, want image.Point) {
	t.Helper()
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode JPEG: %v", err)
	}
	got := image.Pt(config.Width, config.Height)
	if got != want {
		t.Fatalf("JPEG dimensions = %v, want %v", got, want)
	}
}

func assertNativeJPEGFile(t *testing.T, filename string, want image.Point) {
	t.Helper()
	assertNativeJPEGData(t, readNativeFile(t, filename), want)
}

func newNativePipelineDirs(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return sourceDir, filepath.Join(root, "source.idx"), filepath.Join(root, "storage")
}

func copyNativeFixture(t *testing.T, directory, fixture, name string) {
	t.Helper()
	data := readNativeFile(t, nativeFixture(fixture))
	if err := os.WriteFile(filepath.Join(directory, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func updateNativeIndex(
	t *testing.T,
	sourceDir string,
	indexFile string,
) map[string]galleryindex.Entry {
	t.Helper()
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	index, exists, err := galleryindex.Read(indexFile)
	if err != nil || !exists {
		t.Fatalf("read index: exists=%t error=%v", exists, err)
	}
	entries := make(map[string]galleryindex.Entry, len(index.Data))
	for _, entry := range index.Data {
		entries[entry.Filename] = entry
	}
	return entries
}

func assertNativeArtifacts(
	t *testing.T,
	storageDir string,
	entry galleryindex.Entry,
	want ...string,
) {
	t.Helper()
	files, err := storage.ReadEntryFiles(storage.Entry{SHA1Sum: entry.SHA1Sum}, storageDir)
	if err != nil {
		t.Fatal(err)
	}
	paths := storage.GetStoragePaths(entry.SHA1Sum)
	prefix := paths.Prefix + "-"
	got := make([]string, 0, len(files.Files))
	for _, filename := range files.Files {
		got = append(got, strings.TrimPrefix(filepath.Base(filename), prefix))
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("artifact suffixes = %q, want %q", got, want)
	}
}

func assertNativeArtifactAbsent(
	t *testing.T,
	storageDir string,
	entry galleryindex.Entry,
	suffix string,
) {
	t.Helper()
	_, err := os.Stat(storage.EntryFilename(storageDir, entry.SHA1Sum, suffix))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("artifact %s exists: %v", suffix, err)
	}
}

func assertNativeRawPreviewExif(
	t *testing.T,
	storageDir string,
	entry galleryindex.Entry,
	width float64,
	height float64,
) {
	t.Helper()
	data := readNativeFile(
		t, storage.EntryFilename(storageDir, entry.SHA1Sum, RawPreviewExifSuffix),
	)
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	assertNativeValue(t, document, "FileType", "JPEG")
	assertNativeValue(t, document, "MIMEType", "image/jpeg")
	assertNativeValue(t, document, "ImageWidth", width)
	assertNativeValue(t, document, "ImageHeight", height)
}

func assertNativeQuadrants(t *testing.T, filename string) {
	t.Helper()
	decoded, err := jpeg.Decode(bytes.NewReader(readNativeFile(t, filename)))
	if err != nil {
		t.Fatal(err)
	}
	bounds := decoded.Bounds()
	points := []struct {
		point image.Point
		want  string
	}{
		{point: image.Pt(bounds.Dx()/4, bounds.Dy()/4), want: "red"},
		{point: image.Pt(bounds.Dx()*3/4, bounds.Dy()/4), want: "green"},
		{point: image.Pt(bounds.Dx()/4, bounds.Dy()*3/4), want: "blue"},
		{point: image.Pt(bounds.Dx()*3/4, bounds.Dy()*3/4), want: "yellow"},
	}
	for _, sample := range points {
		red, green, blue, _ := decoded.At(sample.point.X, sample.point.Y).RGBA()
		matches := red > green*2 && red > blue*2
		switch sample.want {
		case "green":
			matches = green > red && green > blue*2
		case "blue":
			matches = blue > red*2 && blue > green*2
		case "yellow":
			matches = red > blue*2 && green > blue*2
		}
		if !matches {
			t.Errorf("%s quadrant pixel = %d,%d,%d", sample.want, red, green, blue)
		}
	}
}

func writeNativeJPEG(t *testing.T, filename string, bounds image.Rectangle) {
	t.Helper()
	value := image.NewRGBA(bounds)
	middleX := bounds.Min.X + bounds.Dx()/2
	middleY := bounds.Min.Y + bounds.Dy()/2
	quadrants := []struct {
		bounds image.Rectangle
		color  color.RGBA
	}{
		{image.Rect(bounds.Min.X, bounds.Min.Y, middleX, middleY), color.RGBA{R: 176, G: 48, B: 32, A: 255}},
		{image.Rect(middleX, bounds.Min.Y, bounds.Max.X, middleY), color.RGBA{R: 32, G: 128, B: 64, A: 255}},
		{image.Rect(bounds.Min.X, middleY, middleX, bounds.Max.Y), color.RGBA{R: 48, G: 80, B: 176, A: 255}},
		{image.Rect(middleX, middleY, bounds.Max.X, bounds.Max.Y), color.RGBA{R: 208, G: 176, B: 48, A: 255}},
	}
	for _, quadrant := range quadrants {
		draw.Draw(
			value, quadrant.bounds, image.NewUniform(quadrant.color), image.Point{}, draw.Src,
		)
	}
	handle, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	encodeErr := jpeg.Encode(handle, value, &jpeg.Options{Quality: 90})
	if err := errors.Join(encodeErr, handle.Close()); err != nil {
		t.Fatal(err)
	}
}

func createNativeVideo(t *testing.T, filename, size string) {
	t.Helper()
	nativeCommand(
		t, "ffmpeg", "-v", "error", "-f", "lavfi", "-i",
		"color=c=#3050b0:s="+size+":d=1:r=30", "-pix_fmt", "yuv420p", "-y", filename,
	)
}

func nativeVideoProbe(t *testing.T, filename string) (image.Point, string) {
	t.Helper()
	output := nativeCommand(
		t, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,r_frame_rate", "-of", "json", filename,
	)
	var document struct {
		Streams []struct {
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			FrameRate string `json:"r_frame_rate"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(output, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Streams) != 1 {
		t.Fatalf("video streams = %d", len(document.Streams))
	}
	stream := document.Streams[0]
	return image.Pt(stream.Width, stream.Height), stream.FrameRate
}

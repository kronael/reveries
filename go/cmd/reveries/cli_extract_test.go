package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

func TestCLIExtractRunsIndexToStoredArtifacts(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "one.jpg")
	writeNativeImage(t, source)
	command := exec.Command(
		"/usr/bin/exiftool", "-overwrite_original",
		"-GPSLatitude=52.5", "-GPSLatitudeRef=N",
		"-GPSLongitude=13.4", "-GPSLongitudeRef=E", source,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("write native GPS: %v: %s", err, output)
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	storageDir := filepath.Join(runtime.workingDir, "storage")
	err := runCLI(context.Background(), []string{
		"extract", "--index", indexFile, "--storage", storageDir,
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "extracted 1 entries") {
		t.Fatalf("output = %q", output.String())
	}
	manifest, err := os.ReadFile(filepath.Join(storageDir, "extraction-failures.ndjson"))
	if err != nil || len(manifest) != 0 {
		t.Fatalf("manifest = %q, error = %v", manifest, err)
	}
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	if err := runCLI(context.Background(), []string{
		"database", "create", "--index", indexFile, "--storage", storageDir,
		"--database", databaseFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	_, entries, err := readDatabase(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Fields["id"] != galleryIndexID(t, indexFile) {
		t.Fatalf("database entries = %+v", entries)
	}
	if entries[0].Fields["latitude"] != 52.5 || entries[0].Fields["longitude"] != 13.4 {
		t.Fatalf("GPS fields = %#v", entries[0].Fields)
	}
}

func TestCLIExtractReturnsNonzeroForChildFailure(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "broken.jpg"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(runtime.workingDir, "storage")
	err := runCLI(context.Background(), []string{"extract", "--index", indexFile, "--storage", storageDir}, runtime)
	var exit *cliExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("error=%T %v", err, err)
	}
	manifest, readErr := os.ReadFile(filepath.Join(storageDir, "extraction-failures.ndjson"))
	if readErr != nil || !strings.Contains(string(manifest), "broken.jpg") {
		t.Fatalf("manifest=%q err=%v", manifest, readErr)
	}
}

func TestCLIExtractRejectsTheOldGeoAddressLanguageKey(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := "extractor: {geoAddressLanguage: de}\n"
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runCLI(context.Background(), []string{"extract", "--config", configFile}, runtime)
	if err == nil || !strings.Contains(err.Error(), "geoAddressLanguage") {
		t.Fatalf("error = %v, want the key named", err)
	}
}

func TestCLIExtractExplicitPathsHonorConfiguredPipeline(t *testing.T) {
	runtime := testCLIRuntime(t)
	explicitSourceDir := filepath.Join(runtime.workingDir, "explicit")
	configuredSourceDir := filepath.Join(runtime.workingDir, "configured")
	for _, dir := range []string{explicitSourceDir, configuredSourceDir} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeNativeImage(t, filepath.Join(explicitSourceDir, "explicit.jpg"))
	configuredSource := filepath.Join(configuredSourceDir, "configured.jpg")
	command := exec.Command(
		"/usr/bin/convert", "-size", "32x24", "xc:#228844", configuredSource,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create configured image: %v: %s", err, output)
	}
	explicitIndex := filepath.Join(runtime.workingDir, "explicit.idx")
	configuredIndex := filepath.Join(runtime.workingDir, "configured.idx")
	for dir, indexFile := range map[string]string{
		explicitSourceDir: explicitIndex, configuredSourceDir: configuredIndex,
	} {
		if _, err := galleryindex.Update(
			context.Background(), dir, indexFile,
			galleryindex.Options{Checksum: true},
		); err != nil {
			t.Fatal(err)
		}
	}

	var extractRequests atomic.Int64
	service := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			switch request.URL.Path {
			case "/plugin.json":
				writeJSONResponse(t, writer, map[string]any{
					"name": "vision", "version": "1.0.0", "apiVersion": "1.0",
					"capabilities": []any{map[string]any{
						"name": "objects", "hooks": []string{"extractor"},
						"entrySuffix": "objects.json", "mediaTypes": []string{"image"},
					}},
				})
			case "/extract.schema.json":
				writeJSONResponse(t, writer, map[string]any{"type": "object"})
			case "/ready":
				writeJSONResponse(t, writer, map[string]any{"ready": true})
			case "/extract":
				extractRequests.Add(1)
				writeJSONResponse(t, writer, map[string]any{})
			default:
				http.NotFound(writer, request)
			}
		},
	))
	defer service.Close()

	configuredStorage := filepath.Join(runtime.workingDir, "configured-storage")
	explicitStorage := filepath.Join(runtime.workingDir, "explicit-storage")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := "sources:\n  - dir: '" + configuredSourceDir +
		"'\n    index: '" + configuredIndex + "'\n" +
		"storage: {dir: '" + configuredStorage + "'}\n" +
		"extractor:\n" +
		"  geoReverse: {geonames: ''}\n" +
		"  useNative: [convert]\n" +
		"  image: {previewSizes: [16], previewQuality: 37}\n" +
		"  stream: {concurrent: 1}\n" +
		"  apiServer:\n" +
		"    url: '" + service.URL + "'\n" +
		"    disable: [objectDetection]\n"
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	setNativeToolPath(t, "convert", "exiftool")

	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"extract", "--config", configFile,
		"--index", explicitIndex, "--storage", explicitStorage,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if output.String() != "extracted 1 entries\n" {
		t.Fatalf("output = %q", output.String())
	}
	explicitID := galleryIndexID(t, explicitIndex)
	preview := storage.EntryFilename(
		explicitStorage, explicitID, "image-preview-16.jpg",
	)
	quality, err := exec.Command("/usr/bin/identify", "-format", "%Q", preview).CombinedOutput()
	if err != nil {
		t.Fatalf("inspect configured preview: %v: %s", err, quality)
	}
	if string(quality) != "37" {
		t.Fatalf("preview quality = %q, want 37", quality)
	}
	for _, suffix := range []string{"exif.json", "image-preview-16.jpg", "vibrant.json"} {
		if _, err := os.Stat(storage.EntryFilename(explicitStorage, explicitID, suffix)); err != nil {
			t.Errorf("configured artifact %s: %v", suffix, err)
		}
	}
	if _, err := os.Stat(storage.EntryFilename(explicitStorage, explicitID, "objects.json")); !os.IsNotExist(err) {
		t.Errorf("disabled object artifact: %v", err)
	}
	if extractRequests.Load() != 0 {
		t.Fatalf("disabled capability requests = %d", extractRequests.Load())
	}
	configuredID := galleryIndexID(t, configuredIndex)
	if _, err := os.Stat(storage.EntryFilename(explicitStorage, configuredID, "exif.json")); !os.IsNotExist(err) {
		t.Errorf("configured source was appended to explicit index: %v", err)
	}
	if _, err := os.Stat(configuredStorage); !os.IsNotExist(err) {
		t.Errorf("configured storage overrode explicit storage: %v", err)
	}

	enabledStorage := filepath.Join(runtime.workingDir, "enabled-storage")
	enabledConfig := strings.Replace(
		config, "    disable: [objectDetection]\n", "", 1,
	)
	if err := os.WriteFile(configFile, []byte(enabledConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{
		"extract", "--config", configFile,
		"--index", explicitIndex, "--storage", enabledStorage,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if extractRequests.Load() != 1 {
		t.Fatalf("enabled capability requests = %d, want 1", extractRequests.Load())
	}
	if _, err := os.Stat(storage.EntryFilename(enabledStorage, explicitID, "objects.json")); err != nil {
		t.Fatalf("enabled object artifact: %v", err)
	}
}

func TestCLIExtractUseNativeFlagReplacesConfigAndSplitsValues(t *testing.T) {
	cases := []struct {
		name      string
		useNative []string
	}{
		{name: "comma separated", useNative: []string{"ffprobe,convert", "ffprobe"}},
		{name: "repeated", useNative: []string{"ffprobe", "convert"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			runtime := testCLIRuntime(t)
			sourceDir := filepath.Join(runtime.workingDir, "photos")
			if err := os.Mkdir(sourceDir, 0o755); err != nil {
				t.Fatal(err)
			}
			writeNativeImage(t, filepath.Join(sourceDir, "photo.jpg"))
			indexFile := filepath.Join(runtime.workingDir, "photos.idx")
			if _, err := galleryindex.Update(
				context.Background(), sourceDir, indexFile,
				galleryindex.Options{Checksum: true},
			); err != nil {
				t.Fatal(err)
			}
			storageDir := filepath.Join(runtime.workingDir, "storage")
			configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
			config := "storage: {dir: '" + storageDir + "'}\n" +
				"extractor:\n" +
				"  geoReverse: {geonames: ''}\n" +
				"  useNative: [vipsthumbnail]\n" +
				"  image: {previewSizes: [16], previewQuality: 80}\n" +
				"  apiServer: {url: ''}\n"
			if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			setNativeToolPath(t, "exiftool", "convert")

			args := []string{
				"extract", "--config", configFile,
				"--index", indexFile, "--storage", storageDir,
			}
			for _, value := range test.useNative {
				args = append(args, "--use-native", value)
			}
			if err := runCLI(context.Background(), args, runtime); err != nil {
				t.Fatal(err)
			}
			preview := storage.EntryFilename(
				storageDir, galleryIndexID(t, indexFile), "image-preview-16.jpg",
			)
			if info, err := os.Stat(preview); err != nil || info.Size() == 0 {
				t.Fatalf("convert preview: info=%v error=%v", info, err)
			}
		})
	}
}

func galleryIndexID(t *testing.T, filename string) string {
	t.Helper()
	index, _, err := galleryindex.Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	return index.Data[0].SHA1Sum
}

func writeNativeImage(t *testing.T, filename string) {
	t.Helper()
	command := exec.Command("/usr/bin/convert", "-size", "32x24", "gradient:#cc3311-#1166cc", filename)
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

func TestExtractorOptionsMapGeoNames(t *testing.T) {
	raw := map[string]any{"extractor": map[string]any{
		"geoReverse": map[string]any{"geonames": "/data/geonames"},
	}}
	options, err := extractorOptionsFromConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if options.GeoNames != "/data/geonames" || options.GeoURL != "" {
		t.Fatalf("GeoNames=%q GeoURL=%q", options.GeoNames, options.GeoURL)
	}
}

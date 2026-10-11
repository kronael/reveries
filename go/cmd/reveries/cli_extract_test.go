package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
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

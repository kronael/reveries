package main

import (
	"bytes"
	"context"
	"os"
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
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(runtime.workingDir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(bin, "exiftool"), "#!/bin/sh\nprintf '[{\"EXIF:Orientation\":1}]'\n")
	writeExecutable(t, filepath.Join(bin, "ffmpeg"), "#!/bin/sh\nfor arg do output=$arg; done\nprintf '\\377\\330fixture' > \"$output\"\n")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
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
}

func galleryIndexID(t *testing.T, filename string) string {
	t.Helper()
	index, _, err := galleryindex.Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	return index.Data[0].SHA1Sum
}

func writeExecutable(t *testing.T, filename, source string) {
	t.Helper()
	if err := os.WriteFile(filename, []byte(source), 0o755); err != nil {
		t.Fatal(err)
	}
}

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/storage"
)

func TestCLIStoragePurgeKeepsConfiguredIndex(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(sourceDir, "protected.jpg"), []byte("protected"), 0o644,
	); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true},
	); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil || len(index.Data) != 1 {
		t.Fatalf("index entries = %d, error = %v", len(index.Data), err)
	}

	storageDir := filepath.Join(runtime.workingDir, "storage")
	protected := storage.EntryFilename(
		storageDir, index.Data[0].SHA1Sum, "preview.jpg",
	)
	orphan := storage.EntryFilename(
		storageDir, strings.Repeat("b", 40), "preview.jpg",
	)
	writeContractFile(t, protected, "protected bytes")
	writeContractFile(t, orphan, "orphan bytes")
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	writeContractGzip(
		t, databaseFile,
		`{"type":"home-gallery/database@1.3.0","created":"old","data":[]}`,
	)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	writeContractFile(t, configFile,
		"sources:\n  - dir: '"+sourceDir+"'\n    index: '"+indexFile+"'\n"+
			"storage: {dir: '"+storageDir+"'}\n"+
			"database: {file: '"+databaseFile+"'}\n",
	)

	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"storage", "purge", "--config", configFile, "--dry-run",
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatalf("--dry-run removed the orphan: %v", err)
	}
	output.Reset()
	if err := runCLI(context.Background(), []string{
		"storage", "purge", "--config", configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(protected)
	if err != nil || string(data) != "protected bytes" {
		t.Fatalf("configured index artifact = %q, error = %v", data, err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphan stat error = %v", err)
	}
	if output.String() != "purged 1 of 2 storage files\n" {
		t.Fatalf("output = %q", output.String())
	}
}

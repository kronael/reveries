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

func TestCLIImportRunsCompletePipelineAndCommitsIndex(t *testing.T) {
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeNativeImage(t, filepath.Join(sourceDir, "one.jpg"))
	indexFile := filepath.Join(runtime.workingDir, "photos.idx")
	storageDir := filepath.Join(runtime.workingDir, "storage")
	databaseFile := filepath.Join(runtime.workingDir, "database.db")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := "sources:\n  - dir: '" + sourceDir + "'\n    index: '" + indexFile + "'\n" +
		"storage:\n  dir: '" + storageDir + "'\n" +
		"database:\n  file: '" + databaseFile + "'\n" +
		"extractor:\n  apiServer:\n    url: ''\n"
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{"run", "import", "--config", configFile}, runtime); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "imported 1 files, extracted 1, database 1 entries") {
		t.Fatalf("output=%q", output.String())
	}
	index, exists, err := galleryindex.Read(indexFile)
	if err != nil || !exists || len(index.Data) != 1 {
		t.Fatalf("index=%+v exists=%v err=%v", index, exists, err)
	}
	_, entries, err := readDatabase(databaseFile)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%d err=%v", len(entries), err)
	}
}

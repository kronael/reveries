package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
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
		"extractor:\n  geoReverse: {geonames: ''}\n  apiServer:\n    url: ''\n"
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

func TestCLIImportUsesOneConfigSnapshot(t *testing.T) {
	if goruntime.GOOS != "linux" {
		t.Skip("requires /proc/self/fd")
	}
	runtime := testCLIRuntime(t)
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	config := fmt.Sprintf(
		"sources:\n  - dir: %q\n    index: %q\n"+
			"storage: {dir: %q}\n"+
			"database: {file: %q}\n"+
			"extractor: {stream: {concurrent: 1}, geoReverse: {geonames: ''}, apiServer: {url: ''}}\n",
		sourceDir, filepath.Join(runtime.workingDir, "photos.idx"),
		filepath.Join(runtime.workingDir, "storage"),
		filepath.Join(runtime.workingDir, "database.db"),
	)
	if _, err := writer.Write([]byte(config)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "pipe-config.yml")
	if err := os.Symlink(
		fmt.Sprintf("/proc/self/fd/%d", reader.Fd()), configFile,
	); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"run", "import", "--config", configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if output.String() != "imported 0 files, extracted 0, database 0 entries\n" {
		t.Fatalf("output = %q", output.String())
	}
}

func TestCLIImportRejectsSourcesSharingAnIndexAndKeepsTheDatabase(t *testing.T) {
	runtime := testCLIRuntime(t)
	root := runtime.workingDir
	databaseFile := filepath.Join(root, "database.db")
	configFile := filepath.Join(root, "reveries.config.yml")
	writeConfig := func(dirs ...string) {
		config := "sources:\n"
		for _, dir := range dirs {
			sourceDir := filepath.Join(root, dir)
			if err := os.MkdirAll(sourceDir, 0o755); err != nil {
				t.Fatal(err)
			}
			writeNativeImage(t, filepath.Join(sourceDir, dir[:1]+".jpg"))
			config += "  - dir: '" + sourceDir + "'\n" +
				"    index: '" + filepath.Join(root, "photos.idx") + "'\n"
		}
		config += "storage:\n  dir: '" + filepath.Join(root, "storage") + "'\n" +
			"database:\n  file: '" + databaseFile + "'\n" +
			"extractor:\n  geoReverse: {geonames: ''}\n  apiServer:\n    url: ''\n"
		if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"run", "import", "--config", configFile}
	writeConfig("a/photos")
	if err := runCLI(context.Background(), args, runtime); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	writeConfig("a/photos", "b/photos")
	err = runCLI(context.Background(), args, runtime)
	if err == nil || !strings.Contains(err.Error(), "Source index files are not unique") {
		t.Fatalf("err = %v", err)
	}
	after, err := os.ReadFile(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("database changed by a rejected import")
	}
}

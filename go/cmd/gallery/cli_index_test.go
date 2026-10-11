package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
)

func TestCLIIndexCreateStatsAndUpdate(t *testing.T) {
	runtime := testCLIRuntime(t)
	var output bytes.Buffer
	runtime.out = &output
	source := t.TempDir()
	indexFile := filepath.Join(t.TempDir(), "source.idx")
	if err := os.WriteFile(filepath.Join(source, "photo.jpg"), []byte("photo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{
		"index", "create", "--directory", source, "--index", indexFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	index, exists, err := galleryindex.Read(indexFile)
	if err != nil || !exists {
		t.Fatalf("read index: exists=%v err=%v", exists, err)
	}
	if len(index.Data) != 1 || index.Data[0].SHA1Sum == "" {
		t.Fatalf("index = %+v", index)
	}
	output.Reset()
	if err := runCLI(context.Background(), []string{
		"index", "stats", "--index", indexFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "files: 1") {
		t.Fatalf("stats = %q", output.String())
	}
}

func TestCLIIndexJournalApplyAndRemove(t *testing.T) {
	runtime := testCLIRuntime(t)
	source := t.TempDir()
	indexFile := filepath.Join(t.TempDir(), "source.idx")
	if err := os.WriteFile(filepath.Join(source, "photo.jpg"), []byte("photo"), 0o644); err != nil {
		t.Fatal(err)
	}
	create := []string{
		"index", "update", "-d", source, "-i", indexFile, "--journal", "one",
	}
	if err := runCLI(context.Background(), create, runtime); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{
		"index", "journal", "apply", "-i", indexFile, "-j", "one",
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(galleryindex.JournalFilename(indexFile, "one")); !os.IsNotExist(err) {
		t.Fatalf("applied journal remains: %v", err)
	}
	if err := runCLI(context.Background(), create, runtime); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{
		"index", "journal", "remove", "-i", indexFile, "-j", "one",
	}, runtime); err != nil {
		t.Fatal(err)
	}
}

func TestCLIIndexLimitReturnsExactExitCode(t *testing.T) {
	runtime := testCLIRuntime(t)
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "photo.jpg"), []byte("photo"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runCLI(context.Background(), []string{
		"index", "-d", source, "-i", filepath.Join(t.TempDir(), "source.idx"),
		"--add-limits", "1,1,1,1",
	}, runtime)
	var exitErr *cliExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 1 {
		t.Fatalf("error = %v", err)
	}
}

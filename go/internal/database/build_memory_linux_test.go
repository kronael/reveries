package database

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/storage"
)

// An import builds the whole database inside the gallery's memory limit.
func TestBuildMemory(t *testing.T) {
	if os.Getenv("REVERIES_LATENCY") != "1" {
		t.Skip("set REVERIES_LATENCY=1 to measure the memory of a database build")
	}
	const photos = 4000
	root := t.TempDir()
	vector := make([]float64, 768)
	for dimension := range vector {
		vector[dimension] = float64(float32(dimension*17%2003-1001) / 28657)
	}
	stored, err := json.Marshal(map[string]any{"model": "siglip", "version": "test", "data": vector})
	if err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(root, "embedding.json")
	if err := os.WriteFile(shared, stored, 0o600); err != nil {
		t.Fatal(err)
	}
	index := galleryindex.File{Type: "home-gallery/fileindex@1.0", Created: "2026-01-02T03:04:05.000Z"}
	for photo := range photos {
		id := fmt.Sprintf("%04x%036x", photo, photo)
		index.Data = append(index.Data, galleryindex.Entry{
			Filename: fmt.Sprintf("IMG_%06d.jpg", photo), SHA1Sum: id, IsFile: true, Size: 1,
			Mtime: "2026-01-02T03:04:05.000Z",
		})
		paths := storage.GetStoragePaths(id)
		directory := filepath.Join(root, "storage", paths.Dir)
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(shared, filepath.Join(directory, paths.Prefix+"-semantic-embeddings.json")); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, writeErr := writer.Write(data)
	if err := errors.Join(writeErr, writer.Close(), os.WriteFile(indexFile, compressed.Bytes(), 0o600)); err != nil {
		t.Fatal(err)
	}
	options := BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"),
		DatabaseFile: filepath.Join(root, "database.db"),
	}
	for _, changed := range []bool{true, false} {
		result, err := Build(t.Context(), options)
		if err != nil || result.Entries != photos || result.Changed != changed {
			t.Fatalf("result = %+v, err = %v, want %d entries, changed %v", result, err, photos, changed)
		}
	}
	file, err := os.Open(options.DatabaseFile)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	if size, err := io.Copy(io.Discard, reader); err != nil || size < int64(photos*len(stored)) {
		t.Fatalf("the database lacks the embeddings: %d bytes, err = %v", size, err)
	}
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	t.Logf("peak resident memory: %.1f MiB", float64(usage.Maxrss)/1024)
	if usage.Maxrss > 256*1024 {
		t.Errorf("peak resident memory exceeds 256 MiB: %d KiB", usage.Maxrss)
	}
}

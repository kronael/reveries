package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
)

type importRunner struct{ fail bool }

func (runner importRunner) Run(_ context.Context, name string, arguments ...string) ([]byte, error) {
	if runner.fail {
		return nil, errors.New("injected extraction failure")
	}
	if name == "exiftool" {
		return []byte(`[{"ImageWidth":2,"ImageHeight":1}]`), nil
	}
	if name == "ffmpeg" {
		return nil, os.WriteFile(arguments[len(arguments)-1], []byte("jpeg"), 0o644)
	}
	return nil, nil
}

func TestImportCommitsJournalOnlyAfterDatabase(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	result, err := Import(context.Background(), ImportOptions{
		Sources:    []Source{{Directory: sourceDir, IndexFile: indexFile}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Journal: "test", Runner: importRunner{}, Now: func() time.Time { return time.Unix(1, 0).UTC() },
	})
	if err != nil || result.Indexed != 1 || result.Extracted != 1 || result.Entries != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	index, exists, err := galleryindex.Read(indexFile)
	if err != nil || !exists || len(index.Data) != 1 {
		t.Fatalf("index=%+v exists=%v err=%v", index, exists, err)
	}
	if _, err := os.Stat(galleryindex.JournalFilename(indexFile, "test")); !os.IsNotExist(err) {
		t.Fatalf("journal remains: %v", err)
	}
}

func TestImportFailureLeavesJournalForRecovery(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	_, err := Import(context.Background(), ImportOptions{
		Sources:    []Source{{Directory: sourceDir, IndexFile: indexFile}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Journal: "recover", Runner: importRunner{fail: true},
	})
	if err == nil {
		t.Fatal("failed import succeeded")
	}
	index, _, readErr := galleryindex.Read(indexFile)
	if readErr != nil || len(index.Data) != 0 {
		t.Fatalf("index advanced: %+v err=%v", index, readErr)
	}
	if _, statErr := os.Stat(galleryindex.JournalFilename(indexFile, "recover")); statErr != nil {
		t.Fatalf("journal missing: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(root, "database.db")); !os.IsNotExist(statErr) {
		t.Fatalf("database published: %v", statErr)
	}
}

package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kronael/reveries/go/internal/notice"
)

// An import that finds nothing new writes nothing beside the index.
func TestAnImportWithNothingNewWritesNoJournal(t *testing.T) {
	root := t.TempDir()
	source, indexes := filepath.Join(root, "photos"), filepath.Join(root, "indexes")
	for _, folder := range []string{source, indexes} {
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	options := ImportOptions{
		Sources:    []Source{{Directory: source, IndexFile: filepath.Join(indexes, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: importRunner{},
	}
	if _, err := Import(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	folders := notice.NewFolders(nil)
	defer folders.Close()
	folders.Add(indexes)
	result, err := Import(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Entries != 1 || folders.Read(nil) {
		t.Fatalf("entries = %d, or the index folder was written", result.Entries)
	}
}

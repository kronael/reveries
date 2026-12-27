package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A folder the server may not read, such as lost+found on a disk, stops nothing,
// and the photos the gallery knows below it stay.
func TestAnUnreadableFolderStopsNothingAndLosesNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	root := t.TempDir()
	source := filepath.Join(root, "photos")
	write := func(name string) {
		t.Helper()
		file := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lock := func(name string, mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(filepath.Join(source, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("kept/known.jpg")
	options := ImportOptions{
		Sources: []Source{{
			Directory: source, IndexFile: filepath.Join(root, "photos.idx"), ExcludeIfPresent: ".galleryignore",
		}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: importRunner{},
	}
	if _, err := Import(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(source, "lost+found"), 0o000); err != nil {
		t.Fatal(err)
	}
	lock("kept", 0o000)
	defer lock("kept", 0o755)
	write("new.jpg")
	if _, err := sourceFingerprint(options.Sources); err != nil {
		t.Fatalf("walk: %v", err)
	}
	result, err := Import(context.Background(), options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Entries != 2 {
		t.Fatalf("entries = %d, want the known photo and the new one", result.Entries)
	}
}

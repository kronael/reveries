package pipeline

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportKeepsThePhotosOfASourceThatHoldsNothing(t *testing.T) {
	root := t.TempDir()
	photos := filepath.Join(root, "photos")
	write := func(name string) {
		t.Helper()
		filename := filepath.Join(photos, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(names ...string) {
		t.Helper()
		for _, name := range names {
			if err := os.Remove(filepath.Join(photos, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	logged := []string{}
	options := ImportOptions{
		Sources:    []Source{{Directory: photos, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: importRunner{},
		Logf: func(format string, values ...any) {
			logged = append(logged, fmt.Sprintf(format, values...))
		},
	}
	run := func(want int) {
		t.Helper()
		logged = logged[:0]
		result, err := Import(context.Background(), options)
		if err != nil || result.Entries != want {
			t.Fatalf("entries = %d, want %d, err = %v", result.Entries, want, err)
		}
	}
	write("one.jpg")
	write("trip/two.jpg")
	write("trip/three.jpg")
	run(3)

	remove("trip/two.jpg", "trip/three.jpg")
	run(1)
	write("trip/two.jpg")
	run(2)

	remove("one.jpg", "trip/two.jpg", "trip")
	index, err := os.ReadFile(options.Sources[0].IndexFile)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		run(2)
		if len(logged) != 1 || !strings.Contains(logged[0], photos) || !strings.Contains(logged[0], "stay") {
			t.Errorf("log = %q", logged)
		}
	}
	if after, err := os.ReadFile(options.Sources[0].IndexFile); err != nil || string(after) != string(index) {
		t.Errorf("the index changed, err = %v", err)
	}

	if err := os.Remove(photos); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), options); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("import of a missing source = %v", err)
	}

	write("four.jpg")
	run(1)
}

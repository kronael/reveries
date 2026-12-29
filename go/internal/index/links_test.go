package index

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAFolderDirectlyInASourceMayBeALink(t *testing.T) {
	disk := t.TempDir()
	dir, away := filepath.Join(disk, "foto"), filepath.Join(disk, "other")
	writeFixture(t, filepath.Join(dir, "20240101-own", "own.jpg"), "own")
	writeFixture(t, filepath.Join(away, "trip", "deep", "one.jpg"), "one")
	writeFixture(t, filepath.Join(away, "two.jpg"), "two")
	for name, target := range map[string]string{
		"20240518-trip":     "../other/trip",                       // followed
		"photo.jpg":         filepath.Join(away, "two.jpg"),        // refused: a photo
		"20240101-own/deep": filepath.Join(away, "trip"),           // refused: not directly in the source
		"again":             "20240101-own",                        // refused: the source holds it
		"ring":              disk,                                  // refused: it holds the source
		"nowhere":           filepath.Join(disk, "never", "there"), // away
	} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(away, filepath.Join(away, "trip", "ring")); err != nil {
		t.Fatal(err)
	}

	filename, log := filepath.Join(t.TempDir(), "index.idx"), ""
	update := func() (string, Changes) {
		t.Helper()
		result, err := Update(context.Background(), dir, filename, Options{Checksum: true, KeepKnown: true, Journal: "test",
			Logf: func(line string, values ...any) { log += line }})
		if err != nil {
			t.Fatal(err)
		}
		changes := Changes{}
		if result.Journal != nil {
			changes = result.Journal.Data
			if _, err := ApplyJournal(filename, "test", false, false); err != nil {
				t.Fatal(err)
			}
		}
		index, _, err := Read(filename)
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, entry := range index.Data {
			if entry.IsFile && entry.SHA1Sum != "" {
				names = append(names, entry.Filename)
			}
		}
		slices.Sort(names)
		return strings.Join(names, " "), changes
	}
	all := "20240101-own/own.jpg 20240518-trip/deep/one.jpg"
	if names, _ := update(); names != all {
		t.Fatalf("photos = %q, want %q", names, all)
	}
	if refused := strings.Count(log, "Skipped the link"); refused != 5 {
		t.Errorf("%d links refused in the log, want 5", refused)
	}

	// A disk that is away, or an empty mount point, takes no photo along.
	if err := os.Rename(away, away+"-away"); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"away", "empty"} {
		if names, changes := update(); names != all || len(changes.Removes) > 0 {
			t.Errorf("%s: photos = %q, removed %+v", state, names, changes.Removes)
		}
		if err := os.MkdirAll(filepath.Join(away, "trip"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Taking the link away takes its photos along.
	if err := os.Remove(filepath.Join(dir, "20240518-trip")); err != nil {
		t.Fatal(err)
	}
	if names, _ := update(); names != "20240101-own/own.jpg" {
		t.Errorf("photos without the link = %q", names)
	}
}

// A dead disk and a locked folder above the target give errors other than "not found".
func TestALinkThatCannotBeFollowedKeepsItsPhotos(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a locked folder")
	}
	dir, disk := t.TempDir(), filepath.Join(t.TempDir(), "disk")
	writeFixture(t, filepath.Join(disk, "trip", "one.jpg"), "one")
	if err := os.Symlink(filepath.Join(disk, "trip"), filepath.Join(dir, "trip")); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "index.idx")
	for _, mode := range []os.FileMode{0o755, 0, 0o755} {
		if err := os.Chmod(disk, mode); err != nil {
			t.Fatal(err)
		}
		result, err := Update(context.Background(), dir, filename, Options{Checksum: true, KeepKnown: true})
		if err != nil || len(result.Index.Data) != 2 {
			t.Errorf("mode %o: entries = %+v, %v", mode, result.Index.Data, err)
		}
	}
}

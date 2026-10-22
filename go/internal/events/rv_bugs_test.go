package events

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A 0-byte events.db accepts events like a missing file.
func TestAcceptOneRecoversAnEmptyEventsFile(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.db")
	if err := os.WriteFile(filename, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	accepted, err := AcceptOne(filename, storeTestEvent("event-1", "red"))
	if err != nil || !accepted {
		t.Fatalf("accept on an empty file: accepted=%v err=%v", accepted, err)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(database.Data) != 1 {
		t.Fatalf("read after accept: %d events, want 1", len(database.Data))
	}
}

// A missing or empty events.db stores the merged header and events.
func TestMergeAtRecoversAnEmptyEventsFile(t *testing.T) {
	for _, name := range []string{"missing", "empty"} {
		t.Run(name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "events.db")
			if name == "empty" {
				if err := os.WriteFile(filename, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			source := []Event{storeTestEvent("event-1", "red")}
			unique, err := MergeAt(filename, source, time.Unix(0, 0))
			if err != nil {
				t.Fatal(err)
			}
			if len(unique) != 1 || unique[0].ID != "event-1" {
				t.Fatalf("merged events = %#v", unique)
			}
			database, err := Read(filename)
			if err != nil {
				t.Fatal(err)
			}
			if len(database.Data) != 1 || database.Data[0].ID != "event-1" {
				t.Fatalf("read after merge = %#v", database)
			}
			data, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			want := "{\"type\":\"home-gallery/events@1.0\",\"created\":\"1970-01-01T00:00:00.000Z\"}\n" +
				"{\"type\":\"userAction\",\"id\":\"event-1\",\"targetIds\":[\"entry\"]," +
				"\"actions\":[{\"action\":\"addTag\",\"value\":\"red\"}]}\n"
			if string(data) != want {
				t.Fatalf("merged bytes = %q, want %q", data, want)
			}
		})
	}
}

// Accept writes through an empty events.db symlink and preserves its target.
func TestAcceptPreservesAnEmptyEventsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.db")
	if err := os.WriteFile(target, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(dir, "events.db")
	if err := os.Symlink(target, filename); err != nil {
		t.Fatal(err)
	}
	accepted, err := Accept(filename, []Event{storeTestEvent("event-1", "red")})
	if err != nil || len(accepted) != 1 {
		t.Fatalf("accept on an empty symlink: accepted=%v err=%v", accepted, err)
	}
	info, err := os.Lstat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("events.db is not a symlink after accept")
	}
	database, err := Read(target)
	if err != nil {
		t.Fatal(err)
	}
	if database.Type != HeaderType || len(database.Data) != 1 ||
		database.Data[0].ID != "event-1" {
		t.Fatalf("target after accept = %#v", database)
	}
}

// Reading events needs no write access to the directory.
func TestReadSucceedsFromAReadOnlyDirectory(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	filename := filepath.Join(dir, "events.db")
	if err := Write(filename, []Event{storeTestEvent("event-1", "red")}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filename + ".lock"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	database, err := Read(filename)
	if err != nil {
		t.Fatalf("read from a read-only directory: %v", err)
	}
	if len(database.Data) != 1 {
		t.Fatalf("events = %d, want 1", len(database.Data))
	}
}

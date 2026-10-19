package events

import (
	"os"
	"path/filepath"
	"testing"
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

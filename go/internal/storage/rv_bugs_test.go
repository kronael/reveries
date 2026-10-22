package storage

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A storage artifact is not world-writable under umask 022.
func TestWriteStorageFileArtifactIsNotWorldWritable(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	dir := t.TempDir()
	entry := &Entry{SHA1Sum: strings.Repeat("ab", 20), Meta: NewMetadata()}
	suffix := "image-preview-128.jpg"
	if err := WriteStorageFile(entry, dir, EntryStorageName(entry.SHA1Sum, suffix), []byte("x")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(EntryFilename(dir, entry.SHA1Sum, suffix))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o002 != 0 {
		t.Fatalf("artifact mode %v is world-writable under umask 022", info.Mode().Perm())
	}
}

// Purge removes a .gallery-write-* temporary left by a crash mid-write.
func TestPurgeRemovesLeftoverWriteTemporaries(t *testing.T) {
	base := newStorageTestRoot(t)
	fixture := newPurgeFixture(t, base)
	databaseFile := fixture.writeGzip("database.json.gz", []byte(`{"data":[]}`))
	temporary := fixture.writeRelative("ab/cd/.gallery-write-123456", []byte("partial"))
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(temporary, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := PurgeOrphanFiles(PurgeOptions{StorageDir: fixture.storageDir, DatabaseFile: databaseFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(temporary); !os.IsNotExist(err) {
		t.Fatalf("crash-leftover temporary survives purge: stat err=%v", err)
	}
}

// Purge keeps a fresh write temporary that can belong to a running transcode.
func TestPurgeKeepsYoungWriteTemporaries(t *testing.T) {
	base := newStorageTestRoot(t)
	fixture := newPurgeFixture(t, base)
	databaseFile := fixture.writeGzip("database.json.gz", []byte(`{"data":[]}`))
	temporary := fixture.writeRelative("ab/cd/.gallery-write-123456", []byte("partial"))
	stats, err := PurgeOrphanFiles(PurgeOptions{
		StorageDir: fixture.storageDir, DatabaseFile: databaseFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(temporary); err != nil {
		t.Fatalf("fresh write temporary missing after purge: %v", err)
	}
	if stats.RemovedFiles != 0 {
		t.Fatalf("removed %d files, want 0", stats.RemovedFiles)
	}
}

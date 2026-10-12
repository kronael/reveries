package storage

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

// A storage artifact is not world-writable; writeSafe chmods its temporary
// to 0666 before the rename, which ignores the umask.
func TestWriteStorageFileArtifactIsNotWorldWritable(t *testing.T) {
	t.Skip("RV108: writeSafe chmods artifacts to 0666")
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

// Purge removes a .gallery-write-* temporary left by a crash mid-write;
// removeOrphan only considers names matching the storage filename pattern.
func TestPurgeRemovesLeftoverWriteTemporaries(t *testing.T) {
	t.Skip("RV145: purge only considers storage-pattern filenames")
	base := newStorageTestRoot(t)
	fixture := newPurgeFixture(t, base)
	databaseFile := fixture.writeGzip("database.json.gz", []byte(`{"data":[]}`))
	temporary := fixture.writeRelative("ab/cd/.gallery-write-123456", []byte("partial"))
	if _, err := PurgeOrphanFiles(PurgeOptions{StorageDir: fixture.storageDir, DatabaseFile: databaseFile}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(temporary); !os.IsNotExist(err) {
		t.Fatalf("crash-leftover temporary survives purge: stat err=%v", err)
	}
}

package main

import (
	"encoding/binary"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

// countOpens watches one file and returns how often it was opened since.
func countOpens(t *testing.T, file string) func() int {
	t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	// nothing was written through it
	t.Cleanup(func() { _ = unix.Close(fd) })
	// With the closes, one open after another stays two notices.
	if _, err := unix.InotifyAddWatch(fd, file, unix.IN_OPEN|unix.IN_CLOSE); err != nil {
		t.Fatal(err)
	}
	return func() int {
		opens := 0
		var buffer [64 * 1024]byte
		for {
			size, err := unix.Read(fd, buffer[:])
			if err != nil {
				return opens
			}
			// A notice about the file itself has no name, so all are 16 bytes.
			for offset := 0; offset < size; offset += unix.SizeofInotifyEvent {
				if binary.NativeEndian.Uint32(buffer[offset+4:])&unix.IN_OPEN != 0 {
					opens++
				}
			}
		}
	}
}

// A tag on many photos reads each index file once, not once a photo.
func TestATagReadsTheIndexOnce(t *testing.T) {
	gallery, _ := newSidecarGallery(t)
	generation := gallery.snapshot()
	// Three photos of one file are three sidecars to write.
	generation.baseEntries = slices.Repeat(generation.baseEntries, 3)
	opened := countOpens(t, gallery.config.indexFiles()[0])
	gallery.writeSidecars([]string{commentEntry})
	if count := opened(); count != 1 {
		t.Fatalf("the index was opened %d times", count)
	}
}

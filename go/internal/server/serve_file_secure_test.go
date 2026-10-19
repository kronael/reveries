package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenRegularFileInRootRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.jpg")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape.jpg")); err != nil {
		t.Fatal(err)
	}
	handle, _, err := OpenRegularFileInRoot(root, "escape.jpg")
	if err == nil {
		_ = handle.Close()
		t.Fatal("symlink escape opened")
	}
}

func TestServeOpenFileUsesTheOpenedDescriptor(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.jpg")
	inside := filepath.Join(root, "photo.jpg")
	if err := os.WriteFile(inside, []byte("inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	handle, info, err := OpenRegularFileInRoot(root, "photo.jpg")
	if err != nil {
		t.Fatal(err)
	}
	// Test cleanup cannot affect the assertion.
	defer handle.Close() //nolint:errcheck
	if err := os.Rename(inside, filepath.Join(root, "original.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, inside); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/files/photo.jpg", nil)
	response := httptest.NewRecorder()
	ServeOpenFile(response, request, handle, info)
	if response.Code != http.StatusOK || response.Body.String() != "inside" {
		t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
	}
}

func TestIsZeroSuffixRangeNeedsEveryRangeToBeZero(t *testing.T) {
	for header, want := range map[string]bool{
		"bytes=-0": true, "bytes=-00": true, "bytes=-0, -0": true,
		"bytes=-1": false, "bytes=0-0": false, "bytes=0-1,-0": false,
	} {
		if got := isZeroSuffixRange(header); got != want {
			t.Errorf("%q = %v, want %v", header, got, want)
		}
	}
}

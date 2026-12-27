package main

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tagBody(id, action, value string) string {
	return `{"type":"userAction","id":"` + id + `","targetIds":["` + commentEntry + `"],` +
		`"actions":[{"action":"` + action + `","value":"` + value + `"}]}`
}

// pushSoon fails the test when the answer waits for the writers of the sidecars.
func pushSoon(t *testing.T, gallery *Gallery, body string) {
	t.Helper()
	answered := make(chan int, 1)
	go func() { answered <- pushEvent(gallery, body).Code }()
	select {
	case code := <-answered:
		if code != http.StatusCreated {
			t.Fatalf("push = %d", code)
		}
	case <-time.After(5 * time.Second):
		gallery.sourceMutex.Unlock()
		t.Fatal("the answer waits for the sidecars")
	}
}

// The sidecars of many photos take long to write, so a change answers first.
// Writes that waited put the newest tags beside the photo.
func TestAChangeAnswersBeforeItsSidecarsAreWritten(t *testing.T) {
	gallery, sourceDir := newSidecarGallery(t)
	sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
	gallery.sourceMutex.Lock()
	pushSoon(t, gallery, tagBody("t1", "addTag", "person/Petr"))
	pushSoon(t, gallery, tagBody("t2", "removeTag", "person/Petr"))
	pushSoon(t, gallery, tagBody("t3", "addTag", "person/Pavel"))
	gallery.sourceMutex.Unlock()
	gallery.waitSidecars()
	data := string(readBytes(t, sidecar))
	if !strings.Contains(data, "person/Pavel") || strings.Contains(data, "person/Petr") {
		t.Errorf("sidecar = %s", data)
	}
}

func TestShutdownWaitsForTheSidecars(t *testing.T) {
	gallery, sourceDir := newSidecarGallery(t)
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- serveWithContext(ctx, gallery, sourceLaunch{}) }()
	waitForHTTPStatus(t, result, "http://"+gallery.Address+"/ready", http.StatusOK)
	gallery.sourceMutex.Lock()
	pushSoon(t, gallery, tagBody("t1", "addTag", "kept"))
	cancel()
	select {
	case err := <-result:
		gallery.sourceMutex.Unlock()
		t.Fatalf("the server ended with a sidecar unwritten: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	gallery.sourceMutex.Unlock()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
	}
	if data := string(readBytes(t, filepath.Join(sourceDir, "one.jpg.xmp"))); !strings.Contains(data, "kept") {
		t.Errorf("sidecar = %s", data)
	}
}

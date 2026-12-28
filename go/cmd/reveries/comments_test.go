package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
)

const (
	commentEntry = "403eb372e8727ba9a6b3509f54721a20a900dea6"
	commentAdmin = "- {username: root, password: '{PLAIN}secret', admin: true}\n"
	commentUsers = commentAdmin + "- {username: alice, password: '{PLAIN}secret'}\n" +
		"- {username: bob, password: '{PLAIN}secret'}\n" +
		"- {username: album, share: album-token, filter: 'id:403eb372e8'}\n"
)

func commentBody(id, action, value string) string {
	body, _ := json.Marshal(map[string]any{
		"type": "userAction", "id": id, "targetIds": []string{commentEntry},
		"actions": []map[string]string{{"action": action, "value": value}},
		"user":    "owner",
	})
	return string(body)
}

func pushAs(routes http.Handler, user, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(body))
	request.RemoteAddr = remote
	request.Host = "localhost:3000"
	request.Header.Set("Content-Type", "application/json")
	for name, value := range basicHeader(user + ":secret") {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	return response
}

type commentedEntry struct {
	Comments []struct {
		ID, User, Date, Text string
		Own                  bool
	}
}

func commentsOf(t *testing.T, routes http.Handler, headers map[string]string) commentedEntry {
	t.Helper()
	response := call{path: "/api/entry/" + commentEntry, peer: remote, headers: headers}.serve(routes)
	if response.Code != http.StatusOK {
		t.Fatalf("entry = %d %s", response.Code, response.Body)
	}
	var entry commentedEntry
	if err := json.Unmarshal(response.Body.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestCommentsAreStoredWithTheRequestUserAndRemovedOnlyByTheirAuthor(t *testing.T) {
	gallery, _ := newUsersGallery(t, commentUsers)
	routes := gallery.routes()

	saved := pushAs(routes, "alice", commentBody("c1", "comment", "  the cake  "))
	if saved.Code != http.StatusCreated {
		t.Fatalf("comment = %d %s", saved.Code, saved.Body)
	}
	stored, err := os.ReadFile(gallery.EventsFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(stored), "\n"), "\n")
	line := lines[len(lines)-1]
	if !strings.HasPrefix(line, `{"type":"userAction","id":"c1","date":"`) ||
		!strings.HasSuffix(line, `","targetIds":["`+commentEntry+`"],`+
			`"actions":[{"action":"comment","value":"the cake"}],"user":"alice"}`) {
		t.Fatalf("stored line = %s", line)
	}

	alice := commentsOf(t, routes, basicHeader("alice:secret"))
	bob := commentsOf(t, routes, basicHeader("bob:secret"))
	if len(alice.Comments) != 1 || alice.Comments[0].User != "alice" ||
		alice.Comments[0].Text != "the cake" || alice.Comments[0].Date == "" ||
		!alice.Comments[0].Own || bob.Comments[0].Own {
		t.Fatalf("alice %+v, bob %+v", alice, bob)
	}

	if got := pushAs(routes, "bob", commentBody("r1", "removeComment", "c1")).Code; got != http.StatusForbidden {
		t.Fatalf("bob removes alice's comment = %d, want 403", got)
	}
	if got := pushAs(routes, "alice", commentBody("r2", "removeComment", "nope")).Code; got != http.StatusNotFound {
		t.Fatalf("unknown comment = %d, want 404", got)
	}
	if got := pushAs(routes, "alice", commentBody("r3", "removeComment", "c1")).Code; got != http.StatusCreated {
		t.Fatalf("alice removes her comment = %d, want 201", got)
	}
	if left := commentsOf(t, routes, basicHeader("alice:secret")).Comments; len(left) != 0 {
		t.Fatalf("comments after removal = %+v", left)
	}
	stored, _ = os.ReadFile(gallery.EventsFile)
	if !strings.Contains(string(stored), `"id":"c1"`) || !strings.Contains(string(stored), `"id":"r3"`) {
		t.Fatalf("the file lost a line: %s", stored)
	}
}

func TestCommentOnAHiddenEntryIsRefused(t *testing.T) {
	gallery, _ := newUsersGallery(t, commentAdmin+
		"- {username: alice, password: '{PLAIN}secret', filter: 'id:e268dbb03b'}\n")
	if got := pushAs(gallery.routes(), "alice", commentBody("c1", "comment", "hi")).Code; got != http.StatusForbidden {
		t.Fatalf("comment on a hidden entry = %d, want 403", got)
	}
}

func TestAShareShowsNoComments(t *testing.T) {
	gallery, _ := newUsersGallery(t, commentUsers)
	routes := gallery.routes()
	if got := pushAs(routes, "alice", commentBody("c1", "comment", "hi")).Code; got != http.StatusCreated {
		t.Fatalf("comment = %d", got)
	}
	cookie := map[string]string{"Cookie": sessionCookie + "=" + gallery.sessions.start("album")}
	if shared := commentsOf(t, routes, cookie); len(shared.Comments) != 0 {
		t.Fatalf("share sees %+v", shared.Comments)
	}
}

func newSidecarGallery(t *testing.T) (*Gallery, string) {
	t.Helper()
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(root, "database.db")
	mustReplaceDatabase(t, database, []json.RawMessage{json.RawMessage(
		`{"id":"` + commentEntry + `","type":"image","tags":["old"],` +
			`"files":[{"index":"photos","filename":"one.jpg"}]}`)})
	config := stateTestConfig(t, database, filepath.Join(root, "events.db"))
	settings := string(readBytes(t, config)) +
		"sources:\n  - {dir: " + sourceDir + ", index: " + indexFile + "}\n"
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(gallery.waitSidecars)
	return gallery, sourceDir
}

// The index still names the old folder when a tag comes before the first import.
func TestASidecarIsWrittenBesideThePhotosThatMoved(t *testing.T) {
	gallery, sourceDir := newSidecarGallery(t)
	moved := t.TempDir()
	writeFiles(t, moved, map[string]string{"one.jpg": "one"})
	gallery.config.Sources[0].Dir = moved
	if got := pushEvent(gallery, commentBody("c1", "comment", "the cake")).Code; got != http.StatusCreated {
		t.Fatalf("push = %d", got)
	}
	gallery.waitSidecars()
	if sidecar := string(readBytes(t, filepath.Join(moved, "one.jpg.xmp"))); !strings.Contains(sidecar, "the cake") {
		t.Fatalf("sidecar = %q", sidecar)
	}
	if _, err := os.Stat(filepath.Join(sourceDir, "one.jpg.xmp")); !os.IsNotExist(err) {
		t.Fatalf("a sidecar beside the old photos: %v", err)
	}
}

func TestAcceptedEventsWriteTheSidecarEveryTime(t *testing.T) {
	gallery, sourceDir := newSidecarGallery(t)
	sidecar := filepath.Join(sourceDir, "one.jpg.xmp")
	for index, body := range []string{
		commentBody("c1", "comment", "the cake"),
		`{"type":"userAction","id":"t1","targetIds":["` + commentEntry + `"],` +
			`"actions":[{"action":"addTag","value":"red"}]}`,
		commentBody("c2", "comment", "second"),
	} {
		if got := pushEvent(gallery, body).Code; got != http.StatusCreated {
			t.Fatalf("push %d = %d", index, got)
		}
	}
	gallery.waitSidecars()
	data := string(readBytes(t, sidecar))
	today := time.Now().UTC().Format("2006-01-02")
	for _, want := range []string{
		"<rdf:li>red</rdf:li>", "<rdf:li>old</rdf:li>", today + ": the cake", today + ": second",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("sidecar lacks %q: %s", want, data)
		}
	}
}

func TestASidecarWriteFailureIsLoggedAndTheEventStillSucceeds(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes through a read-only directory")
	}
	gallery, sourceDir := newSidecarGallery(t)
	var console bytes.Buffer
	gallery.errorLogger.SetOutput(&console)
	if err := os.Chmod(sourceDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sourceDir, 0o755) })
	if got := pushEvent(gallery, commentBody("c1", "comment", "hi")).Code; got != http.StatusCreated {
		t.Fatalf("push = %d, want 201", got)
	}
	gallery.waitSidecars()
	if !strings.Contains(console.String(), "write sidecar of "+commentEntry) {
		t.Fatalf("log = %q", console.String())
	}
}

func TestAShareReceivesNoCommentEventsInTheEventListOrTheStream(t *testing.T) {
	gallery, _ := newUsersGallery(t, commentUsers)
	routes := gallery.routes()
	if got := pushAs(routes, "alice", commentBody("c1", "comment", "secret words")).Code; got != http.StatusCreated {
		t.Fatalf("comment = %d", got)
	}
	tag := `{"type":"userAction","id":"t1","targetIds":["` + commentEntry +
		`"],"actions":[{"action":"addTag","value":"red"}]}`
	if got := pushAs(routes, "alice", tag).Code; got != http.StatusCreated {
		t.Fatalf("tag = %d", got)
	}
	cookie := map[string]string{"Cookie": sessionCookie + "=" + gallery.sessions.start("album")}

	list := call{path: "/api/events.json", peer: remote, headers: cookie}.serve(routes).Body.String()
	if strings.Contains(list, "secret words") || !strings.Contains(list, `"red"`) {
		t.Errorf("a share's event list: %s", list)
	}
	owner := call{path: "/api/events.json", peer: remote, headers: basicHeader("alice:secret")}.serve(routes).Body.String()
	if !strings.Contains(owner, "secret words") {
		t.Errorf("a signed-in user's event list lost the comment: %s", owner)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	request := httptest.NewRequest(http.MethodGet, "/api/events/stream", nil).WithContext(ctx)
	request.RemoteAddr, request.Host = remote, "localhost:3000"
	request.Header.Set("Cookie", cookie["Cookie"])
	response := newStreamResponse()
	done := make(chan struct{})
	go func() { routes.ServeHTTP(response, request); close(done) }()
	for !strings.Contains(response.body(), "databaseReloaded") {
		time.Sleep(time.Millisecond)
	}
	gallery.streams.publish([]byte(`{"type":"userAction","id":"c2","targetIds":["` + commentEntry +
		`"],"actions":[{"action":"comment","value":"streamed words"}]}`))
	gallery.streams.publish([]byte(tag))
	for !strings.Contains(response.body(), `"id":"t1"`) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	if strings.Contains(response.body(), "streamed words") {
		t.Errorf("a share's stream carried a comment: %s", response.body())
	}
}

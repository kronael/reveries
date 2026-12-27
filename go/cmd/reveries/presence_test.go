package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kronael/reveries/go/internal/plugins"
)

// visit asks for something as a person does, through the routes and their gate.
func visit(t *testing.T, gallery *Gallery) {
	t.Helper()
	response := httptest.NewRecorder()
	gallery.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/plugins.json", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("visit = %d %s", response.Code, response.Body)
	}
}

func TestOnlyASignedInPersonCounts(t *testing.T) {
	gallery := newGallery(t, usersSettings(t, "- {username: alice, password: secret}\n"))
	for _, request := range []struct {
		name, path, user, password string
		person                     bool
	}{
		{name: "health", path: "/health"},
		{name: "ready", path: "/ready"},
		{name: "stranger", path: "/api/events.json"},
		{name: "static file", path: "/logo.svg", user: "alice", password: "secret"},
		{name: "wrong password", path: "/api/events.json", user: "alice", password: "wrong"},
		{name: "event stream", path: "/api/events/stream", user: "alice", password: "secret"},
		{name: "account", path: "/api/events.json", user: "alice", password: "secret", person: true},
		// A scrolled list counts with each preview the browser does not have yet.
		{name: "preview", path: "/files/aa/bb/cc-image-preview-320.jpg", user: "alice", password: "secret", person: true},
	} {
		t.Run(request.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			asked := httptest.NewRequestWithContext(ctx, http.MethodGet, request.path, nil)
			asked.RemoteAddr = "203.0.113.5:1234"
			if request.user != "" {
				asked.SetBasicAuth(request.user, request.password)
			}
			gallery.routes().ServeHTTP(httptest.NewRecorder(), asked)
			if here := gallery.presence.Here(); here != request.person {
				t.Fatalf("somebody is there = %t, want %t", here, request.person)
			}
		})
	}
}

// A tab that reconnects compares the number in the greeting with the one its
// lists came from.
func TestAPageAndItsStreamNameTheLoadedGeneration(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{json.RawMessage(`{"id":"` + stateEntryID +
		`","type":"image","files":[]}`)})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	gallery.assets = map[string]asset{"index.html": {data: []byte(indexPage)}}
	named := func() string {
		t.Helper()
		page := httptest.NewRecorder()
		gallery.handleWebapp(page, httptest.NewRequest(http.MethodGet, "/", nil))
		number := fmt.Sprint(gallery.contentNumber())
		if !strings.Contains(page.Body.String(), `"generation":`+number) ||
			!strings.HasSuffix(string(gallery.generationMessage("databaseReloaded")), `"generation":`+number+"}") {
			t.Fatalf("page and stream do not name %s: %s", number, page.Body)
		}
		return number
	}
	first := named()
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	second := named()
	if second == first {
		t.Fatal("new content has the old number")
	}
	time.Sleep(10 * time.Millisecond)
	gallery.accessState, _ = gallery.newAccess(nil)
	if named() == second {
		t.Fatal("changed accounts have the old number")
	}
}

func TestEveryRequestOfAGalleryWithoutAccountsCounts(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{})
	visit(t, gallery)
	if !gallery.presence.Here() {
		t.Fatal("nobody is there after a request")
	}
}

func TestOldTrashIsDeletedOnlyWhileSomebodyIsThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source := t.TempDir()
		gallery := stateTestGallery(t, []json.RawMessage{})
		gallery.config.Sources = []sourceConfig{{Dir: source, Index: filepath.Join(t.TempDir(), "photos.idx")}}
		old := filepath.Join(source, trashFolder, trashUntil+"1999-01-01")
		writeFiles(t, source, map[string]string{trashMarker: trashNote})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			gallery.emptyTrashLoop(ctx)
		}()
		defer func() {
			cancel()
			<-done
		}()
		gone := func() bool {
			synctest.Wait()
			_, err := os.Stat(old)
			return os.IsNotExist(err)
		}
		synctest.Wait()
		writeFiles(t, old, map[string]string{"a.jpg": "a"})
		time.Sleep(72 * time.Hour)
		if gone() {
			t.Fatal("Trash was deleted while nobody was there")
		}
		visit(t, gallery)
		if !gone() {
			t.Fatal("old Trash stays at the visit after days away")
		}
		writeFiles(t, old, map[string]string{"a.jpg": "a"})
		for range 23 {
			time.Sleep(time.Hour)
			visit(t, gallery)
		}
		if gone() {
			t.Fatal("Trash was deleted twice within a day")
		}
		time.Sleep(2 * time.Hour)
		visit(t, gallery)
		time.Sleep(time.Hour)
		if !gone() {
			t.Fatal("Trash stays although somebody was there for a day")
		}
	})
}

// A plugin service that is down is asked for again only while somebody is there.
func TestPluginServicesAreAskedOnlyWhileSomebodyIsThere(t *testing.T) {
	previous := pluginRetryInterval
	pluginRetryInterval = 10 * time.Millisecond
	t.Cleanup(func() { pluginRetryInterval = previous })
	var asked atomic.Int32
	plugin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer plugin.Close()
	gallery := stateTestGallery(t, []json.RawMessage{})
	services, err := plugins.LoadServicesInto(t.Context(), gallery.plugins,
		[]string{plugin.URL}, plugins.ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- discoverPlugins(ctx, gallery, services) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	time.Sleep(100 * time.Millisecond)
	atStart := asked.Load()
	time.Sleep(100 * time.Millisecond)
	if after := asked.Load(); after != atStart {
		t.Fatalf("asked %d more times with nobody there", after-atStart)
	}
	visit(t, gallery)
	deadline := time.Now().Add(5 * time.Second)
	for asked.Load() == atStart {
		if time.Now().After(deadline) {
			t.Fatal("not asked while somebody is there")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Every wrong password is counted for fail2ban: the form's and the ones past the
// guess limit too.
func TestEveryWrongPasswordIsLoggedAndCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery := newGallery(t, usersSettings(t, "- {username: alice, password: secret}\n")+
			"  publicUrl: https://photos.example\n")
		var logs lockedBuffer
		gallery.errorLogger.SetOutput(&logs)
		routes := gallery.routes()
		for range 8 {
			form := httptest.NewRequest(http.MethodPost, "/auth/sign-in",
				strings.NewReader("username=alice&password=wrong"))
			form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			form.RemoteAddr = "203.0.113.5:1234"
			routes.ServeHTTP(httptest.NewRecorder(), form)
			basic := httptest.NewRequest(http.MethodGet, "/api/events.json", nil)
			basic.RemoteAddr = "203.0.113.6:1234"
			basic.SetBasicAuth("alice", "wrong")
			routes.ServeHTTP(httptest.NewRecorder(), basic)
		}
		time.Sleep(61 * time.Second)
		synctest.Wait()
		got := logs.String()
		for _, address := range []string{"203.0.113.5", "203.0.113.6"} {
			line := `invalid credentials for user "alice". Block client with ip "` + address + `"`
			if strings.Count(got, line) != 2 {
				t.Errorf("log = %q", got)
			}
		}
		if strings.Count(got, "(7 more in the last minute)") != 2 {
			t.Errorf("not every refusal is counted: %q", got)
		}
	})
}

// A service that was away unseen leaves an import incomplete: its next answer
// asks for one import, and a service that keeps failing asks for no more.
func TestAnIncompleteImportAsksForOneMore(t *testing.T) {
	previous := pluginRetryInterval
	pluginRetryInterval = 10 * time.Millisecond
	t.Cleanup(func() { pluginRetryInterval = previous })
	plugin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		answer := `{"status":"ready"}`
		switch request.URL.Path {
		case "/plugin.json":
			answer = `{"name":"vision","version":"1.0.0","apiVersion":"1.0","capabilities":[` +
				`{"name":"objects","hooks":["extractor"],"entrySuffix":"objects.json","mediaTypes":["image"]}]}`
		case "/extract.schema.json":
			answer = `{"type":"object"}`
		}
		_, _ = writer.Write([]byte(answer))
	}))
	defer plugin.Close()
	gallery := stateTestGallery(t, []json.RawMessage{})
	services, err := plugins.LoadServicesInto(t.Context(), gallery.plugins,
		[]string{plugin.URL}, plugins.ServiceOptions{})
	if err != nil || services.Answering(t.Context()) != 1 {
		t.Fatalf("the service does not answer, err = %v", err)
	}
	gallery.presence.Seen()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- discoverPlugins(ctx, gallery, services) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	asks := func(incomplete, want bool) {
		t.Helper()
		gallery.reportImport(incomplete)
		select {
		case <-gallery.importAgain:
			if !want {
				t.Fatalf("an import asked for after incomplete = %t", incomplete)
			}
		case <-time.After(200 * time.Millisecond):
			if want {
				t.Fatal("no import asked for after an incomplete one")
			}
		}
	}
	asks(false, false)
	asks(true, true)
	asks(true, false)
	asks(true, true)
	asks(false, false)
}

// With nobody there a running server does not import a new photo; a visit does.
func TestAServerNobodyUsesLeavesNewPhotosAlone(t *testing.T) {
	previous := idleAfter
	idleAfter = 300 * time.Millisecond
	t.Cleanup(func() { idleAfter = previous })
	gallery, launch, _, sourceDir := sourceServerFixture(t)
	var logs lockedBuffer
	configureServerLogger(gallery, []loggerConfig{{Type: "console", Level: "info"}}, &logs)
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() { result <- serveWithContext(ctx, gallery, launch) }()
	defer func() {
		cancel()
		if err := waitForServeResult(t, result); err != nil {
			t.Error(err)
		}
	}()
	databaseURL := "http://" + gallery.Address + "/api/database.json"
	waitForServedEntries(t, result, databaseURL, 1)
	time.Sleep(time.Second)
	photo, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "native-photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, sourceDir, map[string]string{"two.jpg": string(photo)})
	atRest := logs.String()
	time.Sleep(time.Second)
	if after := logs.String(); after != atRest {
		t.Fatalf("the server worked with nobody there: %q", strings.TrimPrefix(after, atRest))
	}
	waitForServedEntries(t, result, databaseURL, 2)
}

func TestTheGalleryTrashGetsNoWatch(t *testing.T) {
	source := t.TempDir()
	if inGalleryTrash(source, trashFolder) {
		t.Fatal("a folder without the marker is somebody's own")
	}
	writeFiles(t, source, map[string]string{trashMarker: trashNote})
	for folder, want := range map[string]bool{trashFolder: true, trashFolder + "/until 2027-01-01": true,
		".": false, "Trips/" + trashFolder: false} {
		if inGalleryTrash(source, folder) != want {
			t.Errorf("%s = %t", folder, !want)
		}
	}
}

// What another command writes into database.db and events.db shows at the next
// visit, and no look at them happens without one.
func TestAnotherCommandsChangesShowAtTheNextVisit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		photo := func(name string) []json.RawMessage {
			return []json.RawMessage{json.RawMessage(`{"id":"` + stateEntryID +
				`","type":"image","name":"` + name + `","files":[]}`)}
		}
		gallery := stateTestGallery(t, photo("first"))
		ctx, cancel := context.WithCancel(t.Context())
		done := gallery.watch(ctx)
		defer func() {
			cancel()
			<-done
		}()
		served := func() any {
			synctest.Wait()
			return databaseResponse(t, gallery, "")[0]["name"]
		}
		visit(t, gallery)
		time.Sleep(time.Hour)
		mustReplaceDatabase(t, gallery.DatabaseFile, photo("second"))
		time.Sleep(72 * time.Hour)
		if name := served(); name != "first" {
			t.Fatalf("loaded %v with nobody there", name)
		}
		visit(t, gallery)
		if name := served(); name != "second" {
			t.Fatalf("after a visit = %v", name)
		}
		// The server's own import shows with nobody there.
		time.Sleep(time.Hour)
		mustReplaceDatabase(t, gallery.DatabaseFile, photo("third"))
		gallery.publishImport()
		if name := served(); name != "third" {
			t.Fatalf("after an import = %v", name)
		}
	})
}

// A database that comes where no folder was is found at the next visit.
func TestADatabaseInAFolderThatComesLaterIsFound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery := stateTestGallery(t, []json.RawMessage{})
		gallery.DatabaseFile = filepath.Join(t.TempDir(), "later", "database.db")
		ctx, cancel := context.WithCancel(t.Context())
		done := gallery.watch(ctx)
		defer func() {
			cancel()
			<-done
		}()
		writeFiles(t, filepath.Dir(gallery.DatabaseFile), map[string]string{"other": "x"})
		mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{
			json.RawMessage(`{"id":"` + stateEntryID + `","type":"image","files":[]}`),
		})
		visit(t, gallery)
		time.Sleep(reloadInterval)
		synctest.Wait()
		if entries := databaseResponse(t, gallery, ""); len(entries) != 1 {
			t.Fatalf("entries = %v", entries)
		}
	})
}

// Face groups go on without a person and without a look at events.db.
func TestFaceGroupsAreBuiltFromTheEventsInMemory(t *testing.T) {
	gallery := stateTestGallery(t,
		peoplePhotos(t, 1, 0.1, make([]float64, 2*maxNewFaces+1)...))
	mustReplaceBytes(t, gallery.EventsFile, []byte("not an events file"))
	for len(gallery.faces.waiting) > 0 {
		if err := gallery.groupWaitingFaces(); err != nil {
			t.Fatal(err)
		}
	}
	if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{2*maxNewFaces + 1}) {
		t.Fatalf("cards = %v", counts)
	}
}

// A stranger gets the web app and reaches no disk for it.
func TestTheWebAppIsServedFromMemory(t *testing.T) {
	gallery := newGallery(t, "server: {}\n")
	for _, name := range []string{"index.html", "favicon.ico"} {
		if err := os.Remove(filepath.Join(os.Getenv("REVERIES_WEBAPP_DIR"), name)); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]string{"/favicon.ico": "icon", "/": `<script id="gallery"`} {
		response := httptest.NewRecorder()
		gallery.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), want) {
			t.Errorf("%s = %d %q", path, response.Code, response.Body)
		}
	}
}

// Requests of a stranger write no line each.
func TestAStrangerWritesNoLinePerRequest(t *testing.T) {
	gallery := newGallery(t, usersSettings(t, "- {username: alice, password: secret}\n")+
		"  publicUrl: https://photos.example\n")
	var logs lockedBuffer
	gallery.errorLogger.SetOutput(&logs)
	routes := gallery.routes()
	for range 20 {
		refused := httptest.NewRequest(http.MethodPost, "/auth/new-passkey", strings.NewReader("invite=junk"))
		refused.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		refused.RemoteAddr = "203.0.113.5:1234"
		routes.ServeHTTP(httptest.NewRecorder(), refused)
		wrong := httptest.NewRequest(http.MethodGet, "/api/events.json", nil)
		wrong.RemoteAddr = "203.0.113.6:1234"
		wrong.SetBasicAuth("alice", "wrong")
		routes.ServeHTTP(httptest.NewRecorder(), wrong)
		expired := httptest.NewRequest(http.MethodPost, "/auth/passkey/finish", strings.NewReader("junk"))
		expired.RemoteAddr = "203.0.113.7:1234"
		routes.ServeHTTP(httptest.NewRecorder(), expired)
	}
	got := logs.String()
	if strings.Count(got, "\n") != 3 || !strings.Contains(got, `ip "203.0.113.5"`) ||
		!strings.Contains(got, `ip "203.0.113.6"`) || strings.Contains(got, "203.0.113.7") ||
		!strings.Contains(got, "this took too long") {
		t.Fatalf("log = %q", got)
	}
}

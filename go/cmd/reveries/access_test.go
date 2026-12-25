package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	aliceEntry = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	bobEntry   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	alicePass  = "alice:pa"
	bobPass    = "bob:pb"
)

func previewName(id string) string {
	return id[:2] + "/" + id[2:4] + "/" + id[4:] + "-image-preview-128.jpg"
}

func newAccessServer(t *testing.T) *httptest.Server {
	t.Helper()
	storage, source := t.TempDir(), t.TempDir()
	files := map[string]string{
		filepath.Join(storage, previewName(aliceEntry)):                        "preview-alice",
		filepath.Join(storage, previewName(bobEntry)):                          "preview-bob",
		filepath.Join(storage, "ff/ff/"+strings.Repeat("f", 36)+"-orphan.jpg"): "orphan",
		filepath.Join(source, "a.jpg"):                                         "source-alice",
		filepath.Join(source, "page.html"):                                     "<script>alice</script>",
		filepath.Join(source, "b.jpg"):                                         "source-bob",
		filepath.Join(source, "unindexed.jpg"):                                 "unindexed",
		filepath.Join(source, ".git/config"):                                   "token",
	}
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	webapp := t.TempDir()
	if err := os.WriteFile(filepath.Join(webapp, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	database := filepath.Join(t.TempDir(), "database.db")
	if err := replaceDatabase(database, []json.RawMessage{
		json.RawMessage(`{"id":"` + aliceEntry + `","type":"image","tags":["a"],"description":"family secret",` +
			`"files":[{"index":"photos","filename":"a.jpg"},{"index":"photos","filename":"page.html"}],` +
			`"plugin":{"inferenceVision":{"text":{"data":"Hlavní nádraží"}}},` +
			`"previews":["` + previewName(aliceEntry) + `"]}`),
		json.RawMessage(`{"id":"` + bobEntry + `","type":"image","tags":["b"],` +
			`"files":[{"index":"photos","filename":"b.jpg"}],` +
			`"previews":["` + previewName(bobEntry) + `"]}`),
	}); err != nil {
		t.Fatal(err)
	}
	users := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(users, []byte(
		"- {username: alice, password: '{PLAIN}pa', filter: 'tag:a'}\n"+
			"- {username: bob, password: '{PLAIN}pb', filter: 'tag:b', admin: true}\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}
	config := writeConfig(t,
		"database: {file: "+database+"}\n"+
			"storage: {dir: "+storage+"}\n"+
			"events: {file: "+filepath.Join(t.TempDir(), "events.db")+"}\n"+
			"sources: [{index: "+filepath.Join(t.TempDir(), "photos.idx")+
			", dir: "+source+", downloadable: true}]\n"+
			"server:\n  auth:\n    usersFile: "+users+"\n")
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatalf("loadGallery: %v", err)
	}
	server := httptest.NewServer(gallery.routes())
	t.Cleanup(server.Close)
	return server
}

func accessGet(t *testing.T, server *httptest.Server, path, user string) (int, http.Header, string) {
	t.Helper()
	var headers map[string]string
	if user != "" {
		headers = basicHeader(user)
	}
	status, header, body := httpCall(t, server.Client(), http.MethodGet, server.URL+path, "", headers)
	return status, header, string(body)
}

func accessPush(t *testing.T, server *httptest.Server, user, id string, targets ...string) int {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"type": "userAction", "id": id, "targetIds": targets,
		"actions": []map[string]string{{"action": "addTag", "value": "x"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	headers := basicHeader(user)
	headers["Content-Type"] = "application/json"
	status, _, _ := httpCall(t, server.Client(), http.MethodPost, server.URL+"/api/events", string(body), headers)
	return status
}

func TestUsersReachOnlyTheirOwnFiles(t *testing.T) {
	server := newAccessServer(t)
	for _, test := range []struct {
		path, owner, other, body string
	}{
		{"/files/" + previewName(aliceEntry), alicePass, bobPass, "preview-alice"},
		{"/view/files/" + previewName(aliceEntry), alicePass, bobPass, "preview-alice"},
		{"/files/" + previewName(bobEntry), bobPass, alicePass, "preview-bob"},
		{"/view/files/" + previewName(bobEntry), bobPass, alicePass, "preview-bob"},
		{"/api/sources/photos/a.jpg", alicePass, bobPass, "source-alice"},
		{"/api/sources/photos/b.jpg", bobPass, alicePass, "source-bob"},
	} {
		status, _, body := accessGet(t, server, test.path, test.owner)
		if status != http.StatusOK || body != test.body {
			t.Errorf("%s as its owner = %d %q", test.path, status, body)
		}
		status, _, body = accessGet(t, server, test.path, test.other)
		if status != http.StatusNotFound || strings.Contains(body, test.body) {
			t.Errorf("%s as the other user = %d %q", test.path, status, body)
		}
		status, _, body = accessGet(t, server, test.path, "")
		if status != http.StatusUnauthorized || strings.Contains(body, test.body) {
			t.Errorf("%s without credentials = %d %q", test.path, status, body)
		}
	}
}

// A tag written as a phone writes it hides the photo from a member, an album
// link on every route, and only from them.
func TestAHiddenPhotoIsForAdminsOnly(t *testing.T) {
	gallery, _ := newZipTestGallery(t)
	routes := gallery.routes()
	opened := call{path: "/auth/share/album-token", peer: remote}.serve(routes)
	album := map[string]string{"Cookie": opened.Result().Cookies()[0].String()}
	viewers := map[string]map[string]string{
		"member": basicHeader(bobPass), "filtered member": basicHeader(alicePass), "album": album,
		"admin": basicHeader("owner:secret"),
	}
	sees := func(name string) map[string]bool {
		headers := viewers[name]
		get := func(path string) *httptest.ResponseRecorder {
			return call{path: path, peer: remote, headers: headers}.serve(routes)
		}
		zipCall := postZip("", url.Values{"id": {aliceEntry}})
		zipCall.headers = headers
		return map[string]bool{
			"entry":     get("/api/entry/"+aliceEntry).Code == http.StatusOK,
			"original":  get("/api/sources/photos/a.jpg").Code == http.StatusOK,
			"search":    strings.Contains(get("/api/search.json?q=").Body.String(), aliceEntry),
			"by tag":    strings.Contains(get("/api/search.json?q=tag:hidden").Body.String(), aliceEntry),
			"database":  strings.Contains(get("/api/database.json").Body.String(), aliceEntry),
			"years":     strings.Contains(get("/api/suggest.json?browse=years").Body.String(), "2025"),
			"tag names": strings.Contains(get("/api/suggest.json").Body.String(), `"Hidden"`),
			"zip":       zipCall.serve(routes).Code == http.StatusOK,
		}
	}
	for name := range viewers {
		if seen := sees(name); !seen["entry"] || !seen["original"] || !seen["search"] || !seen["zip"] {
			t.Fatalf("before the tag %s sees %v", name, seen)
		}
	}
	headers := basicHeader("owner:secret")
	body := `{"type":"userAction","id":"hide-1","targetIds":["` + aliceEntry + `"],"actions":[{"action":"addTag","value":"Hidden"}]}`
	request := httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(body))
	request.RemoteAddr = remote
	request.Header.Set("Authorization", headers["Authorization"])
	request.Header.Set("Content-Type", "application/json")
	written := httptest.NewRecorder()
	routes.ServeHTTP(written, request)
	if written.Code != http.StatusCreated {
		t.Fatalf("tag = %d %s", written.Code, written.Body)
	}
	for name := range viewers {
		for place, seen := range sees(name) {
			if seen != (name == "admin") {
				t.Errorf("%s in %s: seen %v", name, place, seen)
			}
		}
	}
}

func TestAFileNoEntryOwnsIsServedToNobody(t *testing.T) {
	server := newAccessServer(t)
	for _, test := range []struct{ path, user string }{
		{"/files/ff/ff/" + strings.Repeat("f", 36) + "-orphan.jpg", alicePass},
		{"/api/sources/photos/unindexed.jpg", alicePass},
		{"/api/sources/photos/.git/config", alicePass},
		{"/api/sources/photos/.git/config", bobPass},
	} {
		if status, _, body := accessGet(t, server, test.path, test.user); status != http.StatusNotFound {
			t.Errorf("%s = %d %q", test.path, status, body)
		}
	}
}

// A path that climbs out of one entry's directory into another's must not
// pass the check made on the first.
func TestAClimbingPathDoesNotReachAnotherUsersFile(t *testing.T) {
	server := newAccessServer(t)
	own := previewName(aliceEntry)
	for _, path := range []string{
		"/files/" + own + "/../../../" + previewName(bobEntry),
		"/files/" + own + "/%2e%2e/%2e%2e/%2e%2e/" + previewName(bobEntry),
		"/files/" + own + "%2f..%2f..%2f..%2f" + previewName(bobEntry),
		"/files/aa/aa/./" + aliceEntry[4:] + "-x/../" + previewName(bobEntry),
	} {
		status, _, body := accessGet(t, server, path, alicePass)
		if status == http.StatusOK || strings.Contains(body, "preview-bob") {
			t.Errorf("alice reached bob's file by %s: %d %q", path, status, body)
		}
	}
}

func TestStorageFilesAreRevalidatedPrivately(t *testing.T) {
	server := newAccessServer(t)
	for _, path := range []string{"/files/", "/view/files/"} {
		status, header, _ := accessGet(t, server, path+previewName(aliceEntry), alicePass)
		if status != http.StatusOK || header.Get("ETag") == "" ||
			header.Get("Cache-Control") != "private, no-cache" {
			t.Errorf("%s = %d %v", path, status, header)
		}
	}
}

func TestSourceFilesAreDownloadsNotPages(t *testing.T) {
	server := newAccessServer(t)
	status, header, _ := accessGet(t, server, "/api/sources/photos/page.html", alicePass)
	if status != http.StatusOK ||
		header.Get("X-Content-Type-Options") != "nosniff" ||
		header.Get("Content-Disposition") != "attachment" ||
		header.Get("Cache-Control") != "private, max-age=7200" {
		t.Errorf("page.html = %d %v", status, header)
	}
}

func TestUsersSeeOnlyTheirOwnEntries(t *testing.T) {
	server := newAccessServer(t)
	for _, test := range []struct{ user, own, other string }{
		{alicePass, aliceEntry, bobEntry}, {bobPass, bobEntry, aliceEntry},
	} {
		if status, _, body := accessGet(t, server, "/api/entry/"+test.own, test.user); status != http.StatusOK {
			t.Errorf("%s on its own entry = %d %s", test.user, status, body)
		}
		if status, _, body := accessGet(t, server, "/api/entry/"+test.other, test.user); status != http.StatusNotFound {
			t.Errorf("%s on the other entry = %d %s", test.user, status, body)
		}
		_, _, body := accessGet(t, server, "/api/search.json?q=id:"+test.other, test.user)
		if !strings.Contains(body, `"total":0`) {
			t.Errorf("%s searching the other entry = %s", test.user, body)
		}
		_, _, body = accessGet(t, server, "/api/database.json", test.user)
		if !strings.Contains(body, test.own) || strings.Contains(body, test.other) {
			t.Errorf("%s database = %s", test.user, body)
		}
		_, _, body = accessGet(t, server, "/api/suggest.json?q=", test.user)
		other := map[string]string{aliceEntry: `"a"`, bobEntry: `"b"`}[test.other]
		if strings.Contains(body, other) {
			t.Errorf("%s suggestions name the other user's tag %s: %s", test.user, other, body)
		}
	}
}

func TestAUserCannotPickAnotherUsersPhotoAsAPicture(t *testing.T) {
	server := newAccessServer(t)
	form := "name=Alice&picture="
	headers := basicHeader(alicePass)
	headers["Content-Type"] = "application/x-www-form-urlencoded"

	status, _, body := httpCall(
		t, server.Client(), http.MethodPost, server.URL+"/auth/account", form+bobEntry, headers,
	)
	if status != http.StatusBadRequest {
		t.Errorf("alice picking bob's photo = %d %s", status, body)
	}
	status, _, body = httpCall(
		t, server.Client(), http.MethodPost, server.URL+"/auth/account", form+aliceEntry, headers,
	)
	if status != http.StatusOK && status != http.StatusSeeOther {
		t.Errorf("alice picking her own photo = %d %s", status, body)
	}

	_, _, page := accessGet(t, server, "/auth/?picture="+bobEntry, alicePass)
	if strings.Contains(page, previewName(bobEntry)) || strings.Contains(page, bobEntry) {
		t.Errorf("alice's form is prefilled from bob's photo: %s", page)
	}
	_, _, page = accessGet(t, server, "/auth/", alicePass)
	if !strings.Contains(page, previewName(aliceEntry)) {
		t.Errorf("alice's saved picture is not on her page: %s", page)
	}

	for _, path := range []string{"/admin/", "/admin/users/bob/delete", "/admin/users"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			status, _, _ := httpCall(t, server.Client(), method, server.URL+path, form, headers)
			if status != http.StatusForbidden {
				t.Errorf("alice %s %s = %d, want 403", method, path, status)
			}
		}
	}
}

func TestAWhitelistedRequestWithoutAPublicViewIsChallenged(t *testing.T) {
	server := newAccessServer(t)
	for _, path := range []string{
		"/api/database.json", "/files/" + previewName(aliceEntry),
		"/api/sources/photos/a.jpg", "/api/entry/" + aliceEntry,
	} {
		status, _, body := accessGet(t, server, path, "")
		if status != http.StatusUnauthorized || !strings.Contains(body, "<title>Sign in</title>") ||
			strings.Contains(body, aliceEntry) || strings.Contains(body, bobEntry) {
			t.Errorf("without credentials %s = %d %q", path, status, body)
		}
	}
}

func TestATagWriteNeedsEveryTargetVisible(t *testing.T) {
	server := newAccessServer(t)
	cases := []struct {
		user    string
		targets []string
		want    int
	}{
		{alicePass, []string{aliceEntry}, http.StatusCreated},
		{alicePass, []string{bobEntry}, http.StatusForbidden},
		{alicePass, []string{aliceEntry, bobEntry}, http.StatusForbidden},
		{alicePass, []string{strings.Repeat("c", 40)}, http.StatusForbidden},
		{bobPass, []string{aliceEntry}, http.StatusForbidden},
		{bobPass, []string{bobEntry, aliceEntry}, http.StatusForbidden},
		{bobPass, []string{bobEntry}, http.StatusCreated},
	}
	for index, test := range cases {
		id := "tag-" + string(rune('a'+index))
		if got := accessPush(t, server, test.user, id, test.targets...); got != test.want {
			t.Errorf("%s tagging %v = %d, want %d", test.user, test.targets, got, test.want)
		}
	}
}

func TestEventsCarryOnlyWhatTheUserMaySee(t *testing.T) {
	server := newAccessServer(t)
	if got := accessPush(t, server, alicePass, "ev-alice", aliceEntry); got != http.StatusCreated {
		t.Fatalf("alice push = %d", got)
	}
	if got := accessPush(t, server, bobPass, "ev-bob", bobEntry); got != http.StatusCreated {
		t.Fatalf("bob push = %d", got)
	}
	for _, test := range []struct{ user, own, other string }{
		{alicePass, "ev-alice", "ev-bob"}, {bobPass, "ev-bob", "ev-alice"},
	} {
		status, _, body := accessGet(t, server, "/api/events.json", test.user)
		if status != http.StatusOK || !strings.Contains(body, test.own) ||
			strings.Contains(body, test.other) {
			t.Errorf("%s events = %d %s", test.user, status, body)
		}
	}
}

func openStream(t *testing.T, server *httptest.Server, user string) <-chan string {
	t.Helper()
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, server.URL+"/api/events/stream", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range basicHeader(user) {
		request.Header.Set(name, value)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	for line := range lines {
		if strings.Contains(line, "databaseReloaded") {
			return lines
		}
	}
	t.Fatal("stream ended before its preamble")
	return nil
}

func readUntil(t *testing.T, lines <-chan string, marker string) string {
	t.Helper()
	var seen strings.Builder
	timeout := time.After(10 * time.Second)
	for {
		select {
		case line, open := <-lines:
			if !open {
				t.Fatalf("stream closed before %s: %s", marker, seen.String())
			}
			seen.WriteString(line + "\n")
			if strings.Contains(line, marker) {
				return seen.String()
			}
		case <-timeout:
			t.Fatalf("no %s on the stream: %s", marker, seen.String())
		}
	}
}

func TestTheStreamSkipsEventsOfEntriesTheUserCannotSee(t *testing.T) {
	server := newAccessServer(t)
	alice := openStream(t, server, alicePass)
	bob := openStream(t, server, bobPass)
	for _, push := range []struct {
		user, id, target string
	}{
		{alicePass, "ev-alice", aliceEntry}, {bobPass, "ev-bob", bobEntry},
	} {
		if got := accessPush(t, server, push.user, push.id, push.target); got != http.StatusCreated {
			t.Fatalf("%s push = %d", push.user, got)
		}
	}
	if seen := readUntil(t, alice, "ev-alice"); strings.Contains(seen, "ev-bob") {
		t.Errorf("alice's stream carries bob's event: %s", seen)
	}
	if seen := readUntil(t, bob, "ev-bob"); strings.Contains(seen, "ev-alice") {
		t.Errorf("bob's stream carries alice's event: %s", seen)
	}
}

func TestMCPToolsFollowTheUsersFilter(t *testing.T) {
	server := newAccessServer(t)
	mcpRPC(t, server, "", alicePass, "initialize", map[string]any{
		"protocolVersion": "2025-11-25", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "1"},
	})
	own := mcpTool(t, server, "", alicePass, "get_entry", map[string]string{"id": aliceEntry})
	if own.IsError {
		t.Errorf("alice get_entry on her own entry failed: %+v", own)
	}
	other := mcpTool(t, server, "", alicePass, "get_entry", map[string]string{"id": bobEntry})
	if !other.IsError {
		t.Errorf("alice read bob's entry: %s", other.StructuredContent.Data)
	}
	tag := func(user string, ids ...string) mcpTestResult {
		return mcpTool(t, server, "", user, "tag", map[string]any{
			"entry_ids": ids, "tag": "x", "action": "add",
		})
	}
	if result := tag(alicePass, aliceEntry); result.IsError {
		t.Errorf("alice tagging her own entry failed: %+v", result)
	}
	for _, ids := range [][]string{{bobEntry}, {aliceEntry, bobEntry}} {
		result := tag(alicePass, ids...)
		if !result.IsError || len(result.Content) == 0 ||
			!strings.Contains(result.Content[0].Text, "403") {
			t.Errorf("alice tagging %v = %+v, want the 403 error", ids, result)
		}
	}
}

func newPersonalTagServer(t *testing.T, follows bool) *httptest.Server {
	t.Helper()
	users := "- {username: alice, password: '{PLAIN}pa', admin: true}\n" +
		"- {username: bob, password: '{PLAIN}pb'"
	if follows {
		users += ", follows: [alice]"
	}
	users += "}\n"
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(t.TempDir(), "database.db")
	if err := replaceDatabase(database, []json.RawMessage{
		json.RawMessage(`{"id":"` + aliceEntry +
			`","type":"image","date":"2024-07-01T12:00:00Z"}`),
		json.RawMessage(`{"id":"` + bobEntry +
			`","type":"image","date":"2024-07-02T12:00:00Z"}`),
	}); err != nil {
		t.Fatal(err)
	}
	config := newGalleryConfig(t, "server:\n  auth:\n    usersFile: "+
		file+"\n    public: {filter: ''}\n")
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	gallery.DatabaseFile = database
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gallery.routes())
	t.Cleanup(server.Close)
	return server
}

func personalTagPush(t *testing.T, server *httptest.Server,
	user, id, action, tag string,
) (int, string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"type": "userAction", "id": id, "targetIds": []string{aliceEntry},
		"actions": []map[string]string{{"action": action, "value": tag}},
	})
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Content-Type": "application/json"}
	if user != "" {
		for name, value := range basicHeader(user) {
			headers[name] = value
		}
	}
	status, _, response := httpCall(t, server.Client(), http.MethodPost,
		server.URL+"/api/events", string(body), headers)
	return status, string(response)
}

func TestAPersonalTagIsWrittenByItsOwnerOnly(t *testing.T) {
	server := newPersonalTagServer(t, false)
	for _, test := range []struct {
		id, user, action, tag, owner string
	}{
		{"own-add", alicePass, "addTag", "@alice/summer", ""},
		{"own-remove", alicePass, "removeTag", "@alice/summer", ""},
		{"other-add", alicePass, "addTag", "@bob/x", "bob"},
		{"other-remove", alicePass, "removeTag", "@bob/x", "bob"},
		{"anonymous", "", "addTag", "@alice/x", "alice"},
		{"shared", bobPass, "addTag", "summer", ""},
	} {
		t.Run(test.id, func(t *testing.T) {
			status, body := personalTagPush(t, server, test.user,
				test.id, test.action, test.tag)
			want := http.StatusCreated
			if test.owner != "" {
				want = http.StatusForbidden
				message := "Only " + test.owner + " may change the tag " + test.tag
				if !strings.Contains(body, message) {
					t.Errorf("response = %s, want %q", body, message)
				}
			}
			if status != want {
				t.Errorf("status = %d, want %d: %s", status, want, body)
			}
		})
	}
	result := mcpTool(t, server, "", alicePass, "tag", map[string]any{
		"entry_ids": []string{aliceEntry}, "tag": "@bob/x", "action": "add",
	})
	if !result.IsError || len(result.Content) == 0 ||
		!strings.Contains(result.Content[0].Text,
			"Only bob may change the tag @bob/x") {
		t.Errorf("MCP tag = %+v", result)
	}
}

func TestAPersonalTagHidesUntilFollowed(t *testing.T) {
	for _, follows := range []bool{false, true} {
		name := "unfollowed"
		if follows {
			name = "followed"
		}
		t.Run(name, func(t *testing.T) {
			server := newPersonalTagServer(t, follows)
			status, body := personalTagPush(t, server, alicePass,
				"summer", "addTag", "@alice/summer")
			if status != http.StatusCreated {
				t.Fatalf("tag = %d %s", status, body)
			}
			for _, user := range []string{bobPass, alicePass, "", alicePass} {
				shown := user == alicePass || user == bobPass && follows
				for _, path := range []string{
					"/api/search.json?q=id:" + aliceEntry,
					"/api/entry/" + aliceEntry,
					"/api/suggest.json",
					"/api/suggest.json?browse=albums&section=2024",
				} {
					status, _, body := accessGet(t, server, path, user)
					if status != http.StatusOK ||
						strings.Contains(body, "@alice/summer") != shown {
						t.Errorf("%s as %q = %d %s; shown=%v",
							path, user, status, body, shown)
					}
					if strings.HasPrefix(path, "/api/entry/") && !shown {
						var entry struct {
							Tags       []string
							TagQueries []tagQuery
						}
						if err := json.Unmarshal([]byte(body), &entry); err != nil {
							t.Fatal(err)
						}
						if len(entry.Tags) != 0 || len(entry.TagQueries) != 0 {
							t.Errorf("hidden entry tags = %+v", entry)
						}
					}
					if path == "/api/suggest.json" && !shown {
						var suggestions suggestions
						if err := json.Unmarshal([]byte(body), &suggestions); err != nil {
							t.Fatal(err)
						}
						if len(suggestions.Tags) != 0 || len(suggestions.Recent) != 0 {
							t.Errorf("hidden suggestions = %+v", suggestions)
						}
					}
					if strings.Contains(path, "browse=albums") && shown {
						var page browsePage
						if err := json.Unmarshal([]byte(body), &page); err != nil {
							t.Fatal(err)
						}
						index := slices.IndexFunc(page.Groups, func(group browseGroup) bool {
							return group.Key == "tag:@alice/summer"
						})
						if index < 0 {
							t.Fatalf("no personal tag card: %s", body)
						}
						group := page.Groups[index]
						_, _, result := accessGet(t, server,
							"/api/search.json?q="+url.QueryEscape(group.Query), user)
						var search searchPage
						if err := json.Unmarshal([]byte(result), &search); err != nil {
							t.Fatal(err)
						}
						if search.Total != 1 || group.Count != 1 {
							t.Errorf("card count=%d, search total=%d", group.Count, search.Total)
						}
					}
				}
			}
			for _, path := range []string{"/api/database.json", "/api/events.json"} {
				status, _, body := accessGet(t, server, path, bobPass)
				if status != http.StatusOK || !strings.Contains(body, "@alice/summer") {
					t.Errorf("raw %s = %d %s", path, status, body)
				}
			}
			_, _, page := accessGet(t, server, "/", bobPass)
			_, state, found := strings.Cut(page, `<script id="gallery" type="application/json">`)
			if !found {
				t.Fatal("no page state")
			}
			var decoded struct{ User webappUser }
			if err := json.NewDecoder(strings.NewReader(state)).Decode(&decoded); err != nil {
				t.Fatal(err)
			}
			if slices.Contains(decoded.User.Follows, "alice") != follows {
				t.Errorf("page user = %+v, follows=%v", decoded.User, follows)
			}
		})
	}
}

func TestPersonalTagsKeepSharedTagsAndGeneration(t *testing.T) {
	server := newPersonalTagServer(t, false)
	for _, tag := range []string{"first", "@alice/summer", "last", "@bob/x"} {
		user := alicePass
		if tag == "@bob/x" {
			user = bobPass
		}
		if status, body := personalTagPush(t, server, user, tag, "addTag", tag); status != http.StatusCreated {
			t.Fatalf("add %s = %d %s", tag, status, body)
		}
	}
	for _, test := range []struct {
		user string
		tags []string
	}{
		{alicePass, []string{"first", "@alice/summer", "last"}},
		{bobPass, []string{"first", "last", "@bob/x"}},
		{"", []string{"first", "last"}},
		{alicePass, []string{"first", "@alice/summer", "last"}},
	} {
		status, _, body := accessGet(t, server, "/api/search.json", test.user)
		var search searchPage
		if err := json.Unmarshal([]byte(body), &search); err != nil {
			t.Fatal(err)
		}
		if status != http.StatusOK || len(search.Items) != 2 {
			t.Fatalf("search = %d %s", status, body)
		}
		for _, item := range search.Items {
			if item.ID == aliceEntry && !slices.Equal(item.Tags, test.tags) ||
				item.ID == bobEntry && item.Tags != nil {
				t.Errorf("%q item tags = %+v, want %v", test.user, item, test.tags)
			}
		}
		status, _, body = accessGet(t, server, "/api/entry/"+aliceEntry, test.user)
		var entry struct {
			Tags       []string
			TagQueries []tagQuery
		}
		if err := json.Unmarshal([]byte(body), &entry); err != nil {
			t.Fatal(err)
		}
		if status != http.StatusOK || !slices.Equal(entry.Tags, test.tags) ||
			len(entry.TagQueries) != len(test.tags) {
			t.Errorf("%q entry = %d %s, want %v", test.user, status, body, test.tags)
		}
	}
}

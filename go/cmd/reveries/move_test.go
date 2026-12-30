package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func readTree(t *testing.T, dir string) string {
	t.Helper()
	names := []string{}
	err := filepath.WalkDir(dir, func(name string, row fs.DirEntry, err error) error {
		if err != nil || name == dir {
			return err
		}
		relative, err := filepath.Rel(dir, name)
		if row.IsDir() {
			relative += "/"
		} else {
			content, _ := os.ReadFile(name)
			relative += "=" + string(content[:min(len(content), 8)])
		}
		names = append(names, relative)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	return strings.Join(names, " ")
}

func TestMoveTakesTheWholeGroupAndNothingElse(t *testing.T) {
	for _, test := range []struct{ name, folder, photos, want string }{
		{"a new nested folder", "Trips/Prague", "in/a.jpg",
			"Trips/ Trips/Prague/ Trips/Prague/a.jpg.xmp=x Trips/Prague/a.jpg=photo-a Trips/Prague/a.mov=clip " +
				"in/ in/b.jpg=photo-b old/ old/c.jpg=photo-c"},
		{"a photo already there", "in", "in/a.jpg old/c.jpg",
			"in/ in/a.jpg.xmp=x in/a.jpg=photo-a in/a.mov=clip in/b.jpg=photo-b in/c.jpg=photo-c old/"},
		{"a photo at the top", "old", "top.jpg",
			"in/ in/a.jpg.xmp=x in/a.jpg=photo-a in/a.mov=clip in/b.jpg=photo-b old/ old/c.jpg=photo-c old/top.jpg=photo-t"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"in/a.jpg": "photo-a", "in/a.jpg.xmp": "x", "in/a.mov": "clip",
				"in/b.jpg": "photo-b", "old/c.jpg": "photo-c"})
			if strings.Contains(test.photos, "top") {
				writeFiles(t, dir, map[string]string{"top.jpg": "photo-t"})
			}
			if err := moveFiles(dir, strings.Fields(test.photos), test.folder); err != nil {
				t.Fatal(err)
			}
			if tree := readTree(t, dir); tree != test.want {
				t.Errorf("tree =\n%s\nwant\n%s", tree, test.want)
			}
		})
	}
}

func TestARefusedMoveChangesNothing(t *testing.T) {
	for _, test := range []struct{ name, folder, photos, want string }{
		{"the name exists", "old", "in/b.jpg in/a.jpg", "in/a.jpg and old/a.jpg would have the same name"},
		{"the name would join another photo", "clips", "in/b.jpg in/a.jpg", "would have the same name"},
		{"two selected photos share a name", "new", "in/a.jpg old/a.jpg", "would have the same name"},
		{"a file is gone", "new", "in/b.jpg in/gone.jpg", "in/gone.jpg is no longer there"},
		{"no name", "", "in/b.jpg", "type a folder name"},
		{"outside", "../out", "in/b.jpg", "cannot be a folder name"},
		{"absolute", "/out", "in/b.jpg", "cannot be a folder name"},
		{"hidden", "new/.hidden", "in/b.jpg", "cannot be a folder name"},
		{"not clean", "new//x", "in/b.jpg", "cannot be a folder name"},
		{"no query can name it", `it's \5"`, "in/b.jpg", "cannot be a folder name"},
		{"inside Trash", "trash/x", "in/b.jpg", "no folders of its own"},
		{"a file", "in/a.jpg", "in/b.jpg", "is not a folder"},
		{"a link", "link", "in/b.jpg", "is not a folder"},
		{"below a link", "link/x", "in/b.jpg", "is not a folder"},
		{"somebody's own Trash", "Trash", "in/b.jpg", "not the gallery's own"},
		{"a folder in the way", "blocked", "in/b.jpg in/a.jpg", "exists already"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"in/a.jpg": "photo-a", "in/b.jpg": "photo-b", "old/a.jpg": "other",
				"clips/a.mov": "clip", "Trash/own.jpg": "own", "blocked/a.jpg/x": "x"})
			if err := os.Symlink("old", filepath.Join(dir, "link")); err != nil {
				t.Fatal(err)
			}
			before := readTree(t, dir)
			err := moveFiles(dir, strings.Fields(test.photos), test.folder)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want %q", err, test.want)
			}
			if after := readTree(t, dir); after != before {
				t.Errorf("tree =\n%s\nwant\n%s", after, before)
			}
		})
	}
}

func TestAFailedMoveIntoTrashMovesNoFolder(t *testing.T) {
	until := "Trash/until " + time.Now().AddDate(0, 0, trashDays).Format(time.DateOnly)
	for _, test := range []struct {
		name, taken, want string
		mode              fs.FileMode
	}{
		{"a refusal", until + "/b/x.jpg", "would have the same name", 0o755},
		{"a failed rename", "c.jpg", "permission denied", 0o555},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"a/y.jpg": "photo-y", "b/x.jpg": "photo-x",
				trashMarker: trashNote, test.taken: "other"})
			if err := os.Chmod(filepath.Join(dir, "b"), test.mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "b"), 0o755) })
			err := moveFiles(dir, []string{"a/y.jpg", "b/x.jpg"}, trashFolder)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want %q", err, test.want)
			}
			for _, name := range []string{"a/y.jpg", "b/x.jpg"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func TestTrashIsMadeWithAMarkerAndEmptiedAfter180Days(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"in/a.jpg": "photo-a", "in/a.xmp": "x", "in/b.jpg": "photo-b", "in/c.jpg": "photo-c",
		"other/a.jpg": "photo-e"})
	if err := moveFiles(dir, []string{"in/a.jpg", "other/a.jpg"}, "Trash"); err != nil {
		t.Fatal(err)
	}
	if err := moveFiles(dir, []string{"in/b.jpg"}, "Trash"); err != nil {
		t.Fatalf("a second move into the marked Trash: %v", err)
	}
	writeFiles(t, dir, map[string]string{"Trash/2020-05-18/old.jpg": "photo-d"})
	until := "until " + time.Now().AddDate(0, 0, 180).Format(time.DateOnly)
	if data, err := os.ReadFile(filepath.Join(dir, "Trash", until, "other/a.jpg")); string(data) != "photo-e" {
		t.Fatalf("a photo of the same name = %q, %v", data, err)
	}
	if err := os.Symlink("../in", filepath.Join(dir, "Trash/until 2020-01-01")); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, test := range []struct {
		days    int
		deleted int
	}{{0, 0}, {180, 0}, {181, 1}, {182, 0}} {
		deleted, err := deleteOldTrash(dir, now.AddDate(0, 0, test.days))
		if err != nil || deleted != test.deleted {
			t.Errorf("day %d deleted %d files, err %v, want %d", test.days, deleted, err, test.deleted)
		}
	}
	want := "Trash/ Trash/.reveries-trash=Reveries Trash/2020-05-18/ Trash/2020-05-18/old.jpg=photo-d Trash/until 2020-01-01= in/ in/c.jpg=photo-c other/"
	if tree := readTree(t, dir); tree != want {
		t.Errorf("tree =\n%s\nwant\n%s", tree, want)
	}
}

func TestOnlyAPhotoThatIsDeletedHasALastDay(t *testing.T) {
	config := galleryConfig{Sources: []sourceConfig{{Dir: t.TempDir(), Index: "photos.idx"}}}
	for _, test := range []struct {
		files []string
		want  string
	}{
		{[]string{"Trash/until 2027-01-02/a.jpg", "Trash/until 2027-03-04/b/a.jpg"}, "2027-03-04"},
		{[]string{"Trash/until 2027-01-02/a.jpg", "Trash/by hand/a.jpg"}, ""},
		{[]string{"Trash/a.jpg"}, ""},
	} {
		files := []any{}
		for _, name := range test.files {
			files = append(files, map[string]any{"index": "photos", "filename": name})
		}
		if day := config.deletedAfter(&query.Entry{Fields: map[string]any{"files": files}}); day != test.want {
			t.Errorf("%v is deleted after %q, want %q", test.files, day, test.want)
		}
	}
}

func TestSomebodysOwnTrashIsNeverEmptied(t *testing.T) {
	dir, linked := t.TempDir(), t.TempDir()
	writeFiles(t, dir, map[string]string{"Trash/a.jpg": "photo-a"})
	writeFiles(t, linked, map[string]string{"mine/a.jpg": "photo-a", "mine/.reveries-trash": trashNote})
	if err := os.Symlink("mine", filepath.Join(linked, "Trash")); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{dir, linked, t.TempDir()} {
		if deleted, err := deleteOldTrash(root, time.Now().AddDate(1, 0, 0)); deleted != 0 || err != nil {
			t.Errorf("deleted %d files, err %v", deleted, err)
		}
	}
}

func TestOnlyATrashSeenWithoutAMarkerIsShown(t *testing.T) {
	own, marked := t.TempDir(), t.TempDir()
	writeFiles(t, own, map[string]string{"Trash/a.jpg": "photo-a"})
	writeFiles(t, marked, map[string]string{"Trash/a.jpg": "photo-a", trashMarker: trashNote})
	config := galleryConfig{Sources: []sourceConfig{
		{Dir: own, Index: "own.idx"}, {Dir: marked, Index: "marked.idx"},
	}}
	hidden := config.hiddenTrash()
	if hidden["own"] || !hidden["marked"] {
		t.Errorf("hidden = %v", hidden)
	}
}

func TestOnlyTheGallerysTrashIsListedAsTrash(t *testing.T) {
	own := map[string]string{"Trash/a.jpg": "photo-a"}
	marked := map[string]string{"Trash/a.jpg": "photo-a", trashMarker: trashNote}
	for _, test := range []struct {
		name          string
		first, second map[string]string
		want          string
	}{
		{"a disk that is away", nil, nil, `"total":1,.*"inTrash":true`},
		{"the gallery's own", marked, nil, `"total":1,.*"inTrash":true`},
		{"somebody's own", own, nil, `"total":1,.*"nameable":false}`},
		{"one of each", own, marked, `"inTrash":true`},
	} {
		t.Run(test.name, func(t *testing.T) {
			first, second := t.TempDir(), t.TempDir()
			writeFiles(t, first, test.first)
			writeFiles(t, second, test.second)
			database := filepath.Join(t.TempDir(), "database.db")
			mustReplaceDatabase(t, database, []json.RawMessage{json.RawMessage(
				`{"id":"` + aliceEntry + `","type":"image","files":[{"index":"first","filename":"Trash/a.jpg"}],"previews":[]}`)})
			config := writeConfig(t, "database: {file: "+database+"}\nstorage: {dir: "+t.TempDir()+"}\n"+
				"sources: [{index: first.idx, dir: "+first+"}, {index: second.idx, dir: "+second+"}]\n"+
				usersSettings(t, "- {username: admin, password: '{PLAIN}pw', admin: true}\n"))
			t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
			gallery, err := loadGallery(config)
			if err != nil {
				t.Fatal(err)
			}
			response := call{path: "/api/search.json?" + url.Values{"q": {trashQuery}}.Encode(),
				peer: loopback, headers: basicHeader(filingAdmin)}.serve(gallery.routes())
			if body := response.Body.String(); !regexp.MustCompile(test.want).MatchString(body) {
				t.Errorf("search = %s, want %s", body, test.want)
			}
		})
	}
}

type filingServer struct {
	t       *testing.T
	gallery *Gallery
	url     string
	dir     string
}

func (server filingServer) call(user, method, path, body string) (int, string) {
	server.t.Helper()
	headers := basicHeader(user)
	if method == http.MethodPost {
		headers["Content-Type"] = "application/x-www-form-urlencoded"
		if strings.HasPrefix(body, "{") {
			headers["Content-Type"] = "application/json"
		}
	}
	status, _, answer := httpCall(server.t, http.DefaultClient, method, server.url+path, body, headers)
	return status, string(answer)
}

func (server filingServer) move(user, folder string, ids ...string) (int, string) {
	return server.call(user, http.MethodPost, "/api/move", url.Values{"folder": {folder}, "id": ids}.Encode())
}

func (server filingServer) total(user, query string) int {
	server.t.Helper()
	status, body := server.call(user, http.MethodGet, "/api/search.json?"+url.Values{"q": {query}}.Encode(), "")
	var page searchPage
	if err := json.Unmarshal([]byte(body), &page); status != http.StatusOK || err != nil {
		server.t.Fatalf("search %s = %d %s", query, status, body)
	}
	return page.Total
}

func (server filingServer) waitForTotal(user, query string, want int) {
	server.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for total := -1; total != want; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			server.t.Fatalf("%s sees %d photos for %q, want %d", user, total, query, want)
		}
		total = server.total(user, query)
	}
}

const (
	filingAdmin  = "admin:pw"
	filingMember = "member:pw"
	filingGuest  = "guest:pw"
)

func newFilingServer(t *testing.T) filingServer {
	t.Helper()
	gallery, launch, _, dir := sourceServerFixture(t)
	photo := filepath.Join(dir, "Camera", "IMG_1.jpg")
	if err := os.Mkdir(filepath.Dir(photo), 0o755); err != nil {
		t.Fatal(err)
	}
	writeImportLifecycleImage(t, photo, "#1166cc")
	image, err := os.ReadFile(photo)
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"Camera/IMG_1.jpg":     string(image) + strings.Repeat("\x00", 1<<16),
		"Camera/IMG_1.jpg.xmp": "<x:xmpmeta xmlns:x='adobe:ns:meta/'/>",
	})
	everything := ""
	users := []userConfig{
		{Username: "admin", Password: "{PLAIN}pw", Admin: true},
		{Username: "member", Password: "{PLAIN}pw"},
		{Username: "guest", Password: "{PLAIN}pw", Admin: true, Share: "token", Filter: &everything},
	}
	if gallery.accessState, err = gallery.newAccess(users); err != nil {
		t.Fatal(err)
	}
	launch.WatchOptions.Delay, launch.WatchOptions.MaxDelay = time.Hour, 0
	// The page state is read from a page that has a place for it.
	gallery.assets["index.html"] = asset{data: []byte(indexPage)}
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	result := make(chan error, 1)
	ctx := t.Context()
	go func() { result <- serveWithContext(ctx, gallery, launch) }()
	t.Cleanup(func() {
		if err := waitForServeResult(t, result); err != nil {
			t.Error(err)
		}
	})
	server := filingServer{t: t, gallery: gallery, url: "http://" + gallery.Address, dir: dir}
	waitForHTTPStatus(t, result, server.url+"/ready", http.StatusOK)
	server.waitForTotal(filingAdmin, "", 2)
	return server
}

func TestOnlyAnAdminOfAWritableSourceMoves(t *testing.T) {
	server := newFilingServer(t)
	id := entryID(server.gallery.snapshot().bySource[sourceKey("photos", "Camera/IMG_1.jpg")])
	before := readTree(t, server.dir)
	for _, user := range []string{filingMember, filingGuest, "nobody:pw"} {
		if status, body := server.call(user, http.MethodGet, "/api/move", ""); status != 403 && status != 401 {
			t.Errorf("%s lists folders = %d %s", user, status, body)
		}
		if status, body := server.move(user, "Prague", id); status != 403 && status != 401 {
			t.Errorf("%s moves = %d %s", user, status, body)
		}
	}
	if status, body := server.call(filingAdmin, http.MethodGet, "/api/move", ""); status != 200 || body != "[\"Camera\"]\n" {
		t.Errorf("folders = %d %s", status, body)
	}
	if status, body := server.move(filingAdmin, "Prague", id, strings.Repeat("0", 40)); status != 409 ||
		!strings.Contains(body, "no longer in the gallery") {
		t.Errorf("unknown photo = %d %s", status, body)
	}
	if status, body := server.move(filingAdmin, "Prague"); status != 409 || !strings.Contains(body, "no photo is selected") {
		t.Errorf("no photo = %d %s", status, body)
	}
	if after := readTree(t, server.dir); after != before {
		t.Errorf("tree =\n%s\nwant\n%s", after, before)
	}
}

func TestAnAdminCannotMoveFromAReadOnlySource(t *testing.T) {
	gallery := newSourcedGallery(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"2024/holiday/a.jpg": "photo"})
	before := readTree(t, dir)
	routes := gallery.routes()
	request := postAs("root:rootpw", "/api/move", url.Values{
		"folder": {"Prague"}, "id": {familyEntry},
	})
	readOnly := t.TempDir()
	if err := os.Chmod(readOnly, 0o555); err != nil {
		t.Fatal(err)
	}
	gallery.config.Sources = []sourceConfig{{Dir: readOnly, Index: "photos.idx"}}
	if gallery.config.writableSource("photos") != nil {
		t.Error("the source is writable")
	}
	if response := request.serve(routes); response.Code != http.StatusForbidden {
		t.Errorf("move from read-only source = %d %s", response.Code, response.Body)
	}
	if after := readTree(t, dir); after != before {
		t.Errorf("tree =\n%s\nwant\n%s", after, before)
	}
}

func TestAMovedPhotoKeepsEverythingAndTrashHidesIt(t *testing.T) {
	server := newFilingServer(t)
	id := entryID(server.gallery.snapshot().bySource[sourceKey("photos", "Camera/IMG_1.jpg")])
	for index, action := range []string{"addTag", "comment"} {
		event := fmt.Sprintf(`{"type":"userAction","id":"e%d","targetIds":[%q],"actions":[{"action":%q,"value":"sunny"}]}`, index, id, action)
		if status, body := server.call(filingMember, http.MethodPost, "/api/events", event); status != http.StatusCreated {
			t.Fatalf("event = %d %s", status, body)
		}
	}
	entry := func(user string) map[string]any {
		status, body := server.call(user, http.MethodGet, "/api/entry/"+id, "")
		var fields map[string]any
		if err := json.Unmarshal([]byte(body), &fields); err != nil || status != http.StatusOK {
			t.Fatalf("entry = %d %s", status, body)
		}
		return fields
	}
	before := entry(filingMember)
	if status, body := server.move(filingAdmin, "Trips/Prague", id); status != http.StatusNoContent {
		t.Fatalf("move = %d %s", status, body)
	}
	server.waitForTotal(filingMember, `path:"Trips/Prague"`, 1)
	after := entry(filingMember)
	for _, field := range []string{"id", "tags", "comments", "previews", "date", "width", "vibrantColors"} {
		if fmt.Sprint(after[field]) != fmt.Sprint(before[field]) || before[field] == nil {
			t.Errorf("%s = %v, want %v", field, after[field], before[field])
		}
	}
	if files := fmt.Sprint(after["files"]); strings.Count(files, "Trips/Prague/IMG_1.jpg") != 2 || strings.Contains(files, "Camera") {
		t.Errorf("files = %s", files)
	}

	if status, body := server.move(filingAdmin, "Trash", id); status != http.StatusNoContent {
		t.Fatalf("trash = %d %s", status, body)
	}
	server.waitForTotal(filingAdmin, trashQuery, 1)
	if status, body := server.move(filingAdmin, "Trash", id); status != http.StatusConflict ||
		!strings.Contains(body, "the photos are in Trash already") {
		t.Errorf("trash again = %d %s", status, body)
	}
	preview := "/files/" + before["previews"].([]any)[0].(string)
	if trashed := entry(filingAdmin); before["inTrash"] != nil || trashed["inTrash"] != true {
		t.Errorf("inTrash = %v before, %v in Trash", before["inTrash"], trashed["inTrash"])
	}
	if day, want := entry(filingAdmin)["deletedAfter"], time.Now().AddDate(0, 0, 180).Format(time.DateOnly); day != want {
		t.Errorf("deletedAfter = %v, want %s", day, want)
	}
	for user, told := range map[string]bool{filingAdmin: true, filingMember: false} {
		if _, body := server.call(user, http.MethodGet, "/photos", ""); strings.Contains(body, `"trashDays":180`) != told {
			t.Errorf("%s is told how long Trash keeps a photo: %v", user, !told)
		}
	}
	for _, user := range []string{filingAdmin, filingMember, filingGuest} {
		isAdmin := user == filingAdmin
		for _, query := range []string{"", "tag:sunny", "id:" + id, trashQuery + " or id:" + id} {
			want := 0
			if query == "" {
				want = 1
			}
			if total := server.total(user, query); total != want {
				t.Errorf("%s sees %d photos for %q, want %d", user, total, query, want)
			}
		}
		if total := server.total(user, trashQuery+" order by date asc"); total == 1 != isAdmin {
			t.Errorf("%s sees %d photos in Trash", user, total)
		}
		for path, visible := range map[string]bool{
			"/api/entry/" + id: isAdmin, preview: isAdmin,
			"/api/sources/photos/Trash/IMG_1.jpg": false,
		} {
			if status, body := server.call(user, http.MethodGet, path, ""); (status == http.StatusOK) != visible {
				t.Errorf("%s gets %s = %d %.80s", user, path, status, body)
			}
		}
		for _, form := range []url.Values{{"id": {id}}, {"q": {"id:" + id}}} {
			form.Set("password", zipPassword)
			if status, body := server.call(user, http.MethodPost, "/api/zip", form.Encode()); status != http.StatusNotFound {
				t.Errorf("%s downloads the photo in Trash = %d %.80s", user, status, body)
			}
		}
		for _, path := range []string{
			"/api/database.json", "/api/events.json", "/api/suggest.json", "/api/suggest.json?browse=home",
			"/api/suggest.json?browse=albums&section=all", "/api/suggest.json?browse=similar:" + id,
			"/api/database.json?" + url.Values{"q": {trashQuery}}.Encode(), "/view/" + id + "?q=",
		} {
			if _, body := server.call(user, http.MethodGet, path, ""); strings.Contains(body, id[4:]) && !(isAdmin && strings.HasPrefix(path, "/view")) ||
				strings.Contains(body, "Trash") || strings.Contains(body, "sunny") {
				t.Errorf("%s finds the photo in %s: %s", user, path, body)
			}
		}
	}
	if status, _ := server.call(filingAdmin, http.MethodPost, "/api/links", "days=7&photo="+id); status != http.StatusNotFound {
		t.Errorf("a photo link into Trash = %d", status)
	}
	request := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_entry","arguments":{"id":"` + id + `"}}}`
	headers := basicHeader(filingAdmin)
	headers["Content-Type"], headers["Accept"] = "application/json", "application/json, text/event-stream"
	if _, _, body := httpCall(t, http.DefaultClient, http.MethodPost, server.url+"/mcp", request, headers); !strings.Contains(string(body), "entry not found") {
		t.Errorf("MCP = %s", body)
	}

	if status, body := server.move(filingAdmin, "Trips/Prague", id); status != http.StatusNoContent {
		t.Fatalf("move out of Trash = %d %s", status, body)
	}
	server.waitForTotal(filingMember, "tag:sunny", 1)
	server.waitForTotal(filingAdmin, trashQuery, 0)

	server.gallery.emptyTrash(time.Now().AddDate(1, 0, 0))
	if tree := readTree(t, server.dir); !strings.Contains(tree, "Trips/Prague/IMG_1.jpg=") || !strings.Contains(tree, "Trips/Prague/IMG_1.jpg.xmp=") {
		t.Errorf("tree = %s", tree)
	}
}

func TestAPhotoWithACopyOutsideTrashStaysWithoutTheTrashedCopy(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{trashMarker: trashNote})
	database := filepath.Join(t.TempDir(), "database.db")
	mustReplaceDatabase(t, database, []json.RawMessage{json.RawMessage(
		`{"id":"` + aliceEntry + `","type":"image","files":[{"index":"photos","filename":"Trash/a.jpg"},{"index":"photos","filename":"Prague/a.jpg"}],"previews":[]}`)})
	config := writeConfig(t, "database: {file: "+database+"}\nstorage: {dir: "+t.TempDir()+"}\n"+
		"sources: [{index: photos.idx, dir: "+dir+"}]\n")
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	generation := gallery.snapshot()
	if generation.byID[aliceEntry] == nil || generation.isTrashed(aliceEntry) ||
		generation.bySource[sourceKey("photos", "Trash/a.jpg")] != nil || strings.Contains(string(generation.byID[aliceEntry].Raw()), "Trash") {
		t.Error("the photo is not served from its live copy alone")
	}
	response := call{path: "/api/suggest.json", peer: loopback}.serve(gallery.routes())
	if body := response.Body.String(); !strings.Contains(body, `"path":"Prague"`) || strings.Contains(body, "Trash") {
		t.Errorf("suggestions = %s", body)
	}
}

// A folder in a source that holds nothing would read as a deletion of all.
func TestMoveToTrashWritesNothingWhenThePhotosAreGone(t *testing.T) {
	dir := t.TempDir()
	if err := moveFiles(dir, []string{"a.jpg"}, trashFolder); err == nil {
		t.Error("the move of a photo that is gone succeeded")
	}
	if tree := readTree(t, dir); tree != "" {
		t.Errorf("tree = %s", tree)
	}
}

func TestAPhotoInALinkedFolderIsServedButNotMoved(t *testing.T) {
	dir, disk := t.TempDir(), t.TempDir()
	writeFiles(t, disk, map[string]string{"trip/in/a.jpg": "photo-a", "secret": "other"})
	for name, target := range map[string]string{"trip": filepath.Join(disk, "trip"), "b.jpg": filepath.Join(disk, "secret")} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(disk, "secret"), filepath.Join(disk, "trip/in/link.jpg")); err != nil {
		t.Fatal(err)
	}
	handle, info, err := server.OpenRegularFileInRoot(galleryindex.Folder(dir, "trip/in/a.jpg"))
	if err != nil || info.Size() != 7 {
		t.Fatalf("open: %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"b.jpg", "trip/in/link.jpg", "trip/../../secret", "../secret"} {
		if handle, _, err := server.OpenRegularFileInRoot(galleryindex.Folder(dir, name)); err == nil {
			_ = handle.Close()
			t.Errorf("%s opened", name)
		}
	}
	for _, folder := range []string{"new", trashFolder} {
		before := readTree(t, disk)
		if err := moveFiles(dir, []string{"trip/in/a.jpg"}, folder); err == nil || !strings.Contains(err.Error(), "linked folder") {
			t.Errorf("move to %s: %v", folder, err)
		}
		if after := readTree(t, disk); after != before {
			t.Errorf("tree =\n%s\nwant\n%s", after, before)
		}
	}
}

func TestPutBackReturnsPhotosAndSidecarsToOriginalFolders(t *testing.T) {
	dir := t.TempDir()
	until := "Trash/until 2027-06-27"
	writeFiles(t, dir, map[string]string{
		trashMarker:                            trashNote,
		until + "/20240518_our-trip/a.jpg":     "photo-a",
		until + "/20240518_our-trip/a.jpg.xmp": "xmp-a",
		until + "/20240518_our-trip/a.mov":     "clip-a",
		until + "/2024/nested/b.jpg":           "photo-b",
		until + "/top.jpg":                     "photo-t",
		until + "/top.jpg.xmp":                 "xmp-t",
		until + "/stay/c.jpg":                  "photo-c",
	})
	if err := restoreFiles(dir, []string{
		until + "/20240518_our-trip/a.jpg",
		until + "/2024/nested/b.jpg",
		until + "/top.jpg",
	}); err != nil {
		t.Fatal(err)
	}
	tree := readTree(t, dir)
	for _, want := range []string{
		"20240518_our-trip/a.jpg=photo-a",
		"20240518_our-trip/a.jpg.xmp=xmp-a",
		"20240518_our-trip/a.mov=clip-a",
		"2024/nested/b.jpg=photo-b",
		"top.jpg=photo-t",
		"top.jpg.xmp=xmp-t",
		until + "/stay/c.jpg=photo-c",
	} {
		if !strings.Contains(tree, want) {
			t.Errorf("tree lacks %q:\n%s", want, tree)
		}
	}
	for _, gone := range []string{until + "/20240518_our-trip/a.jpg=", until + "/top.jpg="} {
		if strings.Contains(tree, gone) {
			t.Errorf("tree still has %q:\n%s", gone, tree)
		}
	}
}

func TestARefusedPutBackChangesNothing(t *testing.T) {
	until := "Trash/until 2027-06-27"
	for _, test := range []struct {
		name   string
		photos []string
		want   string
	}{
		{"name taken in folder", []string{until + "/20240518_our-trip/ok.jpg", until + "/20240518_our-trip/taken.jpg"}, "would have the same name"},
		{"name taken at top", []string{until + "/20240518_our-trip/ok.jpg", until + "/top.jpg"}, "would have the same name in the top folder"},
		{"folder is a file", []string{until + "/20240518_our-trip/ok.jpg", until + "/blocked/a.jpg"}, "is not a folder"},
		{"no until folder", []string{until + "/20240518_our-trip/ok.jpg", "Trash/stray.jpg"}, "has no original folder"},
		{"non-date folder in Trash", []string{until + "/20240518_our-trip/ok.jpg", "Trash/manual/a.jpg"}, "has no original folder"},
		{"outside Trash", []string{"20240518_our-trip/taken.jpg"}, "has no original folder"},
		{"two dates same target", []string{until + "/20240518_our-trip/ok.jpg", "Trash/until 2027-06-28/20240518_our-trip/ok.jpg"}, "would have the same name"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				trashMarker:                                       trashNote,
				until + "/20240518_our-trip/ok.jpg":               "photo-ok",
				until + "/20240518_our-trip/taken.jpg":            "photo-tk",
				until + "/top.jpg":                                "photo-tp",
				until + "/blocked/a.jpg":                          "photo-bl",
				"Trash/until 2027-06-28/20240518_our-trip/ok.jpg": "photo-o2",
				"Trash/stray.jpg":                                 "stray",
				"Trash/manual/a.jpg":                              "manual",
				"20240518_our-trip/taken.jpg":                     "existing",
				"top.jpg":                                         "top-ex",
				"blocked":                                         "a-file",
			})
			before := readTree(t, dir)
			err := restoreFiles(dir, test.photos)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want %q", err, test.want)
			}
			if after := readTree(t, dir); after != before {
				t.Errorf("tree changed on refusal:\n%s\nwant\n%s", after, before)
			}
		})
	}
}

func TestPutBackEndpointChecksAdminAndReturnsPhoto(t *testing.T) {
	server := newFilingServer(t)
	id := entryID(server.gallery.snapshot().bySource[sourceKey("photos", "Camera/IMG_1.jpg")])
	if status, body := server.move(filingAdmin, trashFolder, id); status != http.StatusNoContent {
		t.Fatalf("trash = %d %s", status, body)
	}
	server.waitForTotal(filingAdmin, trashQuery, 1)
	server.waitForTotal(filingMember, "", 1)

	postRestore := func(login string, form url.Values) (int, string) {
		t.Helper()
		return server.call(login, http.MethodPost, "/api/move", form.Encode())
	}
	if status, _ := postRestore(filingMember, url.Values{"restore": {"1"}, "id": {id}}); status != http.StatusForbidden {
		t.Errorf("member put back = %d, want 403", status)
	}
	if status, _ := postRestore(filingAdmin, url.Values{"restore": {"1"}, "folder": {"other"}, "id": {id}}); status != http.StatusBadRequest {
		t.Errorf("restore + folder = %d, want 400", status)
	}
	conflict := filepath.Join(server.dir, "Camera/IMG_1.jpg")
	writeFiles(t, server.dir, map[string]string{"Camera/IMG_1.jpg": "conflict"})
	status, body := postRestore(filingAdmin, url.Values{"restore": {"1"}, "id": {id}})
	if status != http.StatusConflict || !strings.Contains(body, "Use Move") {
		t.Errorf("conflicting put back = %d %s, want 409 mentioning Use Move", status, body)
	}
	if err := os.Remove(conflict); err != nil {
		t.Fatal(err)
	}
	if status, body := postRestore(filingAdmin, url.Values{"restore": {"1"}, "id": {id}}); status != http.StatusNoContent {
		t.Fatalf("put back = %d %s", status, body)
	}
	server.waitForTotal(filingAdmin, trashQuery, 0)
	server.waitForTotal(filingMember, "", 2)
	if tree := readTree(t, server.dir); !strings.Contains(tree, "Camera/IMG_1.jpg=") || !strings.Contains(tree, "Camera/IMG_1.jpg.xmp=") {
		t.Errorf("tree after put back = %s", tree)
	}
}

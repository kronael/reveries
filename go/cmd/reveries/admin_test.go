package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
)

type adminCall struct {
	method  string
	path    string
	login   string
	peer    string
	form    url.Values
	headers map[string]string
}

func (c adminCall) serve(handler http.Handler) *httptest.ResponseRecorder {
	method := c.method
	if method == "" {
		method = http.MethodGet
	}
	request := httptest.NewRequest(method, c.path, strings.NewReader(c.form.Encode()))
	request.Host = "localhost:3000"
	request.RemoteAddr = c.peer
	if request.RemoteAddr == "" {
		request.RemoteAddr = remote
	}
	if c.form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if c.login != "" {
		request.Header.Set("Authorization", basicHeader(c.login)["Authorization"])
	}
	for name, value := range c.headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func routePaths(routes map[string]http.Handler, unknown string) []string {
	paths := []string{unknown}
	for pattern := range routes {
		paths = append(paths, strings.NewReplacer(
			"{name}", "bob", "{token}", "tok", "{link}", "beach", "{provider}", "google", "{$}", "",
		).Replace(pattern))
	}
	slices.Sort(paths)
	return paths
}

func adminPaths(gallery *Gallery) []string {
	return routePaths(gallery.adminRoutes(), "/admin/nothing")
}

func accountPaths(gallery *Gallery) []string {
	return routePaths(gallery.accountRoutes(), "/auth/nothing")
}

func readBytes(t *testing.T, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAdminRoutesRefuseEveryoneWhoIsNotAnAdmin(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	before := readBytes(t, file)

	for _, path := range adminPaths(gallery) {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			for label, who := range map[string]adminCall{
				"a user without admin": {login: "bob:bobpw"},
				"anonymous":            {peer: loopback},
			} {
				who.method, who.path = method, path
				if method == http.MethodPost {
					who.form = url.Values{"username": {"mallory"}, "admin": {"1"}}
				}
				if got := who.serve(routes).Code; got != http.StatusForbidden {
					t.Errorf("%s %s as %s: status %d, want 403", method, path, label, got)
				}
			}
		}
		wrong := adminCall{path: path, login: "root:wrong"}
		if got := wrong.serve(routes).Code; got != http.StatusUnauthorized {
			t.Errorf("GET %s with a wrong password: status %d, want 401", path, got)
		}
		gallery.guesses.Forget("root", "10.0.0.5")
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a refused request changed the users file")
	}
}

func TestAdminAndAccountFormsRefuseACrossSitePost(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	before := readBytes(t, file)
	form := url.Values{
		"username": {"mallory"}, "all": {"1"}, "admin": {"1"}, "name": {"Mallory"},
		"current": {"rootpw"}, "password": {"x"},
	}

	for _, path := range append(adminPaths(gallery), accountPaths(gallery)...) {
		for label, headers := range map[string]map[string]string{
			"cross-site fetch metadata": {"Sec-Fetch-Site": "cross-site"},
			"foreign origin":            {"Origin": "https://evil.example"},
		} {
			recorder := adminCall{
				method: http.MethodPost, path: path, login: "root:rootpw",
				form: form, headers: headers,
			}.serve(routes)
			if recorder.Code != http.StatusForbidden {
				t.Errorf("POST %s with %s: status %d, want 403", path, label, recorder.Code)
			}
		}
		adminCall{path: path, login: "root:rootpw"}.serve(routes)
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a cross-site post or a GET changed the users file")
	}

	same := adminCall{
		method: http.MethodPost, path: "/admin/users", login: "root:rootpw",
		form: form, headers: map[string]string{"Sec-Fetch-Site": "same-origin"},
	}.serve(routes)
	if same.Code != http.StatusSeeOther || landing(t, "/admin/users", same) != "/admin/users/mallory?added=mallory" {
		t.Errorf("same-origin post: status %d to %q, want 303 to the added user",
			same.Code, same.Header().Get("Location"))
	}
	for _, path := range []string{"/auth/account", "/auth/password"} {
		same := adminCall{
			method: http.MethodPost, path: path, login: "root:rootpw",
			form: form, headers: map[string]string{"Sec-Fetch-Site": "same-origin"},
		}.serve(routes)
		if same.Code != http.StatusSeeOther || same.Header().Get("Location") != "./" {
			t.Errorf("same-origin post to %s: status %d to %q, want 303 to ./",
				path, same.Code, same.Header().Get("Location"))
		}
	}
}

func TestAdminAddsReplacesAndDeletesUsers(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	post := func(path string, form url.Values) *httptest.ResponseRecorder {
		return adminCall{
			method: http.MethodPost, path: path, login: "root:rootpw", form: form,
		}.serve(routes)
	}

	added := post("/admin/users", url.Values{
		"username": {"carol"}, "filter": {"id:403eb372e8"}, "password": {"carolpw"},
	})
	if added.Code != http.StatusSeeOther {
		t.Fatalf("add: status %d: %s", added.Code, added.Body)
	}
	if status, entries := visibleCount(routes, "carol:carolpw"); status != 200 || entries != 1 {
		t.Errorf("carol after the add: status %d, %d entries, want 200 and 1", status, entries)
	}

	replaced := post("/admin/users", url.Values{"username": {"carol"}, "filter": {"id:4fe24e1a25"}})
	if replaced.Code != http.StatusSeeOther {
		t.Fatalf("replace: status %d: %s", replaced.Code, replaced.Body)
	}
	recorder := adminCall{
		path: "/api/database.json", login: "carol:carolpw",
	}.serve(routes)
	if !strings.Contains(recorder.Body.String(), "4fe24e1a25") ||
		strings.Contains(recorder.Body.String(), "403eb372e8") {
		t.Errorf("carol's new filter did not apply, or the empty password reset hers: %.200s",
			recorder.Body)
	}

	post("/admin/users", url.Values{"username": {"carol"}, "all": {"1"}, "password": {"reset"}})
	if status, entries := visibleCount(routes, "carol:reset"); status != 200 || entries != 16 {
		t.Errorf("carol with no filter and a new password: status %d, %d entries, want 200 and 16",
			status, entries)
	}
	if status, _ := visibleCount(routes, "carol:carolpw"); status != 401 {
		t.Errorf("carol's old password: status %d, want 401", status)
	}
	users, err := readUsersFile(file)
	if err != nil || strings.Contains(string(readBytes(t, file)), "reset") {
		t.Errorf("users file %+v, %v: a password was stored in the clear", users, err)
	}

	deleted := post("/admin/users/carol/delete", nil)
	if deleted.Code != http.StatusSeeOther || landing(t, "/admin/users/carol/delete", deleted) != "/admin/?deleted=carol" {
		t.Errorf("delete: status %d to %q", deleted.Code, deleted.Header().Get("Location"))
	}
	if status, _ := visibleCount(routes, "carol:reset"); status != 401 {
		t.Errorf("deleted carol: status %d, want 401", status)
	}
}

func TestAdminRefusesASaveThatBreaksTheUsersAndNamesWhy(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	before := readBytes(t, file)

	for label, test := range map[string]struct {
		path string
		form url.Values
		want string
	}{
		"unservable filter": {
			"/admin/users", url.Values{"username": {"bob"}, "filter": {"tag in (x)"}}, "bob",
		},
		"bad username": {
			"/admin/users", url.Values{"username": {"a b"}, "all": {"1"}}, "a b",
		},
		"markup username": {
			"/admin/users", url.Values{"username": {"<script>x</script>"}, "all": {"1"}}, "&lt;script&gt;",
		},
		"anonymous": {
			"/admin/users", url.Values{"username": {"anonymous"}, "all": {"1"}}, "anonymous",
		},
		"the last admin loses admin": {
			"/admin/users", url.Values{"username": {"root"}, "all": {"1"}}, "The gallery needs an admin",
		},
		"the last admin is deleted": {
			"/admin/users/root/delete", nil, "The gallery needs an admin",
		},
		"no such user": {
			"/admin/users/nobody/delete", nil, "nobody",
		},
	} {
		recorder := adminCall{
			method: http.MethodPost, path: test.path, login: "root:rootpw", form: test.form,
		}.serve(routes)
		body := recorder.Body.String()
		if recorder.Code != http.StatusBadRequest || !strings.Contains(body, test.want) ||
			strings.Contains(body, "<script>x") {
			t.Errorf("%s: status %d, body lacks %q or leaks markup: %.300s",
				label, recorder.Code, test.want, body)
		}
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a refused save changed the users file")
	}
	if status, entries := visibleCount(routes, "bob:bobpw"); status != 200 || entries != 1 {
		t.Errorf("bob after the refused saves: status %d, %d entries", status, entries)
	}
}

func TestAdminCreatesAndRemovesAlbumShareLinks(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+
		"- username: anna\n  filter: tag:wedding\n")
	gallery.config.Server.PublicURL = "https://example.com/reveries/"
	routes := gallery.routes()
	page := getPage(routes, "/admin/users/anna", "root:rootpw")
	if !strings.Contains(page, "Create share link for anna") ||
		strings.Contains(getPage(routes, "/admin/users/root", "root:rootpw"), "Create share link") {
		t.Fatal("share creation is not limited to a filtered non-admin user")
	}

	created := postAs("root:rootpw", "/admin/users/anna/share", nil).serve(routes)
	if created.Code != http.StatusSeeOther || landing(t, "/admin/users/anna/share", created) != "/admin/users/anna?shared=anna" {
		t.Fatalf("create share: status %d to %q, want 303 to anna's row",
			created.Code, created.Header().Get("Location"))
	}
	share := regexp.MustCompile(`(?m)^\s+share: ([A-Z2-7]{26})$`).FindSubmatch(readBytes(t, file))
	if share == nil {
		t.Fatalf("users file lacks a 26-character share token: %s", readBytes(t, file))
	}
	page = getPage(routes, "/admin/users/anna", "root:rootpw")
	link := `value="https://example.com/reveries/auth/share/` + string(share[1]) + `"`
	if !strings.Contains(page, link) || !strings.Contains(page, "Stop share link for anna") ||
		strings.Contains(page, "Create share link for anna") ||
		!strings.Contains(page, "<dd>Share link</dd>") {
		t.Fatal("admin page lacks the share link or shows the wrong sign-in state")
	}

	token := gallery.sessions.start("anna")
	request := adminCall{path: "/api/database.json", headers: sessionHeader(token)}
	if got := request.serve(routes).Code; got != http.StatusOK {
		t.Fatalf("anna's session: status %d, want 200", got)
	}
	cancelled := postAs("root:rootpw", "/admin/users/anna/cancel-share", nil).serve(routes)
	if cancelled.Code != http.StatusSeeOther ||
		landing(t, "/admin/users/anna/cancel-share", cancelled) != "/admin/users/anna?unshared=anna" {
		t.Fatalf("cancel share: status %d to %q", cancelled.Code, cancelled.Header().Get("Location"))
	}
	if strings.Contains(string(readBytes(t, file)), "share:") {
		t.Error("the users file keeps the cancelled share token")
	}
	if got := request.serve(routes).Code; got != http.StatusUnauthorized {
		t.Errorf("anna's revoked session: status %d, want 401", got)
	}
	page = getPage(routes, "/admin/users/anna", "root:rootpw")
	if strings.Contains(page, "/auth/share/") || !strings.Contains(page, "Create share link for anna") {
		t.Error("the admin page keeps the cancelled share link")
	}
}

func TestAdminRefusesAlbumShareLinksWithoutAFilterOrForAnAdmin(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+
		"- username: anna\n- username: empty\n  filter: '  '\n"+
		"- username: boss\n  admin: true\n  filter: tag:wedding\n")
	routes := gallery.routes()
	before := string(readBytes(t, file))
	for _, name := range []string{"root", "boss", "anna", "empty"} {
		if strings.Contains(getPage(routes, "/admin/users/"+name, "root:rootpw"), "Create share link") {
			t.Errorf("the page of %s offers share creation", name)
		}
	}
	for _, name := range []string{"root", "boss", "anna", "empty", "nobody"} {
		path := "/admin/users/" + name + "/share"
		recorder := postAs("root:rootpw", path, nil).serve(routes)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), name) {
			t.Errorf("share for %s: status %d, want 400 naming the user", name, recorder.Code)
		}
		if string(readBytes(t, file)) != before {
			t.Errorf("share for %s changed the users file", name)
		}
	}
}

const (
	familyEntry  = "1111111111111111111111111111111111111111"
	sharedEntry  = "2222222222222222222222222222222222222222"
	clubEntry    = "3333333333333333333333333333333333333333"
	bareEntry    = "4444444444444444444444444444444444444444"
	sourcedUsers = rootUsers +
		"- username: fam\n  password: '{PLAIN}fampw'\n  filter: tag:family\n" +
		"- username: club\n  password: '{PLAIN}clubpw'\n  filter: index = club\n" +
		"- username: holiday\n  password: '{PLAIN}holidaypw'\n  filter: path = \"2024/holiday\"\n"
)

func newSourcedGallery(t *testing.T) *Gallery {
	t.Helper()
	database := filepath.Join(t.TempDir(), "database.db")
	entry := func(id, tags, files string) json.RawMessage {
		return json.RawMessage(`{"id":"` + id + `","type":"image","tags":[` + tags + `],"files":[` + files + `]}`)
	}
	if err := replaceDatabase(database, []json.RawMessage{
		entry(familyEntry, `"family","trip"`, `{"index":"photos","filename":"2024/holiday/a.jpg"}`),
		entry(sharedEntry, `"family"`,
			`{"index":"club","filename":"2024/holiday/b.jpg"},{"index":"photos","filename":"archive/c.jpg"}`),
		entry(clubEntry, `"club"`, `{"index":"club","filename":"events/d.jpg"}`),
		entry(bareEntry, ``, `{"index":"photos","filename":"e.jpg"}`),
	}); err != nil {
		t.Fatal(err)
	}
	web := t.TempDir()
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", web)
	users := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(users, []byte(sourcedUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	config := writeConfig(t,
		"database: {file: "+database+"}\n"+
			"storage: {dir: "+t.TempDir()+"}\n"+
			"events: {file: "+filepath.Join(t.TempDir(), "events.db")+"}\n"+
			"server:\n  auth:\n    usersFile: "+users+"\n    public: {filter: 'tag:club'}\n")
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	return gallery
}

var (
	tableGroup = regexp.MustCompile(`<th scope="colgroup"[^>]*>([^<]*)</th>`)
	tableRow   = regexp.MustCompile(`<th scope="row">([^<]*)</th>((?:<td>\d+</td>)+)`)
	tableHead  = regexp.MustCompile(`<th scope="col">([^<]+)</th>`)
	tableCell  = regexp.MustCompile(`<td>(\d+)</td>`)
	tablePart  = regexp.MustCompile(
		`<th scope="colgroup"[^>]*>[^<]*</th>|<th scope="row">[^<]*</th>(?:<td>\d+</td>)+`,
	)
)

type whoSees struct {
	columns []string
	rows    map[string]map[string][]int
}

func parseTable(t *testing.T, page string) whoSees {
	t.Helper()
	table := whoSees{rows: map[string]map[string][]int{}}
	for _, match := range tableHead.FindAllStringSubmatch(page, -1) {
		table.columns = append(table.columns, html.UnescapeString(match[1]))
	}
	group := ""
	for _, part := range tablePart.FindAllString(page, -1) {
		if match := tableGroup.FindStringSubmatch(part); match != nil {
			group = match[1]
			table.rows[group] = map[string][]int{}
			continue
		}
		match := tableRow.FindStringSubmatch(part)
		counts := []int{}
		for _, cell := range tableCell.FindAllStringSubmatch(match[2], -1) {
			count, _ := strconv.Atoi(cell[1])
			counts = append(counts, count)
		}
		table.rows[group][html.UnescapeString(match[1])] = counts
	}
	return table
}

func TestAdminTableCountsWhatEachUserSees(t *testing.T) {
	gallery := newSourcedGallery(t)
	routes := gallery.routes()
	page := adminCall{path: "/admin/access", login: "root:rootpw"}.serve(routes)
	if page.Code != http.StatusOK {
		t.Fatalf("status %d: %s", page.Code, page.Body)
	}
	table := parseTable(t, page.Body.String())
	wantColumns := []string{"root", "fam", "club", "holiday", "guest"}
	if !slices.Equal(table.columns, wantColumns) {
		t.Fatalf("columns %v, want %v", table.columns, wantColumns)
	}

	logins := []string{"root:rootpw", "fam:fampw", "club:clubpw", "holiday:holidaypw", ""}
	for column, login := range logins {
		who := adminCall{login: login, peer: loopback}
		var suggested struct {
			Tags, Directories []struct {
				Name, Path string
				Count      int
			}
		}
		who.path = "/api/suggest.json?limit=1000"
		recorder := who.serve(routes)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: suggest status %d", table.columns[column], recorder.Code)
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &suggested); err != nil {
			t.Fatal(err)
		}
		tags, directories := map[string]int{}, map[string]int{}
		for _, row := range suggested.Tags {
			tags[row.Name] = row.Count
		}
		for _, row := range suggested.Directories {
			directories[row.Path] = row.Count
		}
		for group, want := range map[string]map[string]int{"Tags": tags, "Folders": directories} {
			got := map[string]int{}
			for label, counts := range table.rows[group] {
				if counts[column] > 0 {
					got[label] = counts[column]
				}
			}
			if !mapsEqual(got, want) {
				t.Errorf("%s, %s: table %v, suggestions %v", table.columns[column], group, got, want)
			}
		}
		sources := map[string]int{}
		for label, counts := range table.rows["Sources"] {
			who.path = "/api/search.json?q=" + url.QueryEscape("index:"+label)
			var searched struct{ Total int }
			if err := json.Unmarshal(who.serve(routes).Body.Bytes(), &searched); err != nil {
				t.Fatal(err)
			}
			if counts[column] != searched.Total {
				t.Errorf("%s, source %s: table %d, search %d",
					table.columns[column], label, counts[column], searched.Total)
			}
			sources[label] = counts[column]
		}
		if len(sources) != 2 {
			t.Errorf("sources %v, want photos and club", sources)
		}
	}
	for label, want := range map[string][]int{
		"family": {2, 2, 1, 2, 0}, "club": {1, 0, 1, 0, 1}, "2024/holiday": {2, 2, 1, 2, 0},
	} {
		got := table.rows["Tags"][label]
		if got == nil {
			got = table.rows["Folders"][label]
		}
		if !slices.Equal(got, want) {
			t.Errorf("row %s: %v, want %v", label, got, want)
		}
	}
}

func mapsEqual(left, right map[string]int) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

var fixedWidth = regexp.MustCompile(`(?:^|[\s{;])(?:min-)?width:\s*(\d+)px`)

func TestAdminPageFitsAPhoneWithoutPageScroll(t *testing.T) {
	gallery := newSourcedGallery(t)
	page := adminCall{path: "/admin/access", login: "root:rootpw"}.serve(gallery.routes())
	body := page.Body.String()

	if !strings.Contains(body, `<meta name="viewport" content="width=device-width, initial-scale=1">`) {
		t.Error("no viewport meta")
	}
	style := body[strings.Index(body, "<style>"):strings.Index(body, "</style>")]
	for _, rule := range []string{
		"main { max-width: 720px; margin: 0 auto; padding: clamp(28px, 6vh, 64px) 20px; }",
		".scroll { overflow-x: auto;",
		"* { box-sizing: border-box; }",
		"input:not([type=\"checkbox\"]) { display: block; width: 100%;",
	} {
		if !strings.Contains(style, rule) {
			t.Errorf("the page CSS lacks %q", rule)
		}
	}
	for _, match := range fixedWidth.FindAllStringSubmatch(style, -1) {
		if width, _ := strconv.Atoi(match[1]); width > 390-40 {
			t.Errorf("a fixed width of %dpx does not fit a 390px phone with 20px gutters", width)
		}
	}
	if !strings.Contains(body, `<div class="scroll" role="region" aria-labelledby="access-label" tabindex="0">`+"\n<table>") {
		t.Error("the who-sees-what table is not inside the scrolling wrapper")
	}
	list := getPage(gallery.routes(), "/admin/", "root:rootpw")
	if users := strings.Count(list, `<a class="row" id="user-`); users != 4 {
		t.Errorf("%d user rows, want 4", users)
	}
}

func landing(t *testing.T, requestPath string, response *httptest.ResponseRecorder) string {
	t.Helper()
	page, err := url.Parse(requestPath)
	if err != nil {
		t.Fatal(err)
	}
	target, err := page.Parse(response.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return target.String()
}

func currentPages(t *testing.T, requestPath, body string) []string {
	t.Helper()
	page, err := url.Parse(requestPath)
	if err != nil {
		t.Fatal(err)
	}
	var pages []string
	for _, match := range regexp.MustCompile(`href="([^"]*)" aria-current="page"`).FindAllStringSubmatch(body, -1) {
		target, err := page.Parse(match[1])
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, target.Path)
	}
	return pages
}

func formActions(t *testing.T, requestPath, body string) []string {
	t.Helper()
	page, err := url.Parse("http://localhost:3000" + requestPath)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, match := range regexp.MustCompile(`action="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		target, err := page.Parse(match[1])
		if err != nil {
			t.Fatal(err)
		}
		actions = append(actions, target.Path)
	}
	return actions
}

func TestAnAdminErrorPageKeepsItsFormsPointingAtTheAdminRoutes(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	for path, page := range map[string]string{
		"/admin/users/root/delete":         "/admin/users/root",
		"/admin/invites":                   "/admin/create-invite",
		"/admin/users/nobody/share":        "/admin/",
		"/admin/users/nobody/cancel-share": "/admin/",
		"/admin/users/bob/unlink/google":   "/admin/users/bob",
	} {
		want := formActions(t, page, getPage(routes, page, "root:rootpw"))
		recorder := adminCall{
			method: http.MethodPost, path: path, login: "root:rootpw", form: url.Values{},
		}.serve(routes)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("POST %s: status %d, want 400", path, recorder.Code)
		}
		if got := formActions(t, path, recorder.Body.String()); !slices.Equal(got, want) {
			t.Errorf("POST %s: form actions resolve to %v, want %v", path, got, want)
		}
	}
}

func TestAdminShareLinkWithoutPublicUrlUsesThePagesOwnAddress(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+"- username: anna\n  filter: tag:wedding\n")
	routes := gallery.routes()
	postAs("root:rootpw", "/admin/users/anna/share", nil).serve(routes)
	share := regexp.MustCompile(`(?m)^\s+share: ([A-Z2-7]{26})$`).FindSubmatch(readBytes(t, file))
	if share == nil {
		t.Fatal("users file lacks a share token")
	}
	page := getPage(routes, "/admin/users/anna", "root:rootpw")
	if want := `value="http://localhost:3000/auth/share/` + string(share[1]) + `"`; !strings.Contains(page, want) {
		t.Errorf("share field lacks %s", want)
	}
}

func TestAdminNamesTheUserAddedAndDeleted(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()

	added := postAs("root:rootpw", "/admin/users", url.Values{
		"username": {"carol"}, "filter": {"id:e268dbb03b"}, "password": {"pw"},
	}).serve(routes)
	if got := landing(t, "/admin/users", added); got != "/admin/users/carol?added=carol" {
		t.Fatalf("add redirects to %q", got)
	}
	saved := postAs("root:rootpw", "/admin/users", url.Values{"username": {"bob"}, "filter": {"id:0"}}).serve(routes)
	if got := landing(t, "/admin/users", saved); got != "/admin/users/bob?saved=bob" {
		t.Fatalf("save redirects to %q", got)
	}
	page := getPage(routes, "/admin/users/carol?added=carol", "root:rootpw")
	if !strings.Contains(page, "User added. This user sees 1 photo.") || !strings.Contains(page, "<h1>carol</h1>") {
		t.Errorf("the page lacks the added notice or the user's name: %.600s", page)
	}
	for query, want := range map[string]string{
		"saved=carol":    "Saved. This user sees 1 photo.",
		"unshared=carol": "Share link stopped. This user sees 1 photo.",
	} {
		if !strings.Contains(getPage(routes, "/admin/users/carol?"+query, "root:rootpw"), want) {
			t.Errorf("?%s lacks %q", query, want)
		}
	}
	if !strings.Contains(getPage(routes, "/admin/", "root:rootpw"), "Can see </span>1 photo") {
		t.Error("the count is not labelled as current access")
	}
	if strings.Contains(getPage(routes, "/admin/?added=nobody", "root:rootpw"), "nobody added") {
		t.Error("the page names a user that does not exist")
	}

	deleted := postAs("root:rootpw", "/admin/users/carol/delete", nil).serve(routes)
	if got := landing(t, "/admin/users/carol/delete", deleted); got != "/admin/?deleted=carol" {
		t.Fatalf("delete redirects to %q", got)
	}
	page = getPage(routes, "/admin/?deleted=carol", "root:rootpw")
	if !strings.Contains(page, "Deleted carol.") ||
		!strings.Contains(getPage(routes, "/admin/users/bob", "root:rootpw"), "Yes, delete bob") {
		t.Errorf("the pages lack the deleted notice or the delete confirmation: %.600s", page)
	}
}

func TestAdminFilterFieldsRequireExplicitAllPhotosOrFilter(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers)
	routes := rig.routes
	before := string(readBytes(t, rig.file))

	for _, path := range []string{"/admin/users/bob", "/admin/create-user"} {
		page := getPage(routes, path, "root:rootpw")
		if !strings.Contains(page, "Photos this user can see") ||
			!strings.Contains(page, `name="all" value="1">All photos`) ||
			!strings.Contains(page, "Tick All photos, or type a search such as <code>path:20240518_our-trip</code>") {
			t.Errorf("the filter field of %s lacks its All photos box, label or help line", path)
		}
	}
	rootPage := getPage(routes, "/admin/users/root", "root:rootpw")
	if !strings.Contains(rootPage, `name="all" value="1" checked>All photos`) {
		t.Errorf("existing user without a filter must have All photos checked: %.600s", rootPage)
	}
	invitePage := getPage(routes, "/admin/create-invite", "root:rootpw")
	if !strings.Contains(invitePage, `name="all" value="1">All photos`) ||
		strings.Contains(invitePage, `placeholder="All photos"`) {
		t.Errorf("create-invite form must show an unticked All photos box without empty placeholder: %.600s", invitePage)
	}

	for label, req := range map[string]struct {
		path string
		form url.Values
		want string
	}{
		"create-user empty": {
			"/admin/users", url.Values{"new": {"1"}, "username": {"carol"}},
			"Tick All photos or enter a photo filter.",
		},
		"create-user both": {
			"/admin/users", url.Values{"new": {"1"}, "username": {"carol"}, "all": {"1"}, "filter": {"path:20240518_our-trip"}},
			"Either tick All photos or enter a photo filter, not both.",
		},
		"edit user empty": {
			"/admin/users", url.Values{"username": {"bob"}},
			"Tick All photos or enter a photo filter.",
		},
		"edit user both": {
			"/admin/users", url.Values{"username": {"bob"}, "all": {"1"}, "filter": {"tag:wedding"}},
			"Either tick All photos or enter a photo filter, not both.",
		},
		"create-invite empty": {
			"/admin/invites", url.Values{"days": {"7"}, "maxUses": {"1"}},
			"Tick All photos or enter a photo filter.",
		},
		"create-invite both": {
			"/admin/invites", url.Values{"days": {"7"}, "maxUses": {"1"}, "all": {"1"}, "filter": {"path:20240518_our-trip"}},
			"Either tick All photos or enter a photo filter, not both.",
		},
	} {
		rec := postAs("root:rootpw", req.path, req.form).serve(routes)
		body := rec.Body.String()
		if rec.Code != http.StatusBadRequest || !strings.Contains(body, req.want) {
			t.Errorf("%s: status %d, want 400 with %q; body: %.400s", label, rec.Code, req.want, body)
		}
		if req.form.Get("all") != "" && !strings.Contains(body, `name="all" value="1" checked`) {
			t.Errorf("%s: refused form did not keep All photos checked", label)
		}
		if f := req.form.Get("filter"); f != "" && !strings.Contains(body, `value="`+f+`"`) {
			t.Errorf("%s: refused form did not keep filter %q", label, f)
		}
	}
	if string(readBytes(t, rig.file)) != before {
		t.Fatal("refused forms changed the users file")
	}

	// Ticking All photos creates an all-photos invite with nil Filter in the users file.
	okInvite := postAs("root:rootpw", "/admin/invites", url.Values{"days": {"7"}, "maxUses": {"1"}, "all": {"1"}}).serve(routes)
	if okInvite.Code != http.StatusSeeOther || len(rig.gallery.access().invites) != 1 || rig.gallery.access().invites[0].Filter != nil {
		t.Fatalf("all-photos invite: status %d, invites %+v", okInvite.Code, rig.gallery.access().invites)
	}
}

func TestAdminDenialIsAPageWithALinkBackToTheGallery(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	denied := adminCall{path: "/admin/", login: "bob:bobpw"}.serve(gallery.routes())
	body := denied.Body.String()
	if denied.Code != http.StatusForbidden ||
		!strings.HasPrefix(denied.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(body, "Only an admin may open this page") ||
		!strings.Contains(body, `<a class="button primary" href="/">Back to gallery</a>`) {
		t.Errorf("status %d: %.400s", denied.Code, body)
	}
}

func TestAdminAddRefusesAnExistingUsernameAndChangesNothing(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	before := readBytes(t, file)

	refused := postAs("root:rootpw", "/admin/users", url.Values{
		"new": {"1"}, "username": {"bob"}, "filter": {"id:0"},
	}).serve(routes)
	if refused.Code != http.StatusBadRequest ||
		!strings.Contains(refused.Body.String(), "There is a user bob already. Change them on their own page.") ||
		!strings.Contains(refused.Body.String(), `name="filter" value="id:0"`) {
		t.Errorf("duplicate add: status %d: %.300s", refused.Code, refused.Body)
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a refused add changed the users file")
	}
	if status, entries := visibleCount(routes, "bob:bobpw"); status != 200 || entries != 1 {
		t.Errorf("bob after the refused add: status %d, %d entries", status, entries)
	}
}

func TestAdminShowsTheResultOnTheAffectedPageAndExplainsShareLinks(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers+"- username: anna\n  filter: tag:wedding\n")
	page := getPage(gallery.routes(), "/admin/users/bob?saved=bob", "root:rootpw")
	if !strings.Contains(page, `<p role="status">Saved. This user sees 1 photo.</p>`) ||
		strings.Count(page, `role="status"`) != 1 {
		t.Errorf("the result is not alone on bob's page: %.500s", page)
	}
	if !strings.Contains(getPage(gallery.routes(), "/admin/users/anna", "root:rootpw"), "Anyone with the link can look at the photos of this user without an account.") {
		t.Error("Create share link has no line on who gets access")
	}
}

func TestAdminTableKeepsItsRowNamesWhileScrolling(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers)
	page := getPage(gallery.routes(), "/admin/", "root:rootpw")
	if !strings.Contains(page, "th:first-child, td:first-child { text-align: left; position: sticky; left: 0;") {
		t.Error("the row-name column is not sticky")
	}
}

func TestAccessTextSaysPhotosUnlessAllAreVideos(t *testing.T) {
	entry := func(kind string) *query.Entry { return &query.Entry{Fields: map[string]any{"type": kind}} }
	images, clip := entry("image"), entry("video")
	generation := &galleryGeneration{metadata: map[*query.Entry]*entryMetadata{
		images: {item: searchItem{Type: "image"}}, clip: {item: searchItem{Type: "video"}},
	}}
	for _, test := range []struct {
		entries []*query.Entry
		want    string
	}{
		{nil, "0 photos"}, {[]*query.Entry{images}, "1 photo"}, {[]*query.Entry{clip}, "1 video"},
		{[]*query.Entry{clip, clip}, "2 videos"}, {[]*query.Entry{images, clip}, "2 photos"},
	} {
		if got := accessText(generation, test.entries); got != test.want {
			t.Errorf("accessText = %q, want %q", got, test.want)
		}
	}
}

func TestAdminNoticesContradictedByTheCurrentUsersAreNotShown(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	for _, query := range []string{"deleted=bob", "shared=bob", "unshared=nobody"} {
		if page := getPage(routes, "/admin/?"+query, "root:rootpw"); strings.Contains(page, `role="status"`) {
			t.Errorf("?%s shows a notice the users contradict", query)
		}
	}
	if !strings.Contains(getPage(routes, "/admin/?deleted=carol", "root:rootpw"), "Deleted carol.") {
		t.Error("a deletion of an absent user is not shown")
	}
	if !strings.Contains(getPage(routes, "/admin/?unshared=bob", "root:rootpw"), "Share link stopped.") {
		t.Error("a removed share link is not shown")
	}
}

func TestAdminShareLinkKeepsTheServerPrefix(t *testing.T) {
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(rootUsers+"- username: anna\n  filter: tag:wedding\n  share: TOKEN\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery := newGallery(t, "server:\n  prefix: /reveries\n  auth:\n    usersFile: "+file+
		"\n    public: {filter: 'id:0 and not id:0'}\n")
	page := getPage(gallery.routes(), "/reveries/admin/users/anna", "root:rootpw")
	if !strings.Contains(page, `value="http://localhost:3000/reveries/auth/share/TOKEN"`) {
		t.Errorf("the share link drops the prefix: %.800s", page)
	}
	if !strings.Contains(getPage(gallery.routes(), "/reveries/admin/users/anna?shared=anna", "root:rootpw"), "Share link created.") {
		t.Error("a created share link is not shown")
	}
}

func TestAdminManagesGalleryInvites(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers)
	before := string(readBytes(t, rig.file))
	create := url.Values{"days": {"7"}, "maxUses": {"2"}, "admin": {"1"},
		"filter": {"id:e268dbb03b"}}
	for _, test := range []struct {
		login  string
		name   string
		value  string
		status int
	}{
		{"bob:bobpw", "maxUses", "2", http.StatusForbidden},
		{"root:rootpw", "maxUses", "0", http.StatusBadRequest},
		{"root:rootpw", "days", "0", http.StatusBadRequest},
		{"root:rootpw", "filter", "unserved:tag", http.StatusBadRequest},
	} {
		form := url.Values{"days": {"7"}, "maxUses": {"2"}, "filter": {"id:e268dbb03b"}}
		form.Set(test.name, test.value)
		response := postAs(test.login, "/admin/invites", form).serve(rig.routes)
		if response.Code != test.status || string(readBytes(t, rig.file)) != before {
			t.Errorf("%s=%q as %s: got %d, want %d and intact file", test.name, test.value, test.login, response.Code, test.status)
		}
	}
	crossSite := postAs("root:rootpw", "/admin/invites", create)
	crossSite.headers = map[string]string{"Origin": "https://elsewhere.example", "Sec-Fetch-Site": "cross-site"}
	if response := crossSite.serve(rig.routes); response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin create: got %d", response.Code)
	}
	response := postAs("root:rootpw", "/admin/invites", create).serve(rig.routes)
	snapshot := rig.gallery.access()
	if response.Code != http.StatusSeeOther || len(snapshot.users) != 2 || len(snapshot.invites) != 1 ||
		landing(t, "/admin/invites", response) != "/admin/invites/"+snapshot.invites[0].Token {
		t.Fatalf("create: got %d, %d users and %d invites", response.Code, len(snapshot.users), len(snapshot.invites))
	}
	invite := snapshot.invites[0]
	if !invite.Admin || invite.MaxUses != 2 || invite.Used != 0 ||
		invite.Filter == nil || *invite.Filter != "id:e268dbb03b" {
		t.Fatalf("unexpected grant: %+v", invite)
	}
	page := adminCall{login: "root:rootpw", path: "/admin/invites/" + invite.Token}.serve(rig.routes)
	if !strings.Contains(page.Body.String(), "https://h/reveries/join/"+invite.Token) ||
		page.Header().Get("Referrer-Policy") != "no-referrer" || page.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("Admin must show the prefix-safe invite link with private response headers")
	}
	revoke := "/admin/invites/" + invite.Token + "/revoke"
	if response := postAs("bob:bobpw", revoke, nil).serve(rig.routes); response.Code != http.StatusForbidden {
		t.Fatalf("member revoke: got %d", response.Code)
	}
	crossSite.path, crossSite.form = revoke, nil
	if response := crossSite.serve(rig.routes); response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin revoke: got %d", response.Code)
	}
	for range 2 {
		response := postAs("root:rootpw", revoke, nil).serve(rig.routes)
		if response.Code != http.StatusSeeOther || landing(t, revoke, response) != "/admin/invites" ||
			len(rig.gallery.access().invites) != 0 {
			t.Fatalf("revoke: got %d", response.Code)
		}
	}
}

func TestAdminNamesAnInviteLink(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers)
	create := func(name string) *httptest.ResponseRecorder {
		form := url.Values{"days": {"7"}, "maxUses": {"1"}, "all": {"1"}, "name": {name}}
		return postAs("root:rootpw", "/admin/invites", form).serve(rig.routes)
	}
	if response := create("summer-2026"); response.Code != http.StatusSeeOther {
		t.Fatalf("create: got %d", response.Code)
	}
	name := rig.gallery.access().invites[0].Token
	if !regexp.MustCompile(`^summer-2026-[a-z2-7]{8}$`).MatchString(name) {
		t.Fatalf("invite name = %q", name)
	}
	page := getPage(rig.routes, "/admin/invites/"+name, "root:rootpw")
	if !strings.Contains(page, `>https://h/reveries/join/`+name+`</textarea>`) {
		t.Fatalf("Admin does not show the named link: %.1200s", page)
	}
	join := adminCall{path: "/join/" + name}.serve(rig.routes)
	if join.Code != http.StatusSeeOther ||
		landing(t, "/join/"+name, join) != "/auth/sign-in?invite="+name ||
		join.Header().Get("Referrer-Policy") != "no-referrer" || join.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("join: got %d to %q", join.Code, join.Header().Get("Location"))
	}
	before := string(readBytes(t, rig.file))
	for _, name := range []string{"Summer 2026", "-summer", "a/b"} {
		if response := create(name); response.Code != http.StatusBadRequest ||
			string(readBytes(t, rig.file)) != before {
			t.Errorf("create %q: got %d, want 400 and an intact file", name, response.Code)
		}
	}
	if response := create(""); response.Code != http.StatusSeeOther {
		t.Fatalf("create without a name: got %d", response.Code)
	}
	if name := rig.gallery.access().invites[1].Token; !regexp.MustCompile(`^[a-z2-7]{16}$`).MatchString(name) {
		t.Errorf("name of an invite without one = %q, want 16 random characters", name)
	}
}

func TestAdminEmailsAnInvite(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers, "summer-2026",
		time.Date(2049, 1, 2, 15, 4, 0, 0, time.UTC), 1))
	page := html.UnescapeString(getPage(rig.routes, "/admin/invites/summer-2026", "root:rootpw"))
	if !strings.Contains(page, "<dd>2 January 2049, 15:04 UTC</dd>") {
		t.Error("the invite page writes its end another way than the message")
	}
	_, rest, _ := strings.Cut(page, `href="mailto:`)
	href, _, _ := strings.Cut(rest, `"`)
	if strings.Contains(href, "+") {
		t.Errorf("a mail app shows + for a space: %q", href)
	}
	message, err := url.ParseQuery(strings.TrimPrefix(href, "?"))
	if err != nil {
		t.Fatal(err)
	}
	if message.Get("subject") != "Join Reveries" {
		t.Errorf("subject = %q", message.Get("subject"))
	}
	for _, want := range []string{
		"\r\nhttps://h/reveries/join/summer-2026\r\n",
		"sign in with Google or Facebook", "2 January 2049, 15:04 UTC",
	} {
		if !strings.Contains(message.Get("body"), want) {
			t.Errorf("the message lacks %q: %q", want, message.Get("body"))
		}
	}
	if !strings.Contains(page, "0 of 1 used") {
		t.Error("the invite page does not count its uses")
	}
}

func TestAdminConsolePagesMarkTheirSection(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 2))
	for path, want := range map[string]struct{ heading, section string }{
		"/admin/":              {"Users <small>(2)</small>", ""},
		"/admin/users/bob":     {"bob", ""},
		"/admin/create-user":   {"Create user", ""},
		"/admin/invites":       {"Invites <small>(1)</small>", "invites"},
		"/admin/invites/tok":   {"tok", "invites"},
		"/admin/create-invite": {"Create invite", "invites"},
		"/admin/links":         {"Links", "links"},
		"/admin/access":        {"Who sees what", "access"},
	} {
		page := adminCall{path: path, login: "root:rootpw"}.serve(rig.routes)
		body := page.Body.String()
		if page.Code != http.StatusOK || !strings.Contains(body, "<h1>"+want.heading+"</h1>") ||
			!slices.Contains(currentPages(t, path, body), "/admin/"+want.section) ||
			strings.Count(body, `aria-current="page"`) != 1 {
			t.Errorf("%s: status %d, want %q in section %q", path, page.Code, want.heading, want.section)
		}
	}
	for _, path := range []string{"/admin/users/nobody", "/admin/invites/nothing", "/admin/links/nothing"} {
		page := adminCall{path: path, login: "root:rootpw"}.serve(rig.routes)
		if page.Code != http.StatusNotFound || !strings.Contains(page.Body.String(), `role="alert"`) {
			t.Errorf("%s: status %d, want 404 with a message", path, page.Code)
		}
	}
}

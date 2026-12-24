package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestFollowAddsAndRemovesOneUser(t *testing.T) {
	const alice = "- username: alice\n  password: '{PLAIN}pa'\n  name: Alice\n"
	const share = "- username: share\n  share: token\n  filter: year:2024\n"
	gallery, file := newUsersGallery(t, rootUsers+alice+share+bobUsers+
		"  follows: [deleted]\n")
	routes := gallery.routes()
	before, err := readUsersFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, show := range []string{"1", "1", "", ""} {
		response := postAs("bob:bobpw", "/auth/follow",
			url.Values{"user": {"alice"}, "show": {show}}).serve(routes)
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
			t.Fatalf("follow show=%q = %d %s", show, response.Code, response.Body)
		}
		after, err := readUsersFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for index, user := range after.Users {
			if user.Username != "bob" {
				if !reflect.DeepEqual(user, before.Users[index]) {
					t.Errorf("follow changed %s: %+v", user.Username, user)
				}
				continue
			}
			want := []string{"deleted"}
			if show != "" {
				want = append(want, "alice")
			}
			if !slices.Equal(user.Follows, want) {
				t.Errorf("follows = %v, want %v", user.Follows, want)
			}
			user.Follows = before.Users[index].Follows
			if !reflect.DeepEqual(user, before.Users[index]) {
				t.Errorf("follow changed bob's other fields: %+v", user)
			}
		}
		if !reflect.DeepEqual(gallery.access().users, after.Users) {
			t.Error("follow did not update the active users")
		}
	}
	unchanged := string(readBytes(t, file))
	for _, name := range []string{"share", "bob", "nobody", ""} {
		response := postAs("bob:bobpw", "/auth/follow",
			url.Values{"user": {name}, "show": {"1"}}).serve(routes)
		if response.Code != http.StatusBadRequest || string(readBytes(t, file)) != unchanged {
			t.Errorf("follow %q = %d; want 400 and the file unchanged", name, response.Code)
		}
	}
	response := adminCall{method: http.MethodPost, path: "/auth/follow",
		peer: loopback, form: url.Values{"user": {"alice"}, "show": {"1"}}}.serve(routes)
	if response.Code != http.StatusForbidden || string(readBytes(t, file)) != unchanged {
		t.Errorf("anonymous follow = %d; want 403 and the file unchanged", response.Code)
	}
}

type accountEntry struct {
	ID       string   `json:"id"`
	Previews []string `json:"previews"`
}

func entriesOf(t *testing.T, routes http.Handler, login string) []accountEntry {
	t.Helper()
	recorder := adminCall{path: "/api/database.json", login: login}.serve(routes)
	var body struct{ Data []accountEntry }
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("database as %s: %v: %.200s", login, err, recorder.Body)
	}
	return body.Data
}

func picturePair(t *testing.T, routes http.Handler) (bobs, others accountEntry) {
	t.Helper()
	bobs = entriesOf(t, routes, "bob:bobpw")[0]
	for _, entry := range entriesOf(t, routes, "root:rootpw") {
		if entry.ID != bobs.ID {
			return bobs, entry
		}
	}
	t.Fatal("the fixture has one entry")
	return bobs, others
}

func previewOf(t *testing.T, entry accountEntry) string {
	t.Helper()
	for _, preview := range entry.Previews {
		if strings.HasSuffix(preview, pictureSuffix) {
			return preview
		}
	}
	t.Fatalf("entry %s has no 128 px preview: %v", entry.ID, entry.Previews)
	return ""
}

type pageUser struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Picture  string `json:"picture"`
}

func stateUser(t *testing.T, routes http.Handler, login string) *pageUser {
	t.Helper()
	page := adminCall{path: "/", login: login, peer: loopback}.serve(routes)
	_, state, found := strings.Cut(page.Body.String(), `<script id="gallery" type="application/json">`)
	if !found {
		t.Fatalf("no page state: status %d: %.300s", page.Code, page.Body)
	}
	var decoded struct{ User *pageUser }
	if err := json.NewDecoder(strings.NewReader(state)).Decode(&decoded); err != nil {
		t.Fatalf("page state is not JSON: %v", err)
	}
	return decoded.User
}

func getPage(routes http.Handler, path, login string) string {
	return adminCall{path: path, login: login}.serve(routes).Body.String()
}

func postAs(login, path string, form url.Values) adminCall {
	return adminCall{method: http.MethodPost, path: path, login: login, form: form}
}

func TestAccountPasswordChangeNeedsTheCurrentOneAndHoldsAtOnce(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	before := readBytes(t, file)

	for label, form := range map[string]url.Values{
		"a wrong current password": {"current": {"wrong"}, "password": {"new"}},
		"no current password":      {"password": {"new"}},
	} {
		recorder := postAs("bob:bobpw", "/auth/password", form).serve(routes)
		if recorder.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", label, recorder.Code)
		}
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a refused password change changed the users file")
	}
	empty := postAs("bob:bobpw", "/auth/password",
		url.Values{"current": {"bobpw"}}).serve(routes)
	if empty.Code != http.StatusBadRequest || string(readBytes(t, file)) != string(before) {
		t.Errorf("an empty new password: status %d, want 400 and the file unchanged", empty.Code)
	}

	changed := postAs("bob:bobpw", "/auth/password",
		url.Values{"current": {"bobpw"}, "password": {"new:pw"}}).serve(routes)
	if changed.Code != http.StatusSeeOther || changed.Header().Get("Location") != "./" {
		t.Fatalf("change: status %d to %q", changed.Code, changed.Header().Get("Location"))
	}
	if status, _ := visibleCount(routes, "bob:bobpw"); status != http.StatusUnauthorized {
		t.Errorf("the old password: status %d, want 401", status)
	}
	if status, entries := visibleCount(routes, "bob:new:pw"); status != http.StatusOK || entries != 1 {
		t.Errorf("the new password: status %d, %d entries, want 200 and 1", status, entries)
	}
	if strings.Contains(string(readBytes(t, file)), "new:pw") {
		t.Error("the new password is stored in the clear")
	}
}

func TestAccountPageNamesWhoIsSignedInAndOffersAdminToAdmins(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()

	bob := getPage(routes, "/auth/", "bob:bobpw")
	root := getPage(routes, "/auth/", "root:rootpw")
	if !strings.Contains(bob, "bob") || strings.Contains(bob, "../admin/") {
		t.Errorf("bob's page: %.600s", bob)
	}
	if !strings.Contains(root, "../admin/") || !strings.Contains(root, "Current password") {
		t.Errorf("root's page: %.600s", root)
	}
	redirected := adminCall{path: "/auth", login: "bob:bobpw"}.serve(routes)
	if redirected.Header().Get("Location") != "auth/" {
		t.Errorf("/auth redirects to %q, want auth/", redirected.Header().Get("Location"))
	}
}

func TestAccountRoutesRefuseARequestWithoutAUser(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	before := readBytes(t, file)

	for _, path := range accountPaths(gallery) {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			call := adminCall{method: method, path: path, peer: loopback}
			if method == http.MethodPost {
				call.form = url.Values{"name": {"x"}, "password": {"x"}}
			}
			if got := call.serve(routes).Code; got != http.StatusForbidden {
				t.Errorf("anonymous %s %s: status %d, want 403", method, path, got)
			}
		}
		wrong := adminCall{path: path, login: "bob:wrong"}.serve(routes)
		if wrong.Code != http.StatusUnauthorized {
			t.Errorf("GET %s with a wrong password: status %d, want 401", path, wrong.Code)
		}
		gallery.guesses.Forget("bob", "10.0.0.5")
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a refused request changed the users file")
	}
}

func TestAccountPicturePickerOnlyShowsEligiblePhotos(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	own, other := picturePair(t, routes)
	picker := getPage(routes, "/auth/?pick=1&offset=0", "bob:bobpw")
	if !strings.Contains(picker, previewOf(t, own)) || strings.Contains(picker, previewOf(t, other)) {
		t.Fatal("the picker must show only the visible photo")
	}
	before := readBytes(t, file)

	refused := postAs("bob:bobpw", "/auth/account",
		url.Values{"name": {"Bob"}, "picture": {other.ID}}).serve(routes)
	if refused.Code != http.StatusBadRequest || string(readBytes(t, file)) != string(before) {
		t.Errorf("a hidden photo: status %d, want 400 and the file unchanged", refused.Code)
	}
	if !strings.Contains(refused.Body.String(), `href="/auth/?pick=1&amp;offset=0"`) {
		t.Fatalf("failed save has no link to the picker: %s", refused.Body)
	}

	unknown := postAs("bob:bobpw", "/auth/account",
		url.Values{"picture": {strings.Repeat("c", 40)}}).serve(routes)
	if unknown.Code != http.StatusBadRequest {
		t.Errorf("an id that names no photo: status %d, want 400", unknown.Code)
	}

	hidden := getPage(routes, "/auth/?picture="+other.ID, "bob:bobpw")
	if strings.Contains(hidden, `alt="Your picture"`) || strings.Contains(hidden, other.ID) {
		t.Errorf("the form is prefilled with a photo bob cannot see: %.600s", hidden)
	}
	prefilled := getPage(routes, "/auth/?picture="+own.ID, "bob:bobpw")
	if !strings.Contains(prefilled, `value="`+own.ID+`"`) ||
		!strings.Contains(prefilled, `src="../files/`+previewOf(t, own)+`"`) {
		t.Errorf("the visible photo is not prefilled: %.800s", prefilled)
	}

	saved := postAs("bob:bobpw", "/auth/account",
		url.Values{"name": {"Bob"}, "picture": {own.ID}}).serve(routes)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("save: status %d: %s", saved.Code, saved.Body)
	}
	user := stateUser(t, routes, "bob:bobpw")
	if user == nil || user.Username != "bob" || user.Name != "Bob" || user.Picture != previewOf(t, own) {
		t.Errorf("page state user = %+v, want bob, Bob and %s", user, previewOf(t, own))
	}
	page := getPage(routes, "/auth/", "bob:bobpw")
	if !strings.Contains(page, `alt="Your picture"`) {
		t.Errorf("the saved picture is not on the page: %.600s", page)
	}

	renamed := postAs("bob:bobpw", "/auth/account", url.Values{"name": {"Bobby"}}).serve(routes)
	user = stateUser(t, routes, "bob:bobpw")
	if renamed.Code != http.StatusSeeOther || user.Name != "Bobby" || user.Picture != previewOf(t, own) {
		t.Fatalf("name-only save: %d, user %+v", renamed.Code, user)
	}

	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		users[userIndex(users, "bob")].Filter = text("id:" + other.ID[:10])
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	user = stateUser(t, routes, "bob:bobpw")
	if user == nil || user.Name != "Bobby" || user.Picture != "" {
		t.Errorf("page state user after the filter hides the photo = %+v, want no picture", user)
	}
	page = getPage(routes, "/auth/", "bob:bobpw")
	if strings.Contains(page, `alt="Your picture"`) {
		t.Errorf("a hidden photo is still on the page: %.600s", page)
	}
}

func TestAccountPageStateIsAbsentWithoutAUser(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	if user := stateUser(t, routes, ""); user != nil {
		t.Errorf("anonymous page state user = %+v, want none", user)
	}
	if user := stateUser(t, newRoutes(t, ""), ""); user != nil {
		t.Errorf("page state user of an open gallery = %+v, want none", user)
	}
}

func TestAccountNameWithMarkupIsEscapedEverywhere(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	name := `<script>alert(1)</script>`

	saved := postAs("bob:bobpw", "/auth/account", url.Values{"name": {name}}).serve(routes)
	if saved.Code != http.StatusSeeOther {
		t.Fatalf("save: status %d: %s", saved.Code, saved.Body)
	}
	pages := map[string]string{
		"account": getPage(routes, "/auth/", "bob:bobpw"),
		"admin":   getPage(routes, "/admin/", "root:rootpw"),
		"state":   getPage(routes, "/", "bob:bobpw"),
	}
	for label, body := range pages {
		if strings.Contains(body, "<script>alert") {
			t.Errorf("the %s page carries the name unescaped", label)
		}
	}
	if user := stateUser(t, routes, "bob:bobpw"); user == nil || user.Name != name {
		t.Errorf("page state user = %+v, want the name kept as text", user)
	}
	if !strings.Contains(pages["admin"], "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Error("the admin page does not show the saved name")
	}
}

func TestAccountOfInlineUsersIsReadOnly(t *testing.T) {
	routes := newRoutes(t, "server:\n  auth:\n    users:\n"+
		"      - {username: root, password: '{PLAIN}rootpw', admin: true}\n")

	page := adminCall{path: "/auth/", login: "root:rootpw"}.serve(routes)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "server.auth.usersFile") ||
		strings.Contains(page.Body.String(), "<form") {
		t.Errorf("want the sentence and no form: status %d: %.400s", page.Code, page.Body)
	}
	for _, path := range []string{"/auth/account", "/auth/password"} {
		saved := postAs("root:rootpw", path,
			url.Values{"name": {"x"}, "current": {"rootpw"}, "password": {"x"}}).serve(routes)
		if saved.Code != http.StatusBadRequest || !strings.Contains(saved.Body.String(), "server.auth.usersFile") {
			t.Errorf("POST %s: status %d: %.300s", path, saved.Code, saved.Body)
		}
	}
	if status, _ := visibleCount(routes, "root:rootpw"); status != http.StatusOK {
		t.Errorf("root after the refused saves: status %d", status)
	}
}

const carolUsers = "- username: carol\n  google: g-9\n  filter: id:e268dbb03b\n"

func TestAUserWhoSignedInWithAProviderSetsTheFirstPasswordWithoutACurrentOne(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+carolUsers)
	routes := gallery.routes()
	token := gallery.sessions.start("carol")
	asCarol := func(path string, form url.Values, token string) *httptest.ResponseRecorder {
		return adminCall{
			method: http.MethodPost, path: path, form: form, headers: sessionHeader(token),
		}.serve(routes)
	}

	page := adminCall{path: "/auth/", headers: sessionHeader(token)}.serve(routes).Body.String()
	if !strings.Contains(page, "New password") || strings.Contains(page, "Current password") {
		t.Errorf("the page of a user with no password: %.800s", page)
	}

	set := asCarol("/auth/password", url.Values{"password": {"first"}}, token)
	if set.Code != http.StatusSeeOther || set.Header().Get("Location") != "./" {
		t.Fatalf("first password: status %d to %q: %s", set.Code, set.Header().Get("Location"), set.Body)
	}
	if !strings.Contains(string(readBytes(t, file)), "{SHA256-salted}") ||
		strings.Contains(string(readBytes(t, file)), "first") {
		t.Errorf("the first password is not stored hashed: %s", readBytes(t, file))
	}
	if status, entries := visibleCount(routes, "carol:first"); status != 200 || entries != 1 {
		t.Errorf("carol with the new password: status %d, %d entries, want 200 and 1", status, entries)
	}
	fresh := cookieNamed(set, sessionCookie)
	if fresh == nil {
		t.Fatal("no session cookie after the first password")
	}
	if status, _ := databaseStatus(routes, remote, fresh.Value); status != 200 {
		t.Errorf("the cookie after the first password: status %d, want 200", status)
	}

	page = adminCall{path: "/auth/", headers: sessionHeader(fresh.Value)}.serve(routes).Body.String()
	if !strings.Contains(page, "Current password") {
		t.Errorf("the page of a user with a password: %.800s", page)
	}
	before := readBytes(t, file)
	for label, form := range map[string]url.Values{
		"a wrong current password": {"current": {"wrong"}, "password": {"second"}},
		"no current password":      {"password": {"second"}},
	} {
		if recorder := asCarol("/auth/password", form, fresh.Value); recorder.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", label, recorder.Code)
		}
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a refused password change changed the users file")
	}

	changed := asCarol("/auth/password", url.Values{"current": {"first"}, "password": {"second"}}, fresh.Value)
	if changed.Code != http.StatusSeeOther {
		t.Fatalf("change: status %d: %s", changed.Code, changed.Body)
	}
	if status, _ := databaseStatus(routes, remote, fresh.Value); status != http.StatusUnauthorized {
		t.Errorf("the session from before the change: status %d, want 401", status)
	}
	renewed := cookieNamed(changed, sessionCookie)
	if renewed == nil || renewed.Value == fresh.Value {
		t.Fatalf("session cookie after the change: %+v", renewed)
	}
	if status, _ := databaseStatus(routes, remote, renewed.Value); status != 200 {
		t.Errorf("the cookie after the change: status %d, want 200", status)
	}
	if status, _ := visibleCount(routes, "carol:second"); status != 200 {
		t.Errorf("the new password: status %d, want 200", status)
	}
}

func TestFiveWrongCurrentPasswordsAnswerTooManyRequests(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	token := gallery.sessions.start("bob")
	change := func(current string) *httptest.ResponseRecorder {
		return adminCall{
			method: http.MethodPost, path: "/auth/password", headers: sessionHeader(token),
			form: url.Values{"current": {current}, "password": {"new"}},
		}.serve(routes)
	}
	before := readBytes(t, file)

	for range 5 {
		if got := change("wrong").Code; got != http.StatusForbidden {
			t.Fatalf("a wrong current password: status %d, want 403", got)
		}
	}
	if got := change("bobpw").Code; got != http.StatusTooManyRequests {
		t.Errorf("the right password after five wrong: status %d, want 429", got)
	}
	if string(readBytes(t, file)) != string(before) {
		t.Error("a limited password change changed the users file")
	}
}

func TestAccountPicturePickerPagesAfterFiltering(t *testing.T) {
	var entries []json.RawMessage
	for index := range 25 {
		id := fmt.Sprintf("%040x", index+1)
		entries = append(entries, json.RawMessage(fmt.Sprintf(
			`{"id":%q,"type":"image","tags":["visible"],"previews":[%q]}`, id, previewName(id))))
	}
	entries = append(entries,
		json.RawMessage(`{"id":"`+aliceEntry+`","type":"video","tags":["visible"],"previews":["`+previewName(aliceEntry)+`"]}`),
		json.RawMessage(`{"id":"`+bobEntry+`","type":"image","tags":["hidden"],"previews":["`+previewName(bobEntry)+`"]}`),
	)
	gallery := stateTestGallery(t, entries)
	_, file := newUsersGallery(t, rootUsers)
	gallery.config.Server.Auth = &authConfig{UsersFile: file}
	current, err := gallery.newAccess([]userConfig{
		{Username: "root", Password: "{PLAIN}rootpw", Admin: true, Filter: text("tag:visible")},
		{Username: "empty", Password: "{PLAIN}empty", Filter: text("tag:missing")},
	})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	routes := gallery.routes()
	first := getPage(routes, "/auth/?pick=1&offset=0", "root:rootpw")
	second := getPage(routes, "/auth/?pick=1&offset=24", "root:rootpw")
	empty := getPage(routes, "/auth/?pick=1", "empty:empty")
	labels := map[string]bool{}
	for _, match := range regexp.MustCompile(`aria-label="(Choose picture [^"]+)"`).FindAllStringSubmatch(first, -1) {
		labels[match[1]] = true
	}
	if len(labels) != 24 || !strings.Contains(second, `aria-label="Choose picture 25"`) {
		t.Fatalf("picture buttons are not individually named: %d distinct labels", len(labels))
	}
	if strings.Count(first, `name="picture"`) != 24 || !strings.Contains(first, "Next photos") ||
		strings.Count(second, `name="picture"`) != 1 || strings.Contains(second, "Next photos") ||
		!strings.Contains(second, "Previous photos") || !strings.Contains(empty, "No photos to choose from.") {
		t.Fatal("picker did not page across exactly 25 visible photos with eligible previews")
	}
}

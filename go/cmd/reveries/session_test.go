package main

import (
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

func sessionHeader(token string) map[string]string {
	return map[string]string{"Cookie": sessionCookie + "=" + token}
}

func databaseStatus(routes http.Handler, peer, token string) (status, entries int) {
	recorder := call{
		path: "/api/database.json", peer: peer, headers: sessionHeader(token),
	}.serve(routes)
	var body struct{ Data []json.RawMessage }
	if recorder.Code == http.StatusOK {
		_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	}
	return recorder.Code, len(body.Data)
}

func cookieNamed(recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func TestTheSessionStoreStartsLooksUpExpiresAndEnds(t *testing.T) {
	store := newSessionStore()
	first, second := store.start("alice"), store.start("alice")

	if first == second || len(first) < 32 {
		t.Errorf("tokens %q and %q are not fresh and long", first, second)
	}
	if got := store.user(first); got != "alice" {
		t.Errorf("user of a live token = %q, want alice", got)
	}
	if got := store.user("attacker"); got != "" {
		t.Errorf("user of an unknown token = %q, want none", got)
	}

	store.end(first)
	if got := store.user(first); got != "" {
		t.Errorf("user of an ended token = %q, want none", got)
	}

	store.byToken[second] = session{username: "alice", expires: time.Now().Add(-time.Second)}
	if got := store.user(second); got != "" {
		t.Errorf("user of an expired token = %q, want none", got)
	}
	if len(store.byToken) != 0 {
		t.Errorf("an expired token stayed in the store: %v", store.byToken)
	}

	store.byToken["old"] = session{username: "bob", expires: time.Now().Add(-time.Second)}
	live := store.start("bob")
	if _, found := store.byToken["old"]; found || store.user(live) != "bob" {
		t.Errorf("starting a session kept an expired one: %v", store.byToken)
	}
}

func TestASessionOpensTheGateUntilItIsForgedExpiredOrItsUserIsGone(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	token := gallery.sessions.start("bob")

	if status, entries := databaseStatus(routes, remote, token); status != 200 || entries != 1 {
		t.Errorf("bob's session: status %d, %d entries, want 200 and 1", status, entries)
	}
	if status, _ := databaseStatus(routes, remote, "attacker"); status != 401 {
		t.Errorf("a forged cookie on a remote peer: status %d, want 401", status)
	}
	status, entries := databaseStatus(routes, loopback, "attacker")
	if status != 200 || entries != 0 {
		t.Errorf("a forged cookie on a whitelisted peer: status %d, %d entries, want anonymous 200 and 0",
			status, entries)
	}

	expired := gallery.sessions.start("bob")
	gallery.sessions.byToken[expired] = session{
		username: "bob", expires: time.Now().Add(-time.Second),
	}
	if status, _ := databaseStatus(routes, remote, expired); status != 401 {
		t.Errorf("an expired session on a remote peer: status %d, want 401", status)
	}

	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		return slices.DeleteFunc(users, func(user userConfig) bool {
			return user.Username == "bob"
		}), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := databaseStatus(routes, remote, token); status != 401 {
		t.Errorf("a deleted user's session: status %d, want 401", status)
	}
}

func TestASessionCookieIsFreshAndCarriesTheFlagsOfThePublicBase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(rootUsers+bobUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery := newGallery(t, "server:\n  publicUrl: https://h/reveries/\n"+
		"  auth:\n    usersFile: "+file+"\n")
	routes := gallery.routes()

	recorder := httptest.NewRecorder()
	gallery.startSession(recorder, "bob")
	cookie := cookieNamed(recorder, sessionCookie)
	if cookie == nil || cookie.Value == "attacker" || cookie.Value == "" {
		t.Fatalf("no fresh session cookie: %v", recorder.Header())
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Path != "/reveries/" || cookie.MaxAge != 2592000 {
		t.Errorf("session cookie flags: %+v", cookie)
	}
	if status, _ := databaseStatus(routes, remote, "attacker"); status != 401 {
		t.Errorf("the attacker's value after a sign-in: status %d, want 401", status)
	}
	if status, _ := databaseStatus(routes, remote, cookie.Value); status != 200 {
		t.Errorf("the new value: status %d, want 200", status)
	}
}

func TestAnHTTPPublicURLKeepsTheSessionCookieUsable(t *testing.T) {
	for _, scheme := range []string{"http", "HTTP"} {
		t.Run(scheme, func(t *testing.T) {
			gallery := newGallery(t, "server:\n  publicUrl: "+scheme+"://azrael.local/\n")
			recorder := httptest.NewRecorder()
			gallery.startSession(recorder, "bob")
			if cookie := cookieNamed(recorder, sessionCookie); cookie == nil || cookie.Secure {
				t.Fatalf("session cookie on an HTTP publicUrl: %+v", cookie)
			}
		})
	}
}

func TestLogoutEndsTheSessionAndClearsTheCookie(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	token := gallery.sessions.start("bob")

	recorder := adminCall{
		method: http.MethodPost, path: "/auth/logout", form: url.Values{},
		headers: sessionHeader(token),
	}.serve(routes)
	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != "../" {
		t.Errorf("logout: status %d to %q, want 303 to ../",
			recorder.Code, recorder.Header().Get("Location"))
	}
	cookie := cookieNamed(recorder, sessionCookie)
	if cookie == nil || cookie.Value != "" || cookie.MaxAge != -1 || !cookie.HttpOnly || !cookie.Secure {
		t.Errorf("logout cookie: %+v", cookie)
	}
	if status, _ := databaseStatus(routes, remote, token); status != 401 {
		t.Errorf("the old value after logout: status %d, want 401", status)
	}

	get := adminCall{path: "/auth/logout", login: "bob:bobpw"}.serve(routes)
	if get.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /auth/logout: status %d, want 405", get.Code)
	}
}

func TestTheAccountPageOffersSignOutOnlyWithASession(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	token := gallery.sessions.start("bob")

	withSession := adminCall{path: "/auth/", headers: sessionHeader(token)}.serve(routes)
	if withSession.Code != 200 || !strings.Contains(withSession.Body.String(), `action="logout"`) {
		t.Errorf("with a session: status %d, no Sign out form: %.300s",
			withSession.Code, withSession.Body)
	}
	withPassword := adminCall{path: "/auth/", login: "bob:bobpw"}.serve(routes)
	if withPassword.Code != 200 || strings.Contains(withPassword.Body.String(), "logout") {
		t.Errorf("with a password: status %d, a Sign out form shows: %.300s",
			withPassword.Code, withPassword.Body)
	}
}

func TestTheSignInPageIsOpenAndReturnsOnlyUnderThePublicBase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(rootUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	routes := newGallery(t, "server:\n  publicUrl: https://h/reveries/\n"+
		"  auth:\n    usersFile: "+file+"\n").routes()

	cases := []struct{ label, query, href string }{
		{"no return", "", "/reveries/"},
		{"a path under the base", "?return=/reveries/search%3Fq%3Dcat", "/reveries/search?q=cat"},
		{"another site", "?return=https://evil.example", "/reveries/"},
		{"a protocol relative address", "?return=//evil.example", "/reveries/"},
		{"a backslash", `?return=/%5Cevil.example`, "/reveries/"},
		{"a parent segment", "?return=/reveries/../x", "/reveries/"},
		{"a path outside the base", "?return=/other/", "/reveries/"},
	}
	for _, test := range cases {
		recorder := call{path: "/auth/sign-in" + test.query, peer: remote}.serve(routes)
		want := `name="return" value="` + test.href + `"`
		if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("%s: status %d, want a link %s in %.300s",
				test.label, recorder.Code, want, recorder.Body)
		}
	}

	for _, test := range []struct {
		path string
		want int
	}{{"/", 200}, {"/search", 401}} {
		res := call{path: test.path, peer: remote, headers: map[string]string{"Accept": browserAccept}}.serve(routes)
		if res.Code != test.want || res.Header().Get("WWW-Authenticate") != "" ||
			res.Header().Get("Cache-Control") != "no-store" ||
			!strings.Contains(res.Body.String(), `action="/reveries/auth/sign-in"`) {
			t.Errorf("%s: status %d, headers %v", test.path, res.Code, res.Header())
		}
	}
}

func TestPasswordFormCreatesASessionAndSharesTheBasicGuessLimit(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	form := adminCall{method: http.MethodPost, path: "/auth/sign-in", form: url.Values{
		"username": {"bob"}, "password": {"bobpw"}, "return": {"/photos"},
	}}
	form.headers = map[string]string{"Origin": "https://other.example"}
	if res := form.serve(routes); res.Code != http.StatusForbidden || cookieNamed(res, sessionCookie) != nil {
		t.Fatalf("cross-origin password form: status %d", res.Code)
	}
	form.headers = nil
	res := form.serve(routes)
	cookie := cookieNamed(res, sessionCookie)
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/photos" ||
		cookie == nil || gallery.sessions.user(cookie.Value) != "bob" {
		t.Fatalf("sign-in: status %d, location %q, session cookie present %t", res.Code, res.Header().Get("Location"), cookie != nil)
	}
	form.form.Set("password", "wrong")
	for range 5 {
		res = form.serve(routes)
		if res.Code != http.StatusUnauthorized || cookieNamed(res, sessionCookie) != nil {
			t.Fatalf("wrong password: status %d", res.Code)
		}
	}
	basic := adminCall{path: "/api/database.json", login: "bob:bobpw"}.serve(routes)
	if basic.Code != http.StatusTooManyRequests {
		t.Errorf("Basic after form guesses: status %d", basic.Code)
	}
	form.form.Set("password", "bobpw")
	if res := form.serve(routes); res.Code != http.StatusTooManyRequests || cookieNamed(res, sessionCookie) != nil {
		t.Errorf("form after guesses: status %d", res.Code)
	}
}

func TestThePendingSignInsAreTakenOnceAndExpire(t *testing.T) {
	store := newSessionStore()
	state, _ := store.begin("google", "/reveries/", "tok")
	other, _ := store.begin("google", "/reveries/", "")

	if state == other || len(state) < 32 {
		t.Errorf("states %q and %q are not fresh and long", state, other)
	}
	held, found := store.take(state)
	if !found || held.provider != "google" || held.returnTo != "/reveries/" || held.invite != "tok" {
		t.Errorf("take = %+v, %v, want what begin stored", held, found)
	}
	if _, found := store.take(state); found {
		t.Error("a taken state was taken again")
	}

	store.pending[other] = pendingSignIn{provider: "google", expires: time.Now().Add(-time.Second)}
	if _, found := store.take(other); found {
		t.Error("an expired state was taken")
	}
	if len(store.pending) != 0 {
		t.Errorf("a taken state stayed in the store: %v", store.pending)
	}

	store.pending["old"] = pendingSignIn{expires: time.Now().Add(-time.Second)}
	store.begin("google", "/", "")
	if _, found := store.pending["old"]; found {
		t.Error("beginning a sign-in kept an expired one")
	}
}

func TestASaveThatRemovesAUserOrReplacesACredentialEndsItsSessions(t *testing.T) {
	cases := []struct {
		label    string
		edit     func(users []userConfig)
		survives bool
	}{
		{"a changed filter", func(users []userConfig) { users[1].Filter = text("id:403eb372e8") }, true},
		{"a new provider id where there was none", func(users []userConfig) { users[1].Facebook = "f-1" }, true},
		{"another user's password", func(users []userConfig) { users[0].Password = "{PLAIN}new" }, true},
		{"a changed password", func(users []userConfig) { users[1].Password = "{PLAIN}new" }, false},
		{"an unlinked provider", func(users []userConfig) { users[1].Google = "" }, false},
		{"a replaced provider id", func(users []userConfig) { users[1].Google = "g-2" }, false},
	}
	for _, test := range cases {
		gallery, _ := newUsersGallery(t, rootUsers+bobUsers+"  google: g-1\n")
		routes := gallery.routes()
		token := gallery.sessions.start("bob")

		err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
			test.edit(users)
			return users, nil
		})
		if err != nil {
			t.Fatalf("%s: %v", test.label, err)
		}
		want := http.StatusUnauthorized
		if test.survives {
			want = http.StatusOK
		}
		if status, _ := databaseStatus(routes, remote, token); status != want {
			t.Errorf("%s: the session gets status %d, want %d", test.label, status, want)
		}
	}
}

func TestADeletedUsersSessionIsNotInheritedByANewUserOfTheSameName(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	token := gallery.sessions.start("bob")

	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		return slices.DeleteFunc(users, func(user userConfig) bool {
			return user.Username == "bob"
		}), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = gallery.editUsers(addUser(userConfig{Username: "bob", Password: "{PLAIN}other"}))
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := databaseStatus(routes, remote, token); status != http.StatusUnauthorized {
		t.Errorf("the old session of the recreated bob: status %d, want 401", status)
	}
}

func TestARefusedSaveLeavesTheSessionsAlone(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	token := gallery.sessions.start("bob")

	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		return slices.DeleteFunc(users, func(user userConfig) bool {
			return user.Username == "bob" || user.Admin
		}), nil
	})
	if err == nil {
		t.Fatal("a save that leaves no admin was accepted")
	}
	if status, _ := databaseStatus(routes, remote, token); status != http.StatusOK {
		t.Errorf("the session after a refused save: status %d, want 200", status)
	}
}

func TestSafeReturnKeepsOnlyAPlainPathUnderTheBase(t *testing.T) {
	cases := []struct{ base, value, want string }{
		{"/", "/search?q=cat", "/search?q=cat"},
		{"/", "/\t/evil.example", "/"},
		{"/", "/\n/evil.example", "/"},
		{"/", "/a\x7fb", "/"},
		{"/", "//evil.example", "/"},
		{"/", "https://evil.example", "/"},
		{"/reveries/", "/reveries/search?q=cat", "/reveries/search?q=cat"},
		{"/reveries/", "/reveries/\t/evil.example", "/reveries/"},
		{"/reveries/", "/reveries/a\rb", "/reveries/"},
		{"/reveries/", "/reveries/../x", "/reveries/"},
		{"/reveries/", "/other/", "/reveries/"},
		{"/reveries/", "", "/reveries/"},
		{"/", "/" + strings.Repeat("a", returnLimit-1), "/" + strings.Repeat("a", returnLimit-1)},
		{"/", "/" + strings.Repeat("a", returnLimit), "/"},
	}
	for _, test := range cases {
		if got := safeReturn(test.base, test.value); got != test.want {
			t.Errorf("safeReturn(%q, %q) = %q, want %q", test.base, test.value, got, test.want)
		}
	}
}

func TestTheStoreRefusesNewPendingSignInsWhenFull(t *testing.T) {
	store := newSessionStore()
	for range pendingLimit {
		if _, began := store.begin("google", "/", ""); !began {
			t.Fatal("a sign-in under the limit was refused")
		}
	}
	if state, began := store.begin("google", "/", ""); began || state != "" {
		t.Errorf("a sign-in over the limit began: %q", state)
	}

	for state := range store.pending {
		store.pending[state] = pendingSignIn{expires: time.Now().Add(-time.Second)}
		break
	}
	if _, began := store.begin("google", "/", ""); !began {
		t.Error("an expired sign-in did not free its place")
	}
}

func TestAStartWithTheStoreFullAnswers503(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers+"  google: g-1\n")
	for range pendingLimit {
		rig.gallery.sessions.begin("google", "/", "")
	}
	recorder := rig.start("google", url.Values{}, nil)
	if recorder.Code != http.StatusServiceUnavailable || cookieNamed(recorder, stateCookie) != nil {
		t.Errorf("start with a full store: status %d, state cookie %v",
			recorder.Code, cookieNamed(recorder, stateCookie))
	}
}

package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeAnswer struct {
	tokenStatus  int
	tokenBody    string
	identityBody string
}

type fakeSeen struct {
	form          url.Values
	authorization string
	query         url.Values
}

type fakeProvider struct {
	server  *httptest.Server
	mutex   sync.Mutex
	answers map[string]fakeAnswer
	seen    map[string]fakeSeen
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	fake := &fakeProvider{
		answers: map[string]fakeAnswer{},
		seen:    map[string]fakeSeen{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/{name}/token", fake.serveToken)
	mux.HandleFunc("/{name}/identity", fake.serveIdentity)
	fake.server = httptest.NewServer(mux)
	t.Cleanup(fake.server.Close)

	saved := providers
	t.Cleanup(func() { providers = saved })
	providers = map[string]provider{}
	for name, real := range saved {
		real.authorize = fake.server.URL + "/" + name + "/authorize"
		real.token = fake.server.URL + "/" + name + "/token"
		real.identity = fake.server.URL + "/" + name + "/identity"
		providers[name] = real
		fake.answer(name, fakeAnswer{
			tokenStatus:  http.StatusOK,
			identityBody: `{"` + real.idField + `":"` + name[:1] + `-1"}`,
		})
	}
	return fake
}

func (fake *fakeProvider) answer(name string, answer fakeAnswer) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.answers[name] = answer
}

func (fake *fakeProvider) seenBy(name string) fakeSeen {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.seen[name]
}

func (fake *fakeProvider) serveToken(writer http.ResponseWriter, request *http.Request) {
	name := request.PathValue("name")
	_ = request.ParseForm()
	fake.mutex.Lock()
	answer := fake.answers[name]
	seen := fake.seen[name]
	seen.form = request.PostForm
	fake.seen[name] = seen
	fake.mutex.Unlock()
	body := answer.tokenBody
	if body == "" {
		body = `{"access_token":"tok-` + request.PostForm.Get("code") + `"}`
	}
	writer.WriteHeader(answer.tokenStatus)
	_, _ = writer.Write([]byte(body))
}

func (fake *fakeProvider) serveIdentity(writer http.ResponseWriter, request *http.Request) {
	name := request.PathValue("name")
	fake.mutex.Lock()
	answer := fake.answers[name]
	if specific, found := fake.answers[name+"/"+request.Header.Get("Authorization")]; found {
		answer = specific
	}
	fake.seen[name] = fakeSeen{
		form:          fake.seen[name].form,
		authorization: request.Header.Get("Authorization"),
		query:         request.URL.Query(),
	}
	fake.mutex.Unlock()
	_, _ = writer.Write([]byte(answer.identityBody))
}

type oauthRig struct {
	t       *testing.T
	gallery *Gallery
	file    string
	routes  http.Handler
	fake    *fakeProvider
}

func newOAuthRig(t *testing.T, users string) *oauthRig {
	t.Helper()
	fake := newFakeProvider(t)
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery := newGallery(t, "server:\n  publicUrl: https://h/reveries/\n  auth:\n"+
		"    usersFile: "+file+"\n"+
		"    google: {clientId: gid, clientSecret: gsecret}\n"+
		"    facebook: {clientId: fid, clientSecret: fsecret}\n")
	return &oauthRig{t: t, gallery: gallery, file: file, routes: gallery.routes(), fake: fake}
}

func usersWithInvite(users, token string, expires time.Time, maxUses int) string {
	var output strings.Builder
	output.WriteString("users:\n")
	for _, line := range strings.Split(strings.TrimSpace(users), "\n") {
		output.WriteString("  " + line + "\n")
	}
	fmt.Fprintf(&output, "invites:\n  - token: %s\n    expires: %s\n    maxUses: %d\n    used: 0\n    filter: id:e268dbb03b\n",
		token, expires.UTC().Format(time.RFC3339), maxUses)
	return output.String()
}

func (rig *oauthRig) start(name string, query url.Values, headers map[string]string) *httptest.ResponseRecorder {
	return adminCall{path: "/auth/" + name + "?" + query.Encode(), headers: headers}.serve(rig.routes)
}

func (rig *oauthRig) finish(name, state, code string, cookies ...string) *httptest.ResponseRecorder {
	rig.t.Helper()
	query := url.Values{"state": {state}, "code": {code}}
	return adminCall{
		path:    "/auth/" + name + "/callback?" + query.Encode(),
		headers: map[string]string{"Cookie": strings.Join(cookies, "; ")},
	}.serve(rig.routes)
}

func stateOf(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	cookie := cookieNamed(recorder, stateCookie)
	if recorder.Code != http.StatusSeeOther || cookie == nil {
		t.Fatalf("start: status %d, state cookie %v: %s", recorder.Code, cookie, recorder.Body)
	}
	return cookie.Value
}

func (rig *oauthRig) signIn(name, invite string, cookies ...string) *httptest.ResponseRecorder {
	rig.t.Helper()
	query := url.Values{}
	if invite != "" {
		query.Set("invite", invite)
	}
	state := stateOf(rig.t, rig.start(name, query, nil))
	return rig.finish(name, state, "c", append(cookies, stateCookie+"="+state)...)
}

func (rig *oauthRig) users() []userConfig {
	rig.t.Helper()
	users, err := readUsersFile(rig.file)
	if err != nil {
		rig.t.Fatal(err)
	}
	return users.Users
}

func (rig *oauthRig) bob() userConfig {
	rig.t.Helper()
	users := rig.users()
	return users[userIndex(users, "bob")]
}

func (rig *oauthRig) refused(recorder *httptest.ResponseRecorder, before []byte, label string) {
	rig.t.Helper()
	if recorder.Code != http.StatusBadRequest {
		rig.t.Errorf("%s: status %d, want 400", label, recorder.Code)
	}
	if cookieNamed(recorder, sessionCookie) != nil {
		rig.t.Errorf("%s: a session was started", label)
	}
	if string(readBytes(rig.t, rig.file)) != string(before) {
		rig.t.Errorf("%s: the users file changed", label)
	}
}

func TestTheSignInPageAndTheChallengeOfferOnlyConfiguredProviders(t *testing.T) {
	newFakeProvider(t)
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(usersWithInvite(rootUsers, "tok", time.Now().Add(time.Hour), 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	routes := newGallery(t, "server:\n  publicUrl: https://h/reveries/\n  auth:\n"+
		"    usersFile: "+file+"\n    google: {clientId: gid, clientSecret: gsecret}\n"+
		"    facebook: {clientId: fid}\n").routes()

	page := call{path: "/auth/sign-in?invite=tok", peer: remote}.serve(routes).Body.String()
	if !strings.Contains(page, "<title>Join Reveries</title>") {
		t.Errorf("a link preview does not name the invite: %.600s", page)
	}
	if !strings.Contains(page, "Sign in with Google") ||
		!strings.Contains(page, `href="/reveries/auth/google?invite=tok"`) {
		t.Errorf("the sign-in page has no Google link carrying the invite: %.600s", page)
	}
	if strings.Contains(page, "Facebook") {
		t.Errorf("the sign-in page offers a provider with no secret: %.600s", page)
	}
	if strings.Contains(page, "Sign in with a password") {
		t.Errorf("the invite page offers a password form: %.600s", page)
	}

	challenged := call{path: "/api/database.json?x=1", peer: remote}.serve(routes)
	want := `href="/reveries/auth/google?return=%2Freveries%2Fapi%2Fdatabase.json%3Fx%3D1"`
	if challenged.Code != 401 || !strings.Contains(challenged.Body.String(), want) ||
		challenged.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("the 401 body: status %d, want a challenge and %s in %.600s",
			challenged.Code, want, challenged.Body)
	}

	for _, name := range []string{"facebook", "google"} {
		recorder := call{path: "/auth/" + name, peer: remote}.serve(routes)
		wantStatus := http.StatusSeeOther
		if name == "facebook" {
			wantStatus = http.StatusNotFound
		}
		if recorder.Code != wantStatus {
			t.Errorf("/auth/%s: status %d, want %d", name, recorder.Code, wantStatus)
		}
		callback := call{path: "/auth/" + name + "/callback", peer: remote}.serve(routes)
		if name == "facebook" && callback.Code != http.StatusNotFound {
			t.Errorf("/auth/%s/callback: status %d, want 404", name, callback.Code)
		}
	}
}

func TestStartingASignInRedirectsToTheDialogAndKeepsTheStateInACookie(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers)

	for name, scope := range map[string]string{"google": "openid", "facebook": ""} {
		recorder := rig.start(name, url.Values{}, nil)
		state := stateOf(t, recorder)
		location, err := url.Parse(recorder.Header().Get("Location"))
		if err != nil {
			t.Fatal(err)
		}
		query := location.Query()
		if location.Host != strings.TrimPrefix(rig.fake.server.URL, "http://") ||
			location.Path != "/"+name+"/authorize" {
			t.Errorf("%s: redirect to %s", name, location)
		}
		wantClient := map[string]string{"google": "gid", "facebook": "fid"}[name]
		if query.Get("client_id") != wantClient || query.Get("response_type") != "code" ||
			query.Get("redirect_uri") != "https://h/reveries/auth/"+name+"/callback" ||
			query.Get("state") != state {
			t.Errorf("%s: dialog query %v, state cookie %q", name, query, state)
		}
		if query.Get("scope") != scope || query.Has("scope") != (scope != "") {
			t.Errorf("%s: scope %q (present %v), want %q", name, query.Get("scope"),
				query.Has("scope"), scope)
		}
		cookie := cookieNamed(recorder, stateCookie)
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode ||
			cookie.Path != "/reveries/" || cookie.MaxAge != 600 {
			t.Errorf("%s: state cookie flags %+v", name, cookie)
		}
	}

	bad := rig.start("google", url.Values{"invite": {"nope"}}, nil)
	if bad.Code != http.StatusBadRequest || cookieNamed(bad, stateCookie) != nil {
		t.Errorf("an unknown invite: status %d, cookie %v, want 400 and none",
			bad.Code, cookieNamed(bad, stateCookie))
	}
}

func TestInviteCreatesAnAccountThroughEitherProvider(t *testing.T) {
	for _, name := range []string{"google", "facebook"} {
		rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 1))
		recorder := rig.signIn(name, "tok")
		if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != "/reveries/auth/" {
			t.Fatalf("%s: callback status %d to %q: %s", name, recorder.Code,
				recorder.Header().Get("Location"), recorder.Body)
		}
		cookie := cookieNamed(recorder, sessionCookie)
		if cookie == nil {
			t.Fatalf("%s: no session", name)
		}
		status, entries := databaseStatus(rig.routes, remote, cookie.Value)
		if status != 200 || entries != 1 {
			t.Errorf("%s: the session sees status %d, %d entries, want 200 and 1", name, status, entries)
		}
		users := rig.users()
		user := users[len(users)-1]
		if len(users) != 3 || !strings.HasPrefix(user.Username, "u-") ||
			*user.link(name) != name[:1]+"-1" || user.Name != "" || user.Picture != "" ||
			rig.bob().Google != "" || rig.bob().Facebook != "" || rig.gallery.access().invites[0].Used != 1 {
			t.Errorf("%s: users after redemption = %+v", name, users)
		}

		again := rig.start(name, url.Values{"invite": {"tok"}}, nil)
		if again.Code != http.StatusBadRequest {
			t.Errorf("%s: the used invite again: status %d, want 400", name, again.Code)
		}
		bound := rig.signIn(name, "")
		if bound.Code != http.StatusSeeOther || cookieNamed(bound, sessionCookie) == nil {
			t.Errorf("%s: the bound account without an invite: status %d, want a session",
				name, bound.Code)
		}
	}
}

func TestConcurrentInviteRedemption(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 1))
	const callbacks = 8
	states := make([]string, callbacks)
	for index := range states {
		states[index] = stateOf(t, rig.start("google", url.Values{"invite": {"tok"}}, nil))
	}

	responses := make([]*httptest.ResponseRecorder, callbacks)
	var group sync.WaitGroup
	for index := range states {
		group.Go(func() {
			code := fmt.Sprintf("guest-%d", index)
			rig.fake.answer("google/Bearer tok-"+code, fakeAnswer{identityBody: `{"sub":"` + code + `"}`})
			responses[index] = rig.finish("google", states[index], code, stateCookie+"="+states[index])
		})
	}
	group.Wait()

	bound, refused := 0, 0
	for _, response := range responses {
		switch response.Code {
		case http.StatusSeeOther:
			bound++
			if cookieNamed(response, sessionCookie) == nil {
				t.Error("winning callback set no session")
			}
		case http.StatusBadRequest:
			refused++
			if cookieNamed(response, sessionCookie) != nil {
				t.Error("refused callback set a session")
			}
		}
	}
	if bound != 1 || refused != callbacks-1 {
		t.Errorf("got %d successes and %d refusals, want one success and %d refusals", bound, refused, callbacks-1)
	}
	if users := rig.users(); len(users) != 3 || !strings.HasPrefix(users[2].Google, "guest-") ||
		rig.gallery.access().invites[0].Used != 1 {
		t.Errorf("users after concurrent redemption = %+v", users)
	}
}

func TestAnExpiredInviteBindsNothing(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now(), 1))
	before := readBytes(t, rig.file)
	rig.refused(rig.start("google", url.Values{"invite": {"tok"}}, nil), before, "an invite at its expiry boundary")

	fresh := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 1))
	state := stateOf(t, fresh.start("google", url.Values{"invite": {"tok"}}, nil))
	err := fresh.gallery.editUsersFile(func(snapshot *usersFile) error {
		snapshot.Invites[0].Expires = time.Now().UTC()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before = readBytes(t, fresh.file)
	recorder := fresh.finish("google", state, "c", stateCookie+"="+state)
	fresh.refused(recorder, before, "an invite that expired between the start and the callback")
}

func TestInvalidInviteShowsTheBrowserHowToGetANewLink(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "pending", time.Now().Add(time.Hour), 1))
	state := stateOf(t, rig.start("google", url.Values{"invite": {"pending"}}, nil))
	cancel := postAs("root:rootpw", "/admin/invites/pending/revoke", nil).serve(rig.routes)
	if cancel.Code != http.StatusSeeOther {
		t.Fatalf("cancel invite: status %d, want 303", cancel.Code)
	}
	for name, path := range map[string]string{
		"start":    "/auth/google?invite=pending",
		"sign-in":  "/auth/sign-in?invite=pending",
		"callback": "/auth/google/callback?" + url.Values{"state": {state}, "code": {"c"}}.Encode(),
	} {
		t.Run(name, func(t *testing.T) {
			page := adminCall{path: path, headers: map[string]string{
				"Accept": "text/html", "Cookie": stateCookie + "=" + state,
			}}.serve(rig.routes)
			if page.Code != http.StatusBadRequest ||
				!strings.Contains(page.Body.String(), "<h1>This invite link is not valid</h1>") ||
				!strings.Contains(page.Body.String(), "Ask your gallery admin for a new invite link.") ||
				cookieNamed(page, sessionCookie) != nil {
				t.Errorf("invalid invite: status %d, want 400 with a recovery message and no session", page.Code)
			}
		})
	}
}

func TestUnlinkEndsAnExistingProviderSession(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers+"  google: g-1\n")
	token := cookieNamed(rig.signIn("google", ""), sessionCookie).Value

	unlinked := postAs("root:rootpw", "/admin/users/bob/unlink/google", nil).serve(rig.routes)
	if unlinked.Code != http.StatusSeeOther || landing(t, "/admin/users/bob/unlink/google", unlinked) != "/admin/users/bob" {
		t.Fatalf("unlink: status %d to %q: %s", unlinked.Code, unlinked.Header().Get("Location"), unlinked.Body)
	}
	if rig.bob().Google != "" {
		t.Errorf("bob after the unlink = %+v", rig.bob())
	}
	if status, _ := databaseStatus(rig.routes, remote, token); status != http.StatusUnauthorized {
		t.Errorf("the unlinked user's session: status %d, want 401", status)
	}

}

func TestAnIdBoundToAnotherUserDoesNotBindWithThisInvite(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers+"  google: g-1\n",
		"tok", time.Now().Add(time.Hour), 1))
	before := readBytes(t, rig.file)

	state := stateOf(t, rig.start("google", url.Values{"invite": {"tok"}}, nil))
	recorder := rig.finish("google", state, "c", stateCookie+"="+state)

	rig.refused(recorder, before, "an id of another user")
}

func TestAStateIsUsedOnceAndOnlyWhereItStarted(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers+"  google: g-1\n")
	before := readBytes(t, rig.file)
	started := func() string {
		return stateOf(t, rig.start("google", url.Values{}, nil))
	}

	state := started()
	if first := rig.finish("google", state, "c", stateCookie+"="+state); first.Code != http.StatusSeeOther {
		t.Fatalf("first use: status %d: %s", first.Code, first.Body)
	}
	rig.refused(rig.finish("google", state, "c", stateCookie+"="+state), before, "a replayed state")

	state = started()
	rig.refused(rig.finish("google", "other", "c", stateCookie+"="+state), before,
		"a query state that differs from the cookie")

	state = started()
	rig.refused(rig.finish("google", state, "c"), before, "no state cookie")

	state = started()
	rig.refused(rig.finish("facebook", state, "c", stateCookie+"="+state), before,
		"a state started at another provider")

	state = started()
	rig.refused(rig.finish("google", state, "", stateCookie+"="+state), before,
		"a callback without a code")

	state = started()
	rig.gallery.sessions.pending[state] = pendingSignIn{
		provider: "google", returnTo: "/reveries/", expires: time.Now().Add(-time.Second),
	}
	rig.refused(rig.finish("google", state, "c", stateCookie+"="+state), before,
		"a pending sign-in older than ten minutes")
}

func TestAProviderThatAnswersWrongCreatesNoSessionAndNoBinding(t *testing.T) {
	cases := map[string]fakeAnswer{
		"a token error":           {tokenStatus: http.StatusBadRequest, tokenBody: `{"error":"invalid_grant"}`},
		"no access token":         {tokenStatus: http.StatusOK, tokenBody: `{}`},
		"a token body not JSON":   {tokenStatus: http.StatusOK, tokenBody: `nope`},
		"no id field":             {tokenStatus: http.StatusOK, identityBody: `{"name":"x"}`},
		"a number for the id":     {tokenStatus: http.StatusOK, identityBody: `{"sub":7,"id":7}`},
		"an empty id":             {tokenStatus: http.StatusOK, identityBody: `{"sub":"","id":""}`},
		"an identity not an JSON": {tokenStatus: http.StatusOK, identityBody: `[]`},
	}
	for label, answer := range cases {
		for _, name := range []string{"google", "facebook"} {
			rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 1))
			rig.fake.answer(name, answer)
			before := readBytes(t, rig.file)
			state := stateOf(t, rig.start(name, url.Values{"invite": {"tok"}}, nil))
			recorder := rig.finish(name, state, "c", stateCookie+"="+state)
			rig.refused(recorder, before, label+" at "+name)
		}
	}
}

func TestTheProviderIsAskedTheWayItsTableSays(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers+"  google: g-1\n  facebook: f-1\n")
	for name, secret := range map[string]string{"google": "gsecret", "facebook": "fsecret"} {
		if recorder := rig.signIn(name, ""); recorder.Code != http.StatusSeeOther {
			t.Fatalf("%s: status %d: %s", name, recorder.Code, recorder.Body)
		}
		seen := rig.fake.seenBy(name)
		wantForm := map[string]string{
			"client_id": map[string]string{"google": "gid", "facebook": "fid"}[name], "client_secret": secret,
			"code": "c", "grant_type": "authorization_code",
			"redirect_uri": "https://h/reveries/auth/" + name + "/callback",
		}
		for field, want := range wantForm {
			if seen.form.Get(field) != want {
				t.Errorf("%s: token form %s = %q, want %q", name, field, seen.form.Get(field), want)
			}
		}
		if seen.authorization != "Bearer tok-c" {
			t.Errorf("%s: identity Authorization = %q, want Bearer tok-c", name, seen.authorization)
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte("tok-c"))
		proof, has := seen.query.Get("appsecret_proof"), seen.query.Has("appsecret_proof")
		if name == "facebook" && proof != hex.EncodeToString(mac.Sum(nil)) {
			t.Errorf("facebook: appsecret_proof = %q, want the HMAC of the token", proof)
		}
		if name == "google" && has {
			t.Errorf("google: the identity call carries appsecret_proof %q", proof)
		}
	}
}

func TestAnAccountOfNoUserGetsThePageNamingItAndNoSession(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers)
	before := readBytes(t, rig.file)

	recorder := rig.signIn("google", "")
	body := recorder.Body.String()
	if recorder.Code != http.StatusForbidden || cookieNamed(recorder, sessionCookie) != nil ||
		!strings.Contains(body, "Google") || !strings.Contains(body, "g-1") {
		t.Errorf("status %d, session %v, body %.400s", recorder.Code, cookieNamed(recorder, sessionCookie), body)
	}
	if string(readBytes(t, rig.file)) != string(before) {
		t.Error("an account of no user changed the users file")
	}
}

func TestACallbackNeverAdoptsAnIncomingSessionAndClearsTheState(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers+"  google: g-1\n")

	recorder := rig.signIn("google", "", sessionCookie+"=attacker")
	cookie := cookieNamed(recorder, sessionCookie)
	if cookie == nil || cookie.Value == "attacker" || cookie.Value == "" {
		t.Fatalf("session cookie after the callback: %+v", cookie)
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Path != "/reveries/" || cookie.MaxAge != 2592000 {
		t.Errorf("session cookie flags: %+v", cookie)
	}
	cleared := cookieNamed(recorder, stateCookie)
	if cleared == nil || cleared.MaxAge != -1 || !cleared.HttpOnly || !cleared.Secure {
		t.Errorf("state cookie after the callback: %+v", cleared)
	}
	if status, _ := databaseStatus(rig.routes, remote, "attacker"); status != http.StatusUnauthorized {
		t.Errorf("the attacker's value: status %d, want 401", status)
	}
	if status, _ := databaseStatus(rig.routes, remote, cookie.Value); status != http.StatusOK {
		t.Errorf("the new value: status %d, want 200", status)
	}
}

func TestTheReturnAddressStaysUnderThePublicBaseThroughTheFlow(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers+"  google: g-1\n")
	cases := map[string]string{
		"/reveries/search?q=cat": "/reveries/search?q=cat",
		"https://evil.example":   "/reveries/",
		"//evil.example":         "/reveries/",
		`/\evil.example`:         "/reveries/",
		"/reveries/../x":         "/reveries/",
	}
	for sent, want := range cases {
		state := stateOf(t, rig.start("google", url.Values{"return": {sent}}, nil))
		recorder := rig.finish("google", state, "c", stateCookie+"="+state)
		if got := recorder.Header().Get("Location"); recorder.Code != http.StatusSeeOther || got != want {
			t.Errorf("return %q: status %d to %q, want %q", sent, recorder.Code, got, want)
		}
	}
}

func TestAdminAndAccountShowLinkedProviders(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers+"  facebook: f-1\n")
	page := getPage(rig.routes, "/admin/users/bob", "root:rootpw")
	if !strings.Contains(page, "Facebook: linked") || !strings.Contains(page, "Google: not linked") ||
		!strings.Contains(page, "Unlink Facebook from bob") {
		t.Errorf("the admin page shows no linked state or buttons: %.1500s", page)
	}

	account := getPage(rig.routes, "/auth/", "bob:bobpw")
	if !strings.Contains(account, "Facebook: linked") || !strings.Contains(account, "Google: not linked") {
		t.Errorf("the account page shows no linked state: %.800s", account)
	}

	for label, path := range map[string]string{
		"a provider that is not linked":  "/admin/users/bob/unlink/google",
		"a provider that does not exist": "/admin/users/bob/unlink/twitter",
		"a user that does not exist":     "/admin/users/nobody/unlink/google",
	} {
		before := readBytes(t, rig.file)
		recorder := postAs("root:rootpw", path, nil).serve(rig.routes)
		if recorder.Code != http.StatusBadRequest || string(readBytes(t, rig.file)) != string(before) {
			t.Errorf("%s: status %d, want 400 and the file unchanged", label, recorder.Code)
		}
	}
	for _, path := range []string{
		"/admin/users", "/admin/invites/tok/revoke", "/admin/users/bob/unlink/facebook",
	} {
		recorder := adminCall{path: path, login: "root:rootpw"}.serve(rig.routes)
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: status %d, want 405", path, recorder.Code)
		}
	}
}

func TestTwoUsersCannotHoldOneProviderId(t *testing.T) {
	users := rootUsers + bobUsers + "  google: same\n- username: alice\n  google: same\n"
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadGallery(newGalleryConfig(t, "server:\n  auth:\n    usersFile: "+file+"\n"))
	if err == nil || !strings.Contains(err.Error(), "google id") {
		t.Errorf("err = %v, want one naming the google id", err)
	}
}

func TestAProviderNeedsAPublicURL(t *testing.T) {
	for _, name := range []string{"google", "facebook"} {
		config := newGalleryConfig(t, "server:\n  auth:\n    users:\n      - username: a\n        password: b\n"+
			"    "+name+": {clientId: i, clientSecret: s}\n")
		_, err := loadGallery(config)
		if err == nil || !strings.Contains(err.Error(), "server.publicUrl") ||
			!strings.Contains(err.Error(), "server.auth."+name) {
			t.Errorf("%s: err = %v, want one naming server.publicUrl and server.auth.%s", name, err, name)
		}
	}
}

func TestAProviderNeedsAnHTTPSPublicURL(t *testing.T) {
	for _, name := range []string{"google", "facebook"} {
		config := newGalleryConfig(t, "server:\n  publicUrl: http://gallery.example/\n  auth:\n"+
			"    users:\n      - username: a\n        password: b\n"+
			"    "+name+": {clientId: i, clientSecret: s}\n")
		_, err := loadGallery(config)
		if err == nil || !strings.Contains(err.Error(), "https") ||
			!strings.Contains(err.Error(), "server.auth."+name) {
			t.Errorf("%s: err = %v, want one naming https and server.auth.%s", name, err, name)
		}
	}
}

func TestTwoUseInvitePersistsAcrossRestart(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 2))
	for index, id := range []string{"g-1", "g-2"} {
		rig.fake.answer("google", fakeAnswer{tokenStatus: http.StatusOK, identityBody: `{"sub":"` + id + `"}`})
		response := rig.signIn("google", "tok")
		if response.Code != http.StatusSeeOther || cookieNamed(response, sessionCookie) == nil {
			t.Fatalf("redemption %d: status %d", index+1, response.Code)
		}
		users := rig.users()
		if len(users) != 3+index || users[len(users)-1].Google != id ||
			rig.gallery.access().invites[0].Used != index+1 {
			t.Fatalf("redemption %d did not create its account and use", index+1)
		}
		account := postAs("root:rootpw", "/auth/account", url.Values{"name": {"Root"}}).serve(rig.routes)
		if account.Code != http.StatusSeeOther {
			t.Fatalf("profile save: %d", account.Code)
		}
		config := newGalleryConfig(t, "server:\n  publicUrl: https://h/reveries/\n  auth:\n"+
			"    usersFile: "+rig.file+"\n    google: {clientId: gid, clientSecret: gsecret}\n")
		restarted, err := loadGallery(config)
		if err != nil {
			t.Fatal(err)
		}
		rig.gallery, rig.routes = restarted, restarted.routes()
	}
	before := readBytes(t, rig.file)
	rig.refused(rig.start("google", url.Values{"invite": {"tok"}}, nil), before, "a third use")
}

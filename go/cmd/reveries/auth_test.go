package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const indexPage = `<!DOCTYPE html><html><head><base href="/">` +
	`<link rel="shortcut icon" href="favicon.ico" />` +
	`<script type="module" src="assets/index.js"></script></head>` +
	`<body><script>window.__homeGallery={}</script></body></html>`

const previewPath = "e0/d3/f29e3a46b99eb0bf9370fb23137067470512-image-preview-320.jpg"

const rootAbsolute = `(href|src)="/`

// newRoutes loads the fixture gallery with the given server section and
// returns its handler tree.
func newRoutes(t *testing.T, serverYAML string) http.Handler {
	t.Helper()
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	web := t.TempDir()
	for name, content := range map[string]string{
		"index.html":  indexPage,
		"favicon.ico": "icon",
	} {
		if err := os.WriteFile(filepath.Join(web, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("REVERIES_WEBAPP_DIR", web)

	config := writeConfig(t, "database: {file: "+filepath.Join(fixture, "database.db")+"}\n"+
		"storage: {dir: "+filepath.Join(fixture, "storage")+"}\n"+
		"events: {file: "+filepath.Join(t.TempDir(), "events.db")+"}\n"+
		serverYAML)
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatalf("loadGallery: %v", err)
	}
	return gallery.routes()
}

type call struct {
	path    string
	peer    string
	headers map[string]string
}

func (c call) serve(handler http.Handler) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, c.path, nil)
	request.RemoteAddr = c.peer
	for name, value := range c.headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func basicHeader(userinfo string) map[string]string {
	return map[string]string{
		"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(userinfo)),
	}
}

const (
	loopback = "127.0.0.1:40000"
	remote   = "10.0.0.5:40000"
)

const withUsers = "server:\n  auth:\n    users: [{username: alice, password: '{PLAIN}secret'}]\n"

func TestAuthGatesEverythingButAssetsAndProbes(t *testing.T) {
	routes := newRoutes(t, withUsers)

	cases := []struct {
		label string
		call  call
		want  int
	}{
		{"loopback needs no credentials", call{path: "/api/database.json", peer: loopback}, 200},
		{"a remote client is refused", call{path: "/api/database.json", peer: remote}, 401},
		{
			"a remote client with credentials",
			call{path: "/api/database.json", peer: remote, headers: basicHeader("alice:secret")},
			200,
		},
		{
			"a wrong password",
			call{path: "/api/database.json", peer: remote, headers: basicHeader("alice:nope")},
			401,
		},
		{
			"a spoofed forwarded address is refused under the default rules",
			call{
				path: "/api/database.json", peer: remote,
				headers: map[string]string{"X-Forwarded-For": "127.0.0.1"},
			},
			401,
		},
		{"files are gated", call{path: "/files/" + previewPath, peer: remote}, 401},
		{"plugins are gated", call{path: "/api/plugins.json", peer: remote}, 401},
		{"the events stream is gated", call{path: "/api/events.json", peer: remote}, 401},
		{"the index page is gated", call{path: "/", peer: remote}, 401},
		{"a view page is gated", call{path: "/view/abc", peer: remote}, 401},
		{"assets are not gated", call{path: "/favicon.ico", peer: remote}, 200},
		{"health is not gated", call{path: "/health", peer: remote}, 200},
		{"ready is not gated", call{path: "/ready", peer: remote}, 200},
	}
	for _, test := range cases {
		if got := test.call.serve(routes).Code; got != test.want {
			t.Errorf("%s: status %d, want %d", test.label, got, test.want)
		}
	}
}

func TestAuthChallengeMatchesTheTypeScriptServer(t *testing.T) {
	recorder := call{path: "/api/database.json", peer: remote}.serve(newRoutes(t, withUsers))
	if got := recorder.Header().Get("WWW-Authenticate"); got != `Basic realm="HomeGallery"` {
		t.Errorf("WWW-Authenticate = %q", got)
	}
	if got := recorder.Body.String(); got != "Authentication required" {
		t.Errorf("body = %q", got)
	}
}

func TestDenyAllRefusesALoopbackClientToo(t *testing.T) {
	routes := newRoutes(t, withUsers+"    rules: [{type: deny, value: all}]\n")

	for _, test := range []call{
		{path: "/api/database.json", peer: loopback},
		{
			path: "/api/database.json", peer: remote,
			headers: map[string]string{"X-Forwarded-For": "127.0.0.1"},
		},
	} {
		if got := test.serve(routes).Code; got != 401 {
			t.Errorf("%+v: status %d, want 401", test, got)
		}
	}
	ok := call{path: "/api/database.json", peer: remote, headers: basicHeader("alice:secret")}
	if got := ok.serve(routes).Code; got != 200 {
		t.Errorf("with credentials: status %d, want 200", got)
	}
}

func TestAGalleryWithoutUsersStaysOpen(t *testing.T) {
	routes := newRoutes(t, "")
	if got := (call{path: "/api/database.json", peer: remote}).serve(routes).Code; got != 200 {
		t.Errorf("status %d, want 200", got)
	}
}

func TestIndexPageResolvesEveryUrlAgainstThePage(t *testing.T) {
	routes := newRoutes(t, "server: {remoteConsoleToken: t}\n")
	absolute := regexp.MustCompile(rootAbsolute)

	cases := map[string]string{
		"/":             `<base href="./">`,
		"/index.html":   `<base href="./">`,
		"/view/abc":     `<base href="../">`,
		"/search/a/b/c": `<base href="../../../">`,
	}
	for path, base := range cases {
		page := call{path: path, peer: loopback}.serve(routes).Body.String()
		if !strings.Contains(page, base) {
			t.Errorf("%s: page lacks %s", path, base)
		}
		if !strings.Contains(page, `<script src="remote-console.js"></script>`) {
			t.Errorf("%s: page lacks the relative console script", path)
		}
		if found := absolute.FindString(page); found != "" {
			t.Errorf("%s: page holds a root-absolute URL %q", path, found)
		}
	}
}

func TestConfiguredBasePathStillWins(t *testing.T) {
	for _, basePath := range []string{"/gallery/", "/gallery"} {
		routes := newRoutes(t, "server: {basePath: "+basePath+"}\n")
		page := call{path: "/view/abc", peer: loopback}.serve(routes).Body.String()
		if !strings.Contains(page, `<base href="/gallery/">`) {
			t.Errorf("basePath %s: page = %s", basePath, page)
		}
	}
}

// A remote client that names the loopback address in X-Forwarded-For must not
// pass the default allow rule.
func TestASpoofedForwardedForDoesNotOpenTheGate(t *testing.T) {
	routes := newRoutes(t, withUsers)
	for _, forwarded := range []string{"127.0.0.1", "127.0.0.1, 203.0.113.9"} {
		got := call{
			path: "/api/database.json", peer: "203.0.113.9:5555",
			headers: map[string]string{"X-Forwarded-For": forwarded},
		}.serve(routes).Code
		if got != http.StatusUnauthorized {
			t.Errorf("X-Forwarded-For %q from a remote peer: status %d, want 401", forwarded, got)
		}
	}
}

// CORS answers every origin with `*` and approves every preflight before auth,
// and the REST routes have no cross-origin check, so a page on another site
// can read the database and change tags from a whitelisted
// browser.
func TestACrossSiteRequestCannotReadOrMutate(t *testing.T) {
	t.Skip("RV91: CORS allows every origin and the REST routes have no cross-origin check")
	routes := newRoutes(t, withUsers)
	serve := func(method, path, contentType, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.RemoteAddr = loopback
		request.Header.Set("Origin", "https://evil.example")
		request.Header.Set("Sec-Fetch-Site", "cross-site")
		if contentType != "" {
			request.Header.Set("Content-Type", contentType)
		}
		recorder := httptest.NewRecorder()
		routes.ServeHTTP(recorder, request)
		return recorder
	}

	if got := serve(http.MethodPost, "/api/events", "text/plain;charset=UTF-8",
		`{"type":"userAction","id":"e1","targetIds":["e268dbb03b404267f39cec9de368d0d5700e8075"],`+
			`"actions":[{"action":"addTag","value":"x"}]}`).Code; got != http.StatusForbidden {
		t.Errorf("cross-site text/plain POST event: status %d, want 403", got)
	}
	if got := serve(http.MethodGet, "/api/database.json", "", "").Header().Get("Access-Control-Allow-Origin"); got == "*" {
		t.Errorf("database answers a foreign origin with Access-Control-Allow-Origin %q", got)
	}
}

// A client that names a user with a wrong password stays anonymous, so it
// cannot escape the public filter.
func TestAnUnverifiedUserNameDoesNotEscapeThePublicFilter(t *testing.T) {
	for _, test := range []struct{ label, yaml, peer string }{
		{
			"no users, remote peer",
			"server:\n  auth:\n    public: {filter: 'id:e268dbb03b'}\n", remote,
		},
		{
			"users, whitelisted peer",
			"server:\n  auth:\n    users: [{username: alice, password: '{PLAIN}secret'}]\n" +
				"    public: {filter: 'id:e268dbb03b'}\n", loopback,
		},
	} {
		recorder := call{
			path: "/api/database.json", peer: test.peer, headers: basicHeader("alice:WRONG"),
		}.serve(newRoutes(t, test.yaml))
		var body struct{ Data []json.RawMessage }
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); recorder.Code == http.StatusOK && err != nil {
			t.Fatal(err)
		}
		if recorder.Code == http.StatusOK && len(body.Data) != 1 {
			t.Errorf("%s: unverified alice sees %d entries, want the 1 the public filter allows",
				test.label, len(body.Data))
		}
	}
}

// Nothing checks the Host header, so a DNS-rebinding page reaches a gallery
// on the loopback address as same-origin and inherits the whitelist.
func TestAForeignHostIsRefused(t *testing.T) {
	t.Skip("RV106: nothing checks the Host header")
	routes := newRoutes(t, withUsers)
	request := httptest.NewRequest(http.MethodGet, "http://rebind.evil.example:3000/api/database.json", nil)
	request.RemoteAddr = loopback
	recorder := httptest.NewRecorder()
	routes.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK {
		t.Errorf("Host rebind.evil.example from loopback: status 200, want a refusal")
	}
}

func TestTheBaseFollowsTheEscapedPath(t *testing.T) {
	routes := newRoutes(t, "")
	for _, path := range []string{"/view/a%2Fb%2Fc", "/search/a%2Fb"} {
		response := call{path: path, peer: loopback}.serve(routes)
		if response.Code != 200 || !strings.Contains(response.Body.String(), `<base href="../">`) {
			t.Errorf("%s = %d %s", path, response.Code, response.Body)
		}
	}
}

// Files and sources are sent with Cache-Control public, which lets a shared
// cache store a response to a request that carried Authorization.
func TestAuthenticatedMediaIsNotPubliclyCacheable(t *testing.T) {
	t.Skip("RV130: files are sent with Cache-Control public")
	recorder := call{
		path: "/files/" + previewPath, peer: remote, headers: basicHeader("alice:secret"),
	}.serve(newRoutes(t, withUsers))
	if cache := recorder.Header().Get("Cache-Control"); strings.Contains(cache, "public") {
		t.Errorf("Cache-Control %q lets a shared cache store an authenticated photo", cache)
	}
}

// RFC 7617 allows a colon in the password.
func TestAPasswordMayContainAColon(t *testing.T) {
	routes := newRoutes(t, "server:\n  auth:\n    users: [{username: alice, password: '{PLAIN}pa:ss'}]\n")
	got := call{path: "/api/database.json", peer: remote, headers: basicHeader("alice:pa:ss")}.serve(routes).Code
	if got != http.StatusOK {
		t.Errorf("status %d, want 200", got)
	}
}

func visibleCounts(t *testing.T, routes http.Handler, c call) (database, search, suggest int) {
	t.Helper()
	get := func(path string, into any) {
		t.Helper()
		c.path = path
		recorder := c.serve(routes)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", path, recorder.Code, recorder.Body)
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), into); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	var databaseBody struct{ Data []json.RawMessage }
	var searchBody struct{ Total int }
	var suggestBody struct {
		Tags, Directories, Years, Places []struct{ Count int }
		Videos                           struct{ Count int }
	}
	get("/api/database.json", &databaseBody)
	get("/api/search.json", &searchBody)
	get("/api/suggest.json", &suggestBody)
	for _, list := range [][]struct{ Count int }{
		suggestBody.Tags, suggestBody.Directories, suggestBody.Years, suggestBody.Places,
	} {
		for _, item := range list {
			suggest += item.Count
		}
	}
	return len(databaseBody.Data), searchBody.Total, suggest + suggestBody.Videos.Count
}

func TestUsersWithoutAPublicFilterShowAnonymousNothing(t *testing.T) {
	routes := newRoutes(t, withUsers)

	database, search, suggest := visibleCounts(t, routes, call{peer: loopback})
	if database != 0 || search != 0 || suggest != 0 {
		t.Errorf("anonymous sees database %d, search %d, suggest %d; want 0",
			database, search, suggest)
	}
	database, search, suggest = visibleCounts(
		t, routes, call{peer: loopback, headers: basicHeader("alice:secret")},
	)
	if database == 0 || search == 0 || suggest == 0 {
		t.Errorf("alice sees database %d, search %d, suggest %d; want entries",
			database, search, suggest)
	}
}

func TestAPublicFilterIsExactlyWhatAnonymousSees(t *testing.T) {
	routes := newRoutes(t, withUsers+"    public: {filter: 'id:e268dbb03b'}\n")

	database, search, suggest := visibleCounts(t, routes, call{peer: loopback})
	if database != 1 || search != 1 || suggest == 0 {
		t.Errorf("anonymous sees database %d, search %d, suggest %d; want 1, 1 and some",
			database, search, suggest)
	}
	_, _, all := visibleCounts(
		t, routes, call{peer: loopback, headers: basicHeader("alice:secret")},
	)
	if suggest >= all {
		t.Errorf("suggest counts %d for anonymous and %d for alice", suggest, all)
	}
}

func TestATrustedProxyNamesTheClientBehindIt(t *testing.T) {
	routes := newRoutes(t, withUsers+"    trustedProxies: ['10/8']\n")
	for _, test := range []struct {
		forwarded string
		want      int
	}{
		{"127.0.0.1", http.StatusOK},
		{"203.0.113.9", http.StatusUnauthorized},
		{"127.0.0.1, 203.0.113.9", http.StatusUnauthorized},
	} {
		got := call{
			path: "/api/database.json", peer: remote,
			headers: map[string]string{"X-Forwarded-For": test.forwarded},
		}.serve(routes).Code
		if got != test.want {
			t.Errorf("X-Forwarded-For %q: status %d, want %d", test.forwarded, got, test.want)
		}
	}
}

func TestAnInvalidTrustedProxyIsRefusedAtLoad(t *testing.T) {
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", t.TempDir())
	config := writeConfig(t, "database: {file: "+filepath.Join(fixture, "database.db")+"}\n"+
		"storage: {dir: "+filepath.Join(fixture, "storage")+"}\n"+
		"server:\n  auth:\n    trustedProxies: ['not-a-network']\n")
	if _, err := loadGallery(config); err == nil ||
		!strings.Contains(err.Error(), "server.auth.trustedProxies[0]") {
		t.Errorf("err = %v, want one naming server.auth.trustedProxies[0]", err)
	}
}

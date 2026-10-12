package main

import (
	"encoding/base64"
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
			"a spoofed forwarded address passes under the default rules",
			call{
				path: "/api/database.json", peer: remote,
				headers: map[string]string{"X-Forwarded-For": "127.0.0.1"},
			},
			200,
		},
		{"files are gated", call{path: "/files/" + previewPath, peer: remote}, 401},
		{"plugins are gated", call{path: "/api/plugins.json", peer: remote}, 401},
		{"collections are gated", call{path: "/api/collections.json", peer: remote}, 401},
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

func TestIndexStateNamesAUserAndDisablesPWA(t *testing.T) {
	routes := newRoutes(t, withUsers)

	named := call{path: "/", peer: remote, headers: basicHeader("alice:secret")}.serve(routes)
	if !strings.Contains(named.Body.String(), `"disabled":["pwa"]`) {
		t.Errorf("a named user's page lacks pwa: %s", named.Body.String())
	}
	anonymous := call{path: "/", peer: loopback}.serve(routes)
	if strings.Contains(anonymous.Body.String(), "pwa") {
		t.Errorf("an anonymous page carries pwa: %s", anonymous.Body.String())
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

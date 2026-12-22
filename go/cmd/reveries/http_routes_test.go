package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

var sourceJPEG = []byte{
	0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F',
	0x00, 0x01, 0x02, 0x03, 0x04, 0x05,
}

type httpTestGallery struct {
	routes  http.Handler
	storage string
	source  string
	webapp  string
	outside string
}

func newHTTPTestGallery(t *testing.T, extraConfig string) httpTestGallery {
	t.Helper()
	storage := t.TempDir()
	source := t.TempDir()
	webapp := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(storage, "file.txt"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "photo.jpg"), sourceJPEG, 0o600); err != nil {
		t.Fatal(err)
	}
	spaced := filepath.Join(source, "2025-02-22 Camera Roll")
	if err := os.Mkdir(spaced, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spaced, "DJI_0035.JPG"), sourceJPEG, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.js"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(webapp, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webapp, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	asset := strings.Repeat("const reveries = true;\n", 100)
	if err := os.WriteFile(filepath.Join(webapp, "assets", "app.js"), []byte(asset), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	_, fixtureEntries, err := readDatabase(filepath.Join(fixture, "database.db"))
	if err != nil {
		t.Fatal(err)
	}
	// The source files belong to entries, as the sources route requires.
	entries := []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"image","tags":[],` +
			`"files":[{"index":"photos","filename":"photo.jpg"}]}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","type":"image","tags":[],` +
			`"files":[{"index":"photos","filename":"2025-02-22 Camera Roll/DJI_0035.JPG"}]}`),
	}
	for _, entry := range fixtureEntries {
		entries = append(entries, entry.Raw)
	}
	database := filepath.Join(t.TempDir(), "database.db")
	if err := replaceDatabase(database, entries); err != nil {
		t.Fatal(err)
	}
	config := writeConfig(t,
		"database: {file: "+database+"}\n"+
			"storage: {dir: "+storage+"}\n"+
			"events: {file: "+filepath.Join(t.TempDir(), "events.db")+"}\n"+
			"sources:\n"+
			"  - {index: "+filepath.Join(t.TempDir(), "photos.idx")+
			", dir: "+source+", downloadable: true}\n"+
			extraConfig,
	)
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatalf("load gallery: %v", err)
	}
	return httpTestGallery{
		routes: gallery.routes(), storage: storage, source: source,
		webapp: webapp, outside: outside,
	}
}

func startHTTPTestGallery(t *testing.T, gallery httpTestGallery) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(gallery.routes)
	t.Cleanup(server.Close)
	return server
}

func httpCall(
	t *testing.T,
	client *http.Client,
	method string,
	url string,
	body string,
	headers map[string]string,
) (int, http.Header, []byte) {
	t.Helper()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header, data
}

func TestHashedAssetsAreImmutable(t *testing.T) {
	gallery := newHTTPTestGallery(t, "")
	for _, name := range []string{"assets/index-AbC123xy.js", "favicon.ico"} {
		if err := os.WriteFile(filepath.Join(gallery.webapp, name), []byte("asset"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := startHTTPTestGallery(t, gallery)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, test := range []struct {
			path   string
			status int
			cache  string
		}{
			{"/assets/index-AbC123xy.js", http.StatusOK, "public, max-age=31536000, immutable"},
			{"/favicon.ico", http.StatusOK, "public, max-age=3600"},
			{"/assets/index-none.js", http.StatusNotFound, ""},
			{"/", http.StatusOK, "no-store, no-cache"},
			{"/index.html", http.StatusOK, "no-store, no-cache"},
			{"/view/" + searchFirstID, http.StatusOK, "no-store, no-cache"},
		} {
			t.Run(method+test.path, func(t *testing.T) {
				status, header, _ := httpCall(
					t, server.Client(), method, server.URL+test.path, "", nil,
				)
				if status != test.status || header.Get("Cache-Control") != test.cache {
					t.Fatalf("status = %d, Cache-Control = %q; want %d, %q",
						status, header.Get("Cache-Control"), test.status, test.cache)
				}
			})
		}
	}
}

func TestManifestHasItsMediaType(t *testing.T) {
	gallery := newHTTPTestGallery(t, "")
	if err := os.WriteFile(filepath.Join(gallery.webapp, "manifest.webmanifest"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := startHTTPTestGallery(t, gallery)
	status, header, _ := httpCall(t, server.Client(), http.MethodGet, server.URL+"/manifest.webmanifest", "", nil)
	if status != http.StatusOK || header.Get("Content-Type") != "application/manifest+json" {
		t.Fatalf("status = %d, Content-Type = %q", status, header.Get("Content-Type"))
	}
}

func TestHTTPSourceAndStorageFiles(t *testing.T) {
	gallery := newHTTPTestGallery(t, "")
	server := startHTTPTestGallery(t, gallery)
	client := server.Client()

	status, _, body := httpCall(
		t, client, http.MethodGet, server.URL+"/api/sources", "", nil,
	)
	if status != http.StatusOK ||
		string(body) != "{\"data\":[{\"indexName\":\"photos\",\"downloadable\":true}]}\n" {
		t.Fatalf("source listing = %d %s", status, body)
	}

	status, header, body := httpCall(
		t, client, http.MethodGet,
		server.URL+"/api/sources/photos/photo.jpg", "", nil,
	)
	if status != http.StatusOK || !bytes.Equal(body, sourceJPEG) ||
		header.Get("Content-Type") != "image/jpeg" ||
		header.Get("Cache-Control") != "public, max-age=7200" {
		t.Fatalf("source file = %d %q %v", status, body, header)
	}

	status, header, body = httpCall(
		t, client, http.MethodHead,
		server.URL+"/api/sources/photos/photo.jpg", "", nil,
	)
	if status != http.StatusOK || len(body) != 0 || header.Get("Content-Length") != "16" ||
		header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("source HEAD = %d %q length %q", status, body, header.Get("Content-Length"))
	}

	status, header, body = httpCall(
		t, client, http.MethodGet,
		server.URL+"/api/sources/photos/2025-02-22%20Camera%20Roll/DJI_0035.JPG",
		"", nil,
	)
	if status != http.StatusOK || !bytes.Equal(body, sourceJPEG) ||
		header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("source file with spaces = %d %q %v", status, body, header)
	}

	status, header, body = httpCall(
		t, client, http.MethodGet, server.URL+"/files/file.txt", "",
		map[string]string{"Range": "bytes=2-5"},
	)
	if status != http.StatusPartialContent || string(body) != "2345" ||
		header.Get("Content-Range") != "bytes 2-5/10" {
		t.Fatalf("storage range = %d %q %q", status, body, header.Get("Content-Range"))
	}
	status, _, body = httpCall(
		t, client, http.MethodGet,
		server.URL+"/api/sources/photos/photo.jpg", "",
		map[string]string{"Range": "bytes=abc"},
	)
	if status != http.StatusOK || !bytes.Equal(body, sourceJPEG) {
		t.Fatalf("malformed source range = %d %q", status, body)
	}

	status, header, body = httpCall(
		t, client, http.MethodHead, server.URL+"/files/file.txt", "", nil,
	)
	if status != http.StatusOK || len(body) != 0 || header.Get("Content-Length") != "10" {
		t.Fatalf("storage HEAD = %d %q length %q", status, body, header.Get("Content-Length"))
	}

	status, _, body = httpCall(
		t, client, http.MethodGet, server.URL+"/view/files/file.txt", "", nil,
	)
	if status != http.StatusOK || string(body) != "0123456789" {
		t.Fatalf("client-side view file = %d %q", status, body)
	}
}

func TestStorageFilesRevalidate(t *testing.T) {
	gallery := newHTTPTestGallery(t, "")
	server := startHTTPTestGallery(t, gallery)
	client := server.Client()
	file := filepath.Join(gallery.storage, "file.txt")
	for _, route := range []string{"/files/file.txt", "/view/files/file.txt"} {
		status, header, body := httpCall(t, client, http.MethodGet, server.URL+route, "", nil)
		etag := header.Get("ETag")
		if status != http.StatusOK || string(body) != "0123456789" || etag == "" ||
			header.Get("Cache-Control") != "public, no-cache" {
			t.Fatalf("%s = %d %q %v", route, status, body, header)
		}
		status, _, body = httpCall(
			t, client, http.MethodGet, server.URL+route, "", map[string]string{"If-None-Match": etag},
		)
		if status != http.StatusNotModified || len(body) != 0 {
			t.Fatalf("%s with its ETag = %d %q", route, status, body)
		}
		if err := os.WriteFile(file, []byte("abcdefghij"), 0o600); err != nil {
			t.Fatal(err)
		}
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(file, later, later); err != nil {
			t.Fatal(err)
		}
		status, header, body = httpCall(
			t, client, http.MethodGet, server.URL+route, "", map[string]string{"If-None-Match": etag},
		)
		if status != http.StatusOK || string(body) != "abcdefghij" || header.Get("ETag") == etag {
			t.Fatalf("%s after a rewrite = %d %q %v", route, status, body, header)
		}
		if err := os.WriteFile(file, []byte("0123456789"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHTTPRejectsTraversalSymlinksMethodsAndUnknownAPIs(t *testing.T) {
	gallery := newHTTPTestGallery(t, "")
	if err := os.Symlink(
		filepath.Join(gallery.outside, "secret.js"),
		filepath.Join(gallery.source, "escape.jpg"),
	); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(
		filepath.Join(gallery.outside, "secret.js"),
		filepath.Join(gallery.storage, "escape.txt"),
	); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(
		filepath.Join(gallery.outside, "secret.js"),
		filepath.Join(gallery.webapp, "escape.js"),
	); err != nil {
		t.Fatal(err)
	}
	server := startHTTPTestGallery(t, gallery)
	client := server.Client()

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/api/sources/photos/%2e%2e/secret.js", http.StatusNotFound},
		{http.MethodGet, "/api/sources/photos/escape.jpg", http.StatusNotFound},
		{http.MethodGet, "/files/escape.txt", http.StatusNotFound},
		{http.MethodGet, "/escape.js", http.StatusNotFound},
		{http.MethodPost, "/api/database.json", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/sources/photos/photo.jpg", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/not-real", http.StatusNotFound},
		{http.MethodGet, "/plugins/missing.js", http.StatusNotFound},
	}
	for _, test := range cases {
		status, header, body := httpCall(
			t, client, test.method, server.URL+test.path, "", nil,
		)
		if status != test.want || !strings.Contains(header.Get("Content-Type"), "application/json") {
			t.Errorf("%s %s = %d %q %s", test.method, test.path, status, header.Get("Content-Type"), body)
		}
		if strings.Contains(string(body), "<!DOCTYPE html>") {
			t.Errorf("%s %s returned the SPA", test.method, test.path)
		}
		if test.want == http.StatusMethodNotAllowed && header.Get("Allow") == "" {
			t.Errorf("%s %s lacks Allow", test.method, test.path)
		}
	}
}

func TestHTTPSourceFilesAreNotSharedCacheableWithUsers(t *testing.T) {
	gallery := newHTTPTestGallery(t,
		"server:\n  auth:\n    users: [{username: a, password: '{PLAIN}b'}]\n")
	server := startHTTPTestGallery(t, gallery)
	status, header, _ := httpCall(
		t, server.Client(), http.MethodGet, server.URL+"/api/sources/photos/photo.jpg", "",
		basicHeader("a:b"),
	)
	if status != http.StatusOK || header.Get("Cache-Control") != "private, max-age=7200" {
		t.Fatalf("source file = %d %v", status, header)
	}
}

func TestHTTPPreflightIsGatedAndCompressionFollowsAccept(t *testing.T) {
	gallery := newHTTPTestGallery(t,
		"server:\n  auth:\n    users: [{username: a, password: '{PLAIN}b'}]\n"+
			"    rules: [{type: deny, value: all}]\n",
	)
	server := startHTTPTestGallery(t, gallery)
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}

	status, header, _ := httpCall(
		t, client, http.MethodOptions, server.URL+"/api/database.json", "",
		map[string]string{
			"Origin":                         "https://example.test",
			"Access-Control-Request-Headers": "Authorization, Content-Type",
		},
	)
	if status != http.StatusUnauthorized || header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("preflight = %d, headers = %v", status, header)
	}

	auth := basicHeader("a:b")
	auth["Accept-Encoding"] = "gzip"
	auth["Origin"] = "https://example.test"
	status, header, body := httpCall(
		t, client, http.MethodGet, server.URL+"/api/database.json", "", auth,
	)
	if status != http.StatusOK || header.Get("Content-Encoding") != "gzip" ||
		header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("gzip response = %d, headers = %v", status, header)
	}
	reader, err := gzip.NewReader(strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) < 1024 || !json.Valid(decoded) {
		t.Fatalf("decoded database is invalid: %d bytes", len(decoded))
	}

	auth["X-No-Compression"] = "true"
	status, header, body = httpCall(
		t, client, http.MethodGet, server.URL+"/api/database.json", "", auth,
	)
	if status != http.StatusOK || header.Get("Content-Encoding") != "" || !json.Valid(body) {
		t.Fatalf("uncompressed response = %d, headers = %v", status, header)
	}
}

func TestHTTPEventStreamKeepsDefaultMessagesUncompressed(t *testing.T) {
	gallery := newHTTPTestGallery(t, "")
	server := startHTTPTestGallery(t, gallery)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(
		ctx, http.MethodGet, server.URL+"/api/events/stream", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Accept-Encoding", "gzip")
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	// Test cleanup cannot affect the assertion.
	defer response.Body.Close() //nolint:errcheck
	if response.StatusCode != http.StatusOK ||
		response.Header.Get("Content-Encoding") != "none" ||
		response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("stream = %d, headers = %v", response.StatusCode, response.Header)
	}
	reader := bufio.NewReader(response.Body)
	var received strings.Builder
	for !strings.Contains(received.String(), `data: {"type":"server","action":"databaseReloaded"}`) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		received.WriteString(line)
	}
	for _, expected := range []string{
		"event: hello\ndata: {}\n\n",
		`data: {"type":"pong"}`,
		`data: {"type":"server","action":"databaseReloaded"}`,
	} {
		if !strings.Contains(received.String(), expected) {
			t.Fatalf("stream lacks %q: %s", expected, received.String())
		}
	}
}

func TestHTTPPrefixWorksMountedAndStripped(t *testing.T) {
	gallery := newHTTPTestGallery(t, "server: {prefix: /gallery}\n")
	server := startHTTPTestGallery(t, gallery)
	client := *server.Client()
	client.Timeout = 2 * time.Second
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}
	for _, prefix := range []string{"", "/gallery"} {
		status, _, body := httpCall(
			t, &client, http.MethodGet,
			server.URL+prefix+"/api/sources", "", nil,
		)
		if status != http.StatusOK ||
			string(body) != "{\"data\":[{\"indexName\":\"photos\",\"downloadable\":true}]}\n" {
			t.Errorf("source listing at %q = %d %s", prefix, status, body)
		}
		status, header, body := httpCall(
			t, &client, http.MethodGet,
			server.URL+prefix+"/api/sources/photos/photo.jpg", "", nil,
		)
		if status != http.StatusOK || !bytes.Equal(body, sourceJPEG) ||
			header.Get("Content-Type") != "image/jpeg" {
			t.Errorf("source at %q = %d %q %v", prefix, status, body, header)
		}
		status, _, body = httpCall(
			t, &client, http.MethodGet,
			server.URL+prefix+"/api/database.json", "", nil,
		)
		if status != http.StatusOK || !json.Valid(body) {
			t.Errorf("database at %q = %d %s", prefix, status, body)
		}
		status, header, body = httpCall(
			t, &client, http.MethodGet, server.URL+prefix+"/", "", nil,
		)
		if status != http.StatusOK || header.Get("Location") != "" ||
			!strings.Contains(string(body), `<base href="/gallery/">`) {
			t.Errorf("page at %q = %d %s", prefix, status, body)
		}
		status, _, body = httpCall(
			t, &client, http.MethodGet,
			server.URL+prefix+"/assets/app.js", "", nil,
		)
		if status != http.StatusOK || !strings.Contains(string(body), "reveries") {
			t.Errorf("asset at %q = %d %s", prefix, status, body)
		}
	}
}

func TestHTTPBasePathDoesNotMountRoutes(t *testing.T) {
	gallery := newHTTPTestGallery(t, "server: {basePath: /external}\n")
	server := startHTTPTestGallery(t, gallery)
	status, _, body := httpCall(
		t, server.Client(), http.MethodGet, server.URL+"/api/database.json", "", nil,
	)
	if status != http.StatusOK || !json.Valid(body) {
		t.Fatalf("database = %d %s", status, body)
	}
	status, _, body = httpCall(
		t, server.Client(), http.MethodGet, server.URL+"/", "", nil,
	)
	if status != http.StatusOK || !strings.Contains(string(body), `<base href="/external/">`) {
		t.Fatalf("page = %d %s", status, body)
	}
}

// The ambiguous Terms grammar makes the parse states of a long query grow
// faster than its length, so a query past the state limit is refused.
func TestALongQueryIsBoundedInTimeAndMemory(t *testing.T) {
	routes := newRoutes(t, "")
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	recorder := call{path: "/api/database.json?q=" + strings.Repeat("a+", 400), peer: loopback}.serve(routes)
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	if allocated := (after.TotalAlloc - before.TotalAlloc) >> 20; elapsed > time.Second || allocated > 64 {
		t.Errorf("an 800-byte query took %v and allocated %d MiB", elapsed, allocated)
	}
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "query too complex") {
		t.Errorf("an 800-byte query = %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestTheMCPSearchRefusesAQueryTooComplex(t *testing.T) {
	server := httptest.NewServer(newRoutes(t, ""))
	defer server.Close()
	result := mcpTool(t, server, "", "", "search", map[string]any{"query": strings.Repeat("a ", 400)})
	if !result.IsError || len(result.Content) != 1 || !strings.Contains(result.Content[0].Text, "query too complex") {
		t.Errorf("search = %+v", result)
	}
}

// A value that starts with a digit lexes as one token, so a list of them has
// one parse.
func TestAFourKiBListIsAnswered(t *testing.T) {
	ids := []string{}
	for index := 0; len(ids) < 100; index++ {
		id := fmt.Sprintf("%x", sha1.Sum([]byte(strconv.Itoa(index))))
		if id[0] <= '9' {
			ids = append(ids, id)
		}
	}
	text := "tags in (" + strings.Join(ids, ",") + ")"
	recorder := call{path: "/api/database.json?q=" + url.QueryEscape(text), peer: loopback}.serve(newRoutes(t, ""))
	if len(text) < 4096 || recorder.Code != http.StatusOK {
		t.Errorf("a %d-byte list = %d %s", len(text), recorder.Code, recorder.Body.String())
	}
}

// The unauthenticated /ready probe answers with the reload error, which names
// the absolute database path and the parse failure.
func TestReadyDoesNotRevealPaths(t *testing.T) {
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(fixture, "database.db"))
	if err != nil {
		t.Fatal(err)
	}
	web := t.TempDir()
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", web)
	database := filepath.Join(t.TempDir(), "database.db")
	if err := os.WriteFile(database, data, 0o600); err != nil {
		t.Fatal(err)
	}
	gallery, err := loadGallery(writeConfig(t, "database: {file: "+database+"}\n"+
		"storage: {dir: "+filepath.Join(fixture, "storage")+"}\n"+withUsers))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(database, []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The failed reload is the state under test.
	_ = gallery.reload()
	recorder := call{path: "/ready", peer: remote}.serve(gallery.routes())
	if recorder.Code != http.StatusServiceUnavailable || strings.Contains(recorder.Body.String(), database) {
		t.Errorf("unauthenticated /ready: %d %s", recorder.Code, recorder.Body.String())
	}
}

// An unclean path is a 404: the ServeMux cleaning 307 would be built after the
// prefix was stripped, so its Location would leave the prefix.
func TestACleaningRedirectKeepsThePrefix(t *testing.T) {
	routes := newRoutes(t, withUsers+"  prefix: /reveries\n")
	recorder := call{path: "/reveries/files//x.jpg", peer: remote}.serve(routes)
	location := recorder.Header().Get("Location")
	if recorder.Code != http.StatusNotFound || location != "" {
		t.Errorf("status %d Location %q, want 404 without a Location", recorder.Code, location)
	}
}

// A zero suffix length passes isByteRangeSpec, and net/http answers 206 with
// an empty inverted Content-Range instead of 416.
func TestAZeroSuffixRangeIsUnsatisfiable(t *testing.T) {
	headers := map[string]string{"Range": "bytes=-0"}
	recorder := call{path: "/files/" + previewPath, peer: loopback, headers: headers}.serve(newRoutes(t, ""))
	if recorder.Code != http.StatusRequestedRangeNotSatisfiable ||
		recorder.Header().Get("Content-Range") != "bytes */3230" {
		t.Errorf("status %d Content-Range %q, want 416 bytes */3230", recorder.Code, recorder.Header().Get("Content-Range"))
	}
}

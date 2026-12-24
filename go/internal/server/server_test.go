package server

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/common"
)

func TestDefaultIPWhitelistRulesAllowLoopback(t *testing.T) {
	rules := CompileRules(DefaultIPWhitelistRules())

	allowed := []string{"127.0.0.1", "127.1.2.3", "::ffff:127.0.0.1"}
	for _, ip := range allowed {
		if !IsWhitelistIP(rules, ip) {
			t.Errorf("%s denied by the default rules", ip)
		}
	}

	denied := []string{"8.8.8.8", "10.0.0.1", "192.168.1.5", "0.0.0.0"}
	for _, ip := range denied {
		if IsWhitelistIP(rules, ip) {
			t.Errorf("%s allowed by the default rules", ip)
		}
	}
}

func TestCompileRulesBuildsNetworkPrefixes(t *testing.T) {
	tests := []struct {
		value  string
		prefix float64
		mask   float64
	}{
		{value: "127/8", prefix: 2130706432, mask: -16777216},
		{value: "10/8", prefix: 167772160, mask: -16777216},
		{value: "10.0/16", prefix: 167772160, mask: -65536},
		{value: "192.168.1.0/24", prefix: -1062731520, mask: -256},
		{value: "127.0.0.1", prefix: 2130706433, mask: math.MaxUint32},
		{value: "localhost", prefix: 2130706432, mask: -16777216},
		// A mask of zero shifts by 32, which the shift count mask turns into
		// no shift at all, so the mask stays -1 rather than becoming 0.
		{value: "1/0", prefix: 16777216, mask: -1},
		{value: "unknown", prefix: 0, mask: -1},
		{value: "all", prefix: 0, mask: -1},
	}

	for _, test := range tests {
		compiled := CompileRules([]Rule{{Type: "allow", Value: test.value}})
		if len(compiled) != 1 {
			t.Fatalf("%s: compiled %d rules", test.value, len(compiled))
		}
		if compiled[0].NetworkPrefix != test.prefix {
			t.Errorf("%s: prefix = %v, want %v",
				test.value, compiled[0].NetworkPrefix, test.prefix)
		}
		if compiled[0].NetworkMask != test.mask {
			t.Errorf("%s: mask = %v, want %v",
				test.value, compiled[0].NetworkMask, test.mask)
		}
	}
}

func TestIsWhitelistIPUsesTheFirstMatchingRule(t *testing.T) {
	tests := []struct {
		label string
		rules []Rule
		ip    string
		want  bool
	}{
		{
			label: "first rule wins over a later allow",
			rules: []Rule{{"deny", "10/8"}, {"allow", "all"}},
			ip:    "10.0.0.1",
		},
		{
			label: "a later allow still applies to other addresses",
			rules: []Rule{{"deny", "10/8"}, {"allow", "all"}},
			ip:    "8.8.8.8",
			want:  true,
		},
		{
			label: "an empty rule set allows everything",
			ip:    "8.8.8.8",
			want:  true,
		},
		{
			label: "an unmatched address is allowed",
			rules: []Rule{{"deny", "10/8"}},
			ip:    "8.8.8.8",
			want:  true,
		},
		{
			label: "a subnet rule matches inside its range",
			rules: []Rule{{"allow", "192.168.1.0/24"}, {"deny", "all"}},
			ip:    "192.168.1.200",
			want:  true,
		},
		{
			label: "a subnet rule rejects outside its range",
			rules: []Rule{{"allow", "192.168.1.0/24"}, {"deny", "all"}},
			ip:    "192.168.2.200",
		},
		{
			label: "the ipv4 mapped prefix is stripped",
			rules: []Rule{{"allow", "10/8"}, {"deny", "all"}},
			ip:    "::ffff:10.1.2.3",
			want:  true,
		},
		{
			// An address that is not four parts becomes false, which compares
			// as the zero address.
			label: "an unparsable address matches the zero network",
			rules: []Rule{{"allow", "0/0"}},
			ip:    "not-an-ip",
			want:  true,
		},
		{
			label: "an unparsable address is denied by a loopback rule",
			rules: []Rule{{"allow", "127/8"}, {"deny", "all"}},
			ip:    "not-an-ip",
		},
	}

	for _, test := range tests {
		rules := CompileRules(test.rules)
		if got := IsWhitelistIP(rules, test.ip); got != test.want {
			t.Errorf("%s: IsWhitelistIP(%q) = %v, want %v",
				test.label, test.ip, got, test.want)
		}
	}
}

func TestIPToIntRejectsMalformedAddresses(t *testing.T) {
	if _, ok := ipToInt("1.2.3"); ok {
		t.Error("three part address accepted")
	}
	if _, ok := ipToInt("1.2.3.4.5"); ok {
		t.Error("five part address accepted")
	}

	value, ok := ipToInt("0.0.1.0")
	if !ok || value != 256 {
		t.Errorf("0.0.1.0 = %v/%v, want 256", value, ok)
	}
	value, _ = ipToInt("255.255.255.255")
	if value != 4294967295 {
		t.Errorf("255.255.255.255 = %v, want 4294967295", value)
	}

	// A non numeric part poisons the whole address.
	if value, _ := ipToInt("1.x.3.4"); !math.IsNaN(value) {
		t.Errorf("1.x.3.4 = %v, want NaN", value)
	}
}

func TestMaskToIntMasksTheShiftCount(t *testing.T) {
	tests := []struct {
		mask float64
		want float64
	}{
		{mask: 0, want: -1},
		{mask: 1, want: -2147483648},
		{mask: 8, want: -16777216},
		{mask: 16, want: -65536},
		{mask: 24, want: -256},
		{mask: 32, want: -1},
		{mask: 33, want: -1},
		{mask: 99, want: -1},
	}

	for _, test := range tests {
		if got := maskToInt(test.mask); got != test.want {
			t.Errorf("maskToInt(%v) = %v, want %v", test.mask, got, test.want)
		}
	}
}

func TestPublicURLDropsASingleTrailingSlash(t *testing.T) {
	tests := []struct {
		request MetaRequest
		want    string
	}{
		{
			request: MetaRequest{Protocol: "http", Host: "localhost:3000"},
			want:    "http://localhost:3000",
		},
		{
			request: MetaRequest{Protocol: "http", Host: "localhost:3000", BasePath: "/gallery/"},
			want:    "http://localhost:3000/gallery",
		},
		{
			request: MetaRequest{PublicURL: "https://gallery.example.com/"},
			want:    "https://gallery.example.com",
		},
		{
			request: MetaRequest{PublicURL: "https://gallery.example.com"},
			want:    "https://gallery.example.com",
		},
		{
			request: MetaRequest{PublicURL: "/"},
			want:    "/",
		},
	}

	for _, test := range tests {
		if got := PublicURL(test.request); got != test.want {
			t.Errorf("PublicURL(%+v) = %q, want %q", test.request, got, test.want)
		}
	}
}

func TestIsShareIDAcceptsWordIdsOfFourToFortyCharacters(t *testing.T) {
	valid := []string{"abcd", "0123456", strings.Repeat("a", 40)}
	for _, id := range valid {
		if !IsShareID(id) {
			t.Errorf("%q rejected", id)
		}
	}
	invalid := []string{"", "abc", strings.Repeat("a", 41), "a-b-c", "ab cd", "a/b"}
	for _, id := range invalid {
		if IsShareID(id) {
			t.Errorf("%q accepted", id)
		}
	}
}

func TestSocialMetaTagsTakesTheLargestImagePreview(t *testing.T) {
	entry := MetaEntry{
		ID:       "0123456789",
		Files:    []string{"holiday/beach.jpg"},
		Previews: []string{"a-image-preview-800.jpg", "b-image-preview-1920.jpg", "c-image-preview-320.jpg", "d-video-preview.mp4"},
		Width:    "4032",
		Height:   "3024",
	}
	tags := SocialMetaTags(entry, MetaRequest{Protocol: "http", Host: "host"})

	if !strings.Contains(tags, "/files/b-image-preview-1920.jpg") {
		t.Errorf("tags = %q, want the largest image preview", tags)
	}
	if !strings.Contains(tags, `og:title" content="beach.jpg"`) {
		t.Error("title was not reduced to the file name")
	}
	if !strings.Contains(tags, `og:image:width" content="4032"`) {
		t.Error("width tag does not carry the entry width")
	}
	if !strings.Contains(tags, `og:image:height" content="3024"`) {
		t.Error("height tag does not carry the entry height")
	}
	if !strings.Contains(tags, `og:url" content="http://host/view/0123456"`) {
		t.Error("share url does not use the seven character id")
	}
}

func TestSocialMetaTagsDescribesOnlyTheSetSettings(t *testing.T) {
	entry := MetaEntry{ID: "abcd", Model: "Pixel 8", ISO: "400", FocalLength: "27"}
	tags := SocialMetaTags(entry, MetaRequest{Protocol: "http", Host: "host"})

	want := `og:description" content="Pixel 8 | ISO/400 | 27mm"`
	if !strings.Contains(tags, want) {
		t.Errorf("tags = %q, want %q", tags, want)
	}

	empty := SocialMetaTags(MetaEntry{ID: "abcd"}, MetaRequest{})
	if !strings.Contains(empty, `og:description" content=""`) {
		t.Error("an entry without settings should describe nothing")
	}
	if !strings.Contains(empty, `og:title" content="Photo"`) {
		t.Error("an entry without files should fall back to Photo")
	}
}

func TestInjectSocialMetaTagsNeedsAHead(t *testing.T) {
	body := "<html><head></head><body></body></html>"
	injected := InjectSocialMetaTags(body, "  <meta>\n")
	if !strings.Contains(injected, "  <meta>\n</head>") {
		t.Errorf("injected = %q", injected)
	}

	headless := "<html><body></body></html>"
	if got := InjectSocialMetaTags(headless, "  <meta>\n"); got != headless {
		t.Errorf("body without a head was modified: %q", got)
	}
}

func TestWebappHeadersDisableCaching(t *testing.T) {
	headers := WebappHeaders()
	want := [][2]string{
		{"Content-Type", "text/html; charset=utf-8"},
		{"Cache-Control", "no-store, no-cache"},
		{"Content-Security-Policy", webappPolicy},
	}
	if len(headers) != len(want) {
		t.Fatalf("headers = %v", headers)
	}
	for index, header := range headers {
		if header != want[index] {
			t.Errorf("header %d = %v, want %v", index, header, want[index])
		}
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	handler := SecurityHeaders(http.NotFoundHandler())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/anything", nil))
	want := map[string]string{
		"X-Content-Type-Options":     "nosniff",
		"Referrer-Policy":            "strict-origin-when-cross-origin",
		"Cross-Origin-Opener-Policy": "same-origin",
		"Permissions-Policy":         "camera=(), microphone=(), geolocation=()",
	}
	for name, value := range want {
		if got := response.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
}

func TestInjectWebappRewritesTheBaseTag(t *testing.T) {
	page := `<html><head><base href="/">` +
		`<script id="gallery" type="application/json">{}</script></head><body></body></html>`

	tests := []struct {
		label    string
		state    WebappState
		contains []string
		absent   []string
	}{
		{
			label:    "a root base path is left alone",
			state:    WebappState{BasePath: "/", SerializedState: "{}"},
			contains: []string{`<base href="/">`, `<script id="gallery" type="application/json">{}</script>`},
			absent:   []string{"remote-console"},
		},
		{
			label:    "an empty base path is left alone",
			state:    WebappState{SerializedState: "{}"},
			contains: []string{`<base href="/">`},
		},
		{
			label:    "a sub path is written into the base tag",
			state:    WebappState{BasePath: "/gallery/", SerializedState: "{}"},
			contains: []string{`<base href="/gallery/">`},
			absent:   []string{`<base href="/">`},
		},
		{
			label: "the remote console is injected before the head closes",
			state: WebappState{
				BasePath: "/", InjectRemoteConsole: true, SerializedState: "{}",
			},
			contains: []string{`<script src="remote-console.js"></script></head>`},
		},
		{
			label: "the state replaces the placeholder",
			state: WebappState{
				BasePath: "/", SerializedState: `{"entries":[]}`,
			},
			contains: []string{`<script id="gallery" type="application/json">{"entries":[]}</script>`},
		},
		{
			label:    "a null state is written verbatim",
			state:    WebappState{BasePath: "/", SerializedState: "null"},
			contains: []string{`<script id="gallery" type="application/json">null</script>`},
		},
	}

	for _, test := range tests {
		html := InjectWebapp(page, test.state)
		for _, fragment := range test.contains {
			if !strings.Contains(html, fragment) {
				t.Errorf("%s: %q missing from %q", test.label, fragment, html)
			}
		}
		for _, fragment := range test.absent {
			if strings.Contains(html, fragment) {
				t.Errorf("%s: %q should be gone from %q", test.label, fragment, html)
			}
		}
	}
}

func TestInjectWebappReplacesOnlyTheFirstOccurrence(t *testing.T) {
	page := `<base href="/"><base href="/">`
	html := InjectWebapp(page, WebappState{BasePath: "/gallery/"})
	want := `<base href="/gallery/"><base href="/">`
	if html != want {
		t.Errorf("html = %q, want %q", html, want)
	}
}

func TestDownloadableSourcesStripTheIndexExtension(t *testing.T) {
	sources := []Source{
		{Index: "/cfg/photos.idx", Dir: "/data/photos", Downloadable: true},
		{Index: "/cfg/offline.idx", Dir: "/data/offline", Downloadable: true, Offline: true},
		{Index: "/cfg/private.idx", Dir: "/data/private"},
		{Index: "/cfg/archive.tar.idx", Dir: "/data/archive", Downloadable: true},
		{Index: "noext", Dir: "/data/plain", Downloadable: true},
	}

	downloadable := DownloadableSources(sources)
	want := []DownloadableSource{
		{IndexName: "photos", Dir: "/data/photos"},
		{IndexName: "archive.tar", Dir: "/data/archive"},
		{IndexName: "noext", Dir: "/data/plain"},
	}
	if len(downloadable) != len(want) {
		t.Fatalf("downloadable = %v, want %v", downloadable, want)
	}
	for index, source := range downloadable {
		if source != want[index] {
			t.Errorf("source %d = %v, want %v", index, source, want[index])
		}
	}
}

func TestErrorBodyKeepsFieldOrderAndRawCharacters(t *testing.T) {
	tests := []struct {
		code    int
		message string
		want    string
	}{
		{
			code: 404, message: "File not found",
			want: `{"error":{"code":404,"message":"File not found"}}`,
		},
		{
			code: 405, message: "Method is not allowed",
			want: `{"error":{"code":405,"message":"Method is not allowed"}}`,
		},
		{
			code: 404, message: "",
			want: `{"error":{"code":404,"message":""}}`,
		},
		{
			// JSON.stringify leaves angle brackets and ampersands alone.
			code: 400, message: "a < b & c > d",
			want: `{"error":{"code":400,"message":"a < b & c > d"}}`,
		},
		{
			code: 400, message: `quote " and \ backslash`,
			want: `{"error":{"code":400,"message":"quote \" and \\ backslash"}}`,
		},
	}

	for _, test := range tests {
		body, err := ErrorBody(test.code, test.message)
		if err != nil {
			t.Errorf("ErrorBody(%d, %q) returned %v", test.code, test.message, err)
			continue
		}
		if body != test.want {
			t.Errorf("ErrorBody(%d, %q) = %s, want %s",
				test.code, test.message, body, test.want)
		}
	}
}

func TestParseIntJSStopsAtTheFirstNonDigit(t *testing.T) {
	tests := []struct {
		value any
		want  float64
		ok    bool
	}{
		{value: "0", ok: true},
		{value: "42", want: 42, ok: true},
		{value: "  42  ", want: 42, ok: true},
		{value: "+7", want: 7, ok: true},
		{value: "-7", want: -7, ok: true},
		{value: "12abc", want: 12, ok: true},
		{value: "3.9", want: 3, ok: true},
		{value: "1e3", want: 1, ok: true},
		// Radix ten stops at the x.
		{value: "0x10", want: 0, ok: true},
		{value: "abc"},
		{value: ""},
		{value: " "},
		{value: nil},
		{value: []any{}},
		{value: []any{"7"}, want: 7, ok: true},
		{value: []any{"7", "8"}, want: 7, ok: true},
		{value: true},
		{value: float64(5), want: 5, ok: true},
		{value: 5.9, want: 5, ok: true},
		// String conversion runs first, so a large float parses its mantissa.
		{value: 1e21, want: 1, ok: true},
	}

	for _, test := range tests {
		got, ok := ParseIntJS(test.value)
		if ok != test.ok {
			t.Errorf("ParseIntJS(%v) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("ParseIntJS(%v) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestSanitizeIntClampsIntoRange(t *testing.T) {
	tests := []struct {
		value    any
		min      float64
		max      float64
		fallback float64
		want     float64
	}{
		{value: "50", max: 10, want: 10},
		{value: "-50", min: 5, max: 10, want: 5},
		{value: "x", min: 5, max: 10, fallback: 7, want: 7},
		{value: "5", max: 100, want: 5},
		// A range with the minimum above the maximum still applies the
		// minimum last.
		{value: "5", min: 10, max: 0, want: 10},
	}

	for _, test := range tests {
		got := SanitizeInt(test.value, test.min, test.max, test.fallback)
		if got != test.want {
			t.Errorf("SanitizeInt(%v, %v, %v, %v) = %v, want %v",
				test.value, test.min, test.max, test.fallback, got, test.want)
		}
	}
}

func TestDatabasePageOfDefaultsToTheWholeDatabase(t *testing.T) {
	page := DatabasePageOf(nil, nil, 100)
	if page.Offset != 0 || page.Limit != 100 {
		t.Errorf("default page = %+v, want the whole database", page)
	}

	clamped := DatabasePageOf("200", "500", 100)
	if clamped.Offset != 100 || clamped.Limit != 100 {
		t.Errorf("clamped page = %+v", clamped)
	}

	// An unparsable limit falls back to the whole database, not to ten.
	fallback := DatabasePageOf("x", "x", 100)
	if fallback.Offset != 0 || fallback.Limit != 100 {
		t.Errorf("fallback page = %+v", fallback)
	}

	small := DatabasePageOf("0", "-1", 5)
	if small.Limit != 5 {
		t.Errorf("small page limit = %v, want the minimum of ten and the length", small.Limit)
	}
}

func TestIsByteRangeSpecAcceptsOnlyWellFormedRanges(t *testing.T) {
	valid := []string{
		"bytes=0-1", "bytes=2-", "bytes=-2", "bytes=0-", "bytes=1-1",
		"bytes=0-99", "bytes=99-100", "bytes=0-1,3-4", "bytes=0-1, 3-4",
	}
	for _, header := range valid {
		if !isByteRangeSpec(header) {
			t.Errorf("%q rejected", header)
		}
	}

	// A malformed header is ignored by the route, which then sends the whole
	// file rather than reporting an unsatisfiable range.
	invalid := []string{
		"bytes=abc", "items=0-1", "bytes=", "bytes=-", "0-1", "",
		"bytes=1", "bytes=a-b", "bytes=0-1,abc",
	}
	for _, header := range invalid {
		if isByteRangeSpec(header) {
			t.Errorf("%q accepted", header)
		}
	}
}

func TestServeOpenFileAnswersRanges(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(file, []byte("jpeg"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	handle, info, err := OpenRegularFileInRoot(dir, "photo.jpg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := handle.Close(); err != nil {
			t.Error(err)
		}
	})

	tests := []struct {
		label        string
		rangeHeader  string
		status       int
		body         string
		contentRange string
	}{
		{label: "no range", status: 200, body: "jpeg"},
		{label: "leading", rangeHeader: "bytes=0-1", status: 206, body: "jp", contentRange: "bytes 0-1/4"},
		{label: "trailing", rangeHeader: "bytes=2-", status: 206, body: "eg", contentRange: "bytes 2-3/4"},
		{label: "suffix", rangeHeader: "bytes=-2", status: 206, body: "eg", contentRange: "bytes 2-3/4"},
		{
			label: "unsatisfiable", rangeHeader: "bytes=99-100", status: 416,
			body: "", contentRange: "bytes */4",
		},
		{label: "malformed is ignored", rangeHeader: "bytes=abc", status: 200, body: "jpeg"},
		{label: "unknown unit is ignored", rangeHeader: "items=0-1", status: 200, body: "jpeg"},
	}

	for _, test := range tests {
		request := httptest.NewRequest(http.MethodGet, "/photo.jpg", nil)
		if test.rangeHeader != "" {
			request.Header.Set("Range", test.rangeHeader)
		}

		response := httptest.NewRecorder()
		ServeOpenFile(response, request, handle, info)

		if response.Code != test.status {
			t.Errorf("%s: status = %d, want %d", test.label, response.Code, test.status)
		}
		if body := response.Body.String(); body != test.body {
			t.Errorf("%s: body = %q, want %q", test.label, body, test.body)
		}
		if got := response.Header().Get("Content-Range"); got != test.contentRange {
			t.Errorf("%s: content range = %q, want %q", test.label, got, test.contentRange)
		}
		if response.Header().Get("Accept-Ranges") != "bytes" {
			t.Errorf("%s: accept ranges header missing", test.label)
		}
	}
}

func TestQueryContextRequestNamesTheClient(t *testing.T) {
	tests := []struct {
		label   string
		request RequestInfo
		want    PluginRequest
		present bool
	}{
		{
			// A query without a request behind it reports none.
			label:   "no request",
			request: RequestInfo{},
		},
		{
			label:   "a plain request",
			request: RequestInfo{Method: "GET", RemoteAddress: "10.0.0.1"},
			want:    PluginRequest{RemoteAddress: "10.0.0.1", Username: "anonymous"},
			present: true,
		},
		{
			label:   "a named user",
			request: RequestInfo{Method: "GET", RemoteAddress: "10.0.0.1", Username: "alice"},
			want:    PluginRequest{RemoteAddress: "10.0.0.1", Username: "alice"},
			present: true,
		},
		{
			label:   "no address at all",
			request: RequestInfo{Method: "GET"},
			want:    PluginRequest{Username: "anonymous"},
			present: true,
		},
	}

	for _, test := range tests {
		got, present := QueryContextRequest(test.request)
		if present != test.present {
			t.Errorf("%s: present = %v, want %v", test.label, present, test.present)
			continue
		}
		if !present {
			continue
		}
		if got.RemoteAddress != test.want.RemoteAddress || got.Username != test.want.Username {
			t.Errorf("%s: request = %+v, want %+v", test.label, got, test.want)
		}
	}
}

func TestDatabasePaginatedNeedsAParameter(t *testing.T) {
	if DatabasePaginated(common.Undefined{}, common.Undefined{}) {
		t.Error("a request without parameters asked for a page")
	}
	if DatabasePaginated("", "") {
		t.Error("empty parameters asked for a page")
	}
	if !DatabasePaginated("0", common.Undefined{}) {
		t.Error("an offset did not ask for a page")
	}
	if !DatabasePaginated(common.Undefined{}, "5") {
		t.Error("a limit did not ask for a page")
	}
}

func TestSliceEntriesStaysInsideTheDatabase(t *testing.T) {
	entries := []any{"a", "b", "c", "d", "e"}

	tests := []struct {
		label string
		page  DatabasePage
		want  []any
	}{
		{label: "the first page", page: DatabasePage{Offset: 0, Limit: 2}, want: []any{"a", "b"}},
		{label: "a later page", page: DatabasePage{Offset: 2, Limit: 2}, want: []any{"c", "d"}},
		{label: "past the end", page: DatabasePage{Offset: 10, Limit: 2}, want: []any{}},
		{label: "over the end", page: DatabasePage{Offset: 4, Limit: 5}, want: []any{"e"}},
		{label: "everything", page: DatabasePage{Offset: 0, Limit: 5}, want: entries},
	}

	for _, test := range tests {
		got := SliceEntries(entries, test.page)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: entries = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestDatabaseResponseBodyOrdersItsProperties(t *testing.T) {
	database := &common.JSObject{Properties: []common.Property{
		{Name: "type", Value: "home-gallery/database@1.3.0"},
		{Name: "created", Value: "2026-01-02T03:04:05.000Z"},
	}}
	entries := []any{"a", "b"}

	whole := DatabaseResponseBody(database, entries, DatabasePage{}, false)
	names := []string{}
	for _, property := range whole.Properties {
		names = append(names, property.Name)
	}
	if !reflect.DeepEqual(names, []string{"type", "created", "data"}) {
		t.Errorf("whole body = %v", names)
	}

	// A page names its limit and offset before spreading the database over
	// them, and the entries are written last.
	paged := DatabaseResponseBody(database, entries, DatabasePage{Offset: 1, Limit: 2}, true)
	names = names[:0]
	for _, property := range paged.Properties {
		names = append(names, property.Name)
	}
	if !reflect.DeepEqual(names, []string{"type", "limit", "offset", "created", "data"}) {
		t.Errorf("paged body = %v", names)
	}
}

func TestFilterDatabaseReplacesOnlyTheEntries(t *testing.T) {
	database := &common.JSObject{Properties: []common.Property{
		{Name: "type", Value: "home-gallery/database@1.3.0"},
		{Name: "data", Value: []any{"a", "b"}},
		{Name: "created", Value: "now"},
	}}

	filtered := FilterDatabase(database, []any{"a"})
	names := []string{}
	for _, property := range filtered.Properties {
		names = append(names, property.Name)
	}
	// The entries keep their position rather than moving to the end.
	if !reflect.DeepEqual(names, []string{"type", "data", "created"}) {
		t.Errorf("properties = %v", names)
	}
	if !reflect.DeepEqual(filtered.Properties[1].Value, []any{"a"}) {
		t.Errorf("data = %v", filtered.Properties[1].Value)
	}
}

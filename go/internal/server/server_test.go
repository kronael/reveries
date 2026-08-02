package server

import (
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/common"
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

// The preview comparator subtracts whole regular expression matches, so it is
// always NaN and never reorders. See BUGS.md RV12.
func TestSocialMetaTagsTakesTheLastImagePreview(t *testing.T) {
	entry := MetaEntry{
		ID:       "0123456789",
		Files:    []string{"holiday/beach.jpg"},
		Previews: []string{"a-image-preview-1920.jpg", "b-image-preview-320.jpg", "c-video-preview.mp4"},
		Width:    "4032",
		Height:   "3024",
	}
	tags := SocialMetaTags(entry, MetaRequest{Protocol: "http", Host: "host"})

	if !strings.Contains(tags, "/files/b-image-preview-320.jpg") {
		t.Errorf("tags = %q, want the last image preview", tags)
	}
	if !strings.Contains(tags, `og:title" content="beach.jpg"`) {
		t.Error("title was not reduced to the file name")
	}
	// The width tag carries the height and the height tag the width.
	if !strings.Contains(tags, `og:image:width" content="3024"`) {
		t.Error("width tag does not carry the entry height")
	}
	if !strings.Contains(tags, `og:image:height" content="4032"`) {
		t.Error("height tag does not carry the entry width")
	}
	if !strings.Contains(tags, `og:url" content="http://host/share/0123456"`) {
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

type cacheLog struct {
	messages []string
}

func (log *cacheLog) Trace(message string) {
	log.messages = append(log.messages, "trace: "+message)
}

func (log *cacheLog) Debug(message string) {
	log.messages = append(log.messages, "debug: "+message)
}

func TestQueryTextCacheConvertsEachEntryOnce(t *testing.T) {
	cache := NewQueryTextCache(nil)
	calls := 0
	textFn := cache.TextFn(func(entry *TextEntry) string {
		calls++
		return entry.ID
	})

	first := &TextEntry{ID: "a"}
	second := &TextEntry{ID: "b"}
	for range 3 {
		textFn(first)
		textFn(second)
	}

	if calls != 2 {
		t.Errorf("calls = %d, want one per entry", calls)
	}
	if cache.Size() != 2 {
		t.Errorf("size = %d, want 2", cache.Size())
	}

	// The cache is keyed by identity, so an equal entry is cached separately.
	textFn(&TextEntry{ID: "a"})
	if calls != 3 {
		t.Errorf("calls = %d, want an equal entry to miss the cache", calls)
	}
}

func TestQueryTextCacheClearsOnDatabaseReload(t *testing.T) {
	log := &cacheLog{}
	cache := NewQueryTextCache(log)
	textFn := cache.TextFn(func(entry *TextEntry) string { return entry.ID })
	entry := &TextEntry{ID: "a"}
	textFn(entry)

	cache.HandleServerEvent("somethingElse")
	if cache.Size() != 1 {
		t.Error("an unrelated server event cleared the cache")
	}

	cache.HandleServerEvent("databaseReloaded")
	if cache.Size() != 0 {
		t.Errorf("size = %d, want the cache cleared", cache.Size())
	}
	if len(log.messages) != 1 || log.messages[0] != "trace: Clear query text cache" {
		t.Errorf("messages = %v", log.messages)
	}
}

func TestQueryTextCacheDropsUpdatedEntries(t *testing.T) {
	log := &cacheLog{}
	cache := NewQueryTextCache(log)
	textFn := cache.TextFn(func(entry *TextEntry) string { return entry.ID })

	first := &TextEntry{ID: "a"}
	second := &TextEntry{ID: "b"}
	uncached := &TextEntry{ID: "c"}
	textFn(first)
	textFn(second)

	// An entry that was never cached produces no message at all.
	cache.HandleDatabaseEvent("updateEntries", []*TextEntry{uncached})
	if len(log.messages) != 0 {
		t.Errorf("messages = %v, want none for an uncached entry", log.messages)
	}
	if cache.Size() != 2 {
		t.Errorf("size = %d, want both entries kept", cache.Size())
	}

	cache.HandleDatabaseEvent("updateEntries", []*TextEntry{first, uncached})
	if cache.Size() != 1 {
		t.Errorf("size = %d, want only the updated entry dropped", cache.Size())
	}
	want := "trace: Cleared query text cache for 1 entries"
	if len(log.messages) != 1 || log.messages[0] != want {
		t.Errorf("messages = %v, want [%q]", log.messages, want)
	}

	cache.HandleDatabaseEvent("somethingElse", []*TextEntry{second})
	if cache.Size() != 1 {
		t.Error("an unrelated database event changed the cache")
	}
}

func TestUsesQueryTextCacheOnlyForServerAndCLI(t *testing.T) {
	for _, contextType := range []string{"serverContext", "cliContext"} {
		if !UsesQueryTextCache(contextType) {
			t.Errorf("%s should use the cache", contextType)
		}
	}
	for _, contextType := range []string{"browserContext", "", "server"} {
		if UsesQueryTextCache(contextType) {
			t.Errorf("%s should not use the cache", contextType)
		}
	}
}

func TestWebappHeadersDisableCaching(t *testing.T) {
	headers := WebappHeaders()
	want := [][2]string{
		{"Content-Type", "text/html; charset=utf-8"},
		{"Cache-Control", "no-store, no-cache"},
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

func TestInjectWebappRewritesTheBaseTag(t *testing.T) {
	page := `<html><head><base href="/">` +
		`<script>window.__homeGallery={}</script></head><body></body></html>`

	tests := []struct {
		label    string
		state    WebappState
		contains []string
		absent   []string
	}{
		{
			label:    "a root base path is left alone",
			state:    WebappState{BasePath: "/", SerializedState: "{}"},
			contains: []string{`<base href="/">`, "window.__homeGallery={}"},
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
			contains: []string{`<script src="/remote-console.js"></script></head>`},
		},
		{
			label: "the state replaces the placeholder",
			state: WebappState{
				BasePath: "/", SerializedState: `{"entries":[]}`,
			},
			contains: []string{`window.__homeGallery={"entries":[]}`},
		},
		{
			label:    "a null state is written verbatim",
			state:    WebappState{BasePath: "/", SerializedState: "null"},
			contains: []string{"window.__homeGallery=null"},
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

func TestResolveSourceFileRejectsAndResolves(t *testing.T) {
	sources := []DownloadableSource{{IndexName: "photos", Dir: "/data/photos"}}
	present := func(string) bool { return true }
	absent := func(string) bool { return false }

	if got := ResolveSourceFile(sources, "POST", "/photos/a.jpg", present); got.Status != 405 ||
		got.Message != "Method is not allowed" {
		t.Errorf("POST = %+v", got)
	}
	if got := ResolveSourceFile(sources, "GET", "/unknown/a.jpg", present); got.Status != 404 ||
		got.Message != "File not found" {
		t.Errorf("unknown index = %+v", got)
	}
	if got := ResolveSourceFile(sources, "GET", "/photos", present); got.Status != 404 ||
		got.Message != "File not found" {
		t.Errorf("index without a file = %+v", got)
	}

	missing := ResolveSourceFile(sources, "GET", "/photos/a.jpg", absent)
	if missing.Status != 404 ||
		missing.Message != "File a.jpg for index photos not found" {
		t.Errorf("missing file = %+v", missing)
	}

	found := ResolveSourceFile(sources, "GET", "/photos/sub/a.jpg", present)
	if found.Status != 200 || found.File != "/data/photos/sub/a.jpg" ||
		found.Filename != "sub/a.jpg" || found.IndexName != "photos" {
		t.Errorf("found file = %+v", found)
	}
}

// A resolved path outside the source directory is refused with the same
// message as a missing file. See BUGS.md RV14.
func TestResolveSourceFileRefusesParentSegments(t *testing.T) {
	sources := []DownloadableSource{{IndexName: "photos", Dir: "/data/photos"}}
	present := func(string) bool { return true }

	escaping := []string{
		"/photos/../../etc/passwd",
		"/photos/..",
		"/photos/../photos-other/a.jpg",
	}
	for _, requestPath := range escaping {
		resolved := ResolveSourceFile(sources, "GET", requestPath, present)
		if resolved.Status != 404 {
			t.Errorf("%s: status = %d, want 404", requestPath, resolved.Status)
		}
		if resolved.File != "" {
			t.Errorf("%s: file = %q, want no file", requestPath, resolved.File)
		}
	}

	// Interior traversal that stays inside the directory is still served.
	inside := ResolveSourceFile(sources, "GET", "/photos/sub/../a.jpg", present)
	if inside.Status != 200 || inside.File != "/data/photos/a.jpg" {
		t.Errorf("interior traversal = %+v", inside)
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

func TestIsValidServerEventRequiresATypeAndUserActionTargets(t *testing.T) {
	tests := []struct {
		label string
		event map[string]any
		want  bool
	}{
		{
			label: "a complete user action",
			event: map[string]any{
				"type":      "userAction",
				"targetIds": []any{"a"},
				"actions":   []any{map[string]any{"action": "addTag"}},
			},
			want: true,
		},
		{
			label: "a user action without targets",
			event: map[string]any{"type": "userAction", "targetIds": []any{}, "actions": []any{"a"}},
		},
		{
			label: "a user action without actions",
			event: map[string]any{"type": "userAction", "targetIds": []any{"a"}, "actions": []any{}},
		},
		{
			label: "a user action missing both lists",
			event: map[string]any{"type": "userAction"},
		},
		{
			label: "any other type needs nothing else",
			event: map[string]any{"type": "somethingElse"},
			want:  true,
		},
		{label: "an empty type", event: map[string]any{"type": ""}},
		{label: "no type", event: map[string]any{}},
		{label: "a null type", event: map[string]any{"type": nil}},
		{label: "a zero type", event: map[string]any{"type": float64(0)}},
		{
			label: "a non string type is still accepted",
			event: map[string]any{"type": float64(1)},
			want:  true,
		},
		{
			// The emptiness test reads a length property.
			label: "string lists pass the length test",
			event: map[string]any{"type": "userAction", "targetIds": "ab", "actions": "cd"},
			want:  true,
		},
		{
			label: "an empty string list fails",
			event: map[string]any{"type": "userAction", "targetIds": "", "actions": "cd"},
		},
		{
			label: "a value without a length fails",
			event: map[string]any{"type": "userAction", "targetIds": float64(5), "actions": float64(5)},
		},
	}

	for _, test := range tests {
		if got := IsValidServerEvent(test.event); got != test.want {
			t.Errorf("%s: IsValidServerEvent = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestEventStreamHeadersDisableCachingAndEncoding(t *testing.T) {
	want := [][2]string{
		{"Content-Type", "text/event-stream"},
		{"Connection", "keep-alive"},
		{"Cache-Control", "no-cache"},
		{"Content-Encoding", "none"},
	}
	headers := EventStreamHeaders()
	if len(headers) != len(want) {
		t.Fatalf("headers = %v", headers)
	}
	for index, header := range headers {
		if header != want[index] {
			t.Errorf("header %d = %v, want %v", index, header, want[index])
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

func TestServeSourceFileAnswersRanges(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(file, []byte("jpeg"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			ServeSourceFile(writer, request, file)
		},
	))
	defer server.Close()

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
		request, err := http.NewRequest(http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatalf("%s: %v", test.label, err)
		}
		if test.rangeHeader != "" {
			request.Header.Set("Range", test.rangeHeader)
		}

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("%s: %v", test.label, err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()

		if response.StatusCode != test.status {
			t.Errorf("%s: status = %d, want %d", test.label, response.StatusCode, test.status)
		}
		if string(body) != test.body {
			t.Errorf("%s: body = %q, want %q", test.label, body, test.body)
		}
		if got := response.Header.Get("Content-Range"); got != test.contentRange {
			t.Errorf("%s: content range = %q, want %q", test.label, got, test.contentRange)
		}
		if response.Header.Get("Accept-Ranges") != "bytes" {
			t.Errorf("%s: accept ranges header missing", test.label)
		}
	}
}

func TestResponseCacheKeySeparatesUsers(t *testing.T) {
	anonymous := ResponseCacheKey("/api/database.json", "")
	alice := ResponseCacheKey("/api/database.json", "alice")
	bob := ResponseCacheKey("/api/database.json", "bob")

	if anonymous == alice || alice == bob {
		t.Error("keys are not separated by user")
	}
	if !strings.HasPrefix(anonymous, CacheKeyPrefix) {
		t.Errorf("key = %q, want the cache prefix", anonymous)
	}
	// Every anonymous request shares one entry.
	if anonymous != ResponseCacheKey("/api/database.json", "") {
		t.Error("anonymous keys differ between requests")
	}
	// The query string is part of the url and therefore of the key.
	if ResponseCacheKey("/a?offset=0", "") == ResponseCacheKey("/a?offset=10", "") {
		t.Error("query strings share a key")
	}
}

func TestResponseCacheExpiresEntries(t *testing.T) {
	now := time.Unix(1000, 0)
	cache := NewResponseCache(60, func() time.Time { return now })

	cache.Put("key", "body")
	if body, ok := cache.Get("key"); !ok || body != "body" {
		t.Errorf("get = %q/%v", body, ok)
	}

	now = now.Add(59 * time.Second)
	if _, ok := cache.Get("key"); !ok {
		t.Error("entry expired early")
	}

	now = now.Add(2 * time.Second)
	if _, ok := cache.Get("key"); ok {
		t.Error("entry outlived its duration")
	}
	if cache.Size() != 0 {
		t.Errorf("size = %d, want the expired entry dropped", cache.Size())
	}
}

func TestResponseCacheClearDropsEverything(t *testing.T) {
	cache := NewResponseCache(3600, nil)
	cache.Put("a", "one")
	cache.Put("b", "two")
	if cache.Size() != 2 {
		t.Fatalf("size = %d", cache.Size())
	}

	cache.Clear()
	if cache.Size() != 0 {
		t.Errorf("size = %d, want empty", cache.Size())
	}
	if _, ok := cache.Get("a"); ok {
		t.Error("an entry survived the clear")
	}
}

func TestCacheableStatusAcceptsOnlySuccess(t *testing.T) {
	if !CacheableStatus(200) {
		t.Error("a successful response is not cached")
	}
	for _, status := range []int{201, 204, 304, 400, 404, 500} {
		if CacheableStatus(status) {
			t.Errorf("%d is cached", status)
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
			// A forwarded address wins so a proxied client is named.
			label: "a proxied request",
			request: RequestInfo{
				Method: "GET", ForwardedFor: "203.0.113.5", RemoteAddress: "10.0.0.1",
			},
			want:    PluginRequest{RemoteAddress: "203.0.113.5", Username: "anonymous"},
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

func TestFirstEntriesReturnsTheLeadingEntries(t *testing.T) {
	entries := []any{"a", "b", "c", "d", "e"}
	keep := func(all []any) ([]any, error) { return all, nil }

	tests := []struct {
		label string
		count float64
		want  []any
	}{
		{label: "fewer than held", count: 2, want: []any{"a", "b"}},
		{label: "exactly the size", count: 5, want: entries},
		{label: "more than held", count: 10, want: entries},
		{label: "none at all", count: 0, want: []any{}},
		{label: "a negative count", count: -1, want: []any{}},
	}

	for _, test := range tests {
		got := FirstEntries(entries, test.count, keep)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: entries = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestFirstEntriesHandlesAnEmptyDatabaseAndFailures(t *testing.T) {
	called := false
	empty := FirstEntries(nil, 5, func([]any) ([]any, error) {
		called = true
		return nil, nil
	})
	if len(empty) != 0 {
		t.Errorf("entries = %v, want none", empty)
	}
	// An empty database short circuits before the filter runs.
	if called {
		t.Error("the filter ran for an empty database")
	}

	// A failing filter yields no entries rather than an error.
	failed := FirstEntries([]any{"a"}, 5, func([]any) ([]any, error) {
		return nil, errNoEntries
	})
	if len(failed) != 0 {
		t.Errorf("entries = %v, want none after a failure", failed)
	}
}

var errNoEntries = errors.New("query failed")

// The key carries the moment it was built, so no two calls share one and the
// cache can never be hit. See BUGS.md RV21.
func TestFirstEntriesCacheKeyIsNeverReused(t *testing.T) {
	first := FirstEntriesCacheKey("alice", 10, "1000")
	second := FirstEntriesCacheKey("alice", 10, "1001")
	if first == second {
		t.Error("two keys built at different moments matched")
	}
	if !strings.HasPrefix(first, "firstEntries:alice:10") {
		t.Errorf("key = %q", first)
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

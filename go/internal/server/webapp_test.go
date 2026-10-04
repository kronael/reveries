package server

import (
	"strings"
	"testing"
)

func TestRouterPrefix(t *testing.T) {
	cases := map[string]string{
		"":          "/",
		"/":         "/",
		"gallery":   "/gallery",
		"/gallery":  "/gallery",
		"/gallery/": "/gallery",
		"/a/b/":     "/a/b",
		"//":        "//",
	}
	for prefix, want := range cases {
		if got := RouterPrefix(prefix); got != want {
			t.Errorf("RouterPrefix(%q) = %q, want %q", prefix, got, want)
		}
	}
}

func TestBrowserBasePathKeepsASchemeStart(t *testing.T) {
	cases := map[string]string{
		"":                       "/",
		"gallery":                "/gallery/",
		"/gallery/":              "/gallery/",
		"http://example.com/app": "http://example.com/app/",
	}
	for basePath, want := range cases {
		if got := BrowserBasePath(basePath); got != want {
			t.Errorf("BrowserBasePath(%q) = %q, want %q", basePath, got, want)
		}
	}
}

func TestIsIndexNamesOnlyTheRootPages(t *testing.T) {
	for path, want := range map[string]bool{
		"/": true, "/index.html": true, "/view": false, "/a/index.html": false,
	} {
		if got := IsIndex(path); got != want {
			t.Errorf("IsIndex(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestRelativeBaseResolvesToTheApplicationRoot(t *testing.T) {
	cases := map[string]string{
		"/":             "./",
		"/index.html":   "./",
		"/view":         "./",
		"/view/abc":     "../",
		"/view/abc/":    "../../",
		"/search/a/b/c": "../../../",
	}
	for path, want := range cases {
		if got := RelativeBase(path); got != want {
			t.Errorf("RelativeBase(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestInjectWebappRewritesTheFirstBaseWhateverItHolds(t *testing.T) {
	for _, shipped := range []string{`<base href="/">`, `<base href="./">`} {
		page := shipped + `<base href="/">`
		html := InjectWebapp(page, WebappState{BasePath: "../"})
		want := `<base href="../"><base href="/">`
		if html != want {
			t.Errorf("page %q: html = %q, want %q", page, html, want)
		}
	}
}

func TestInjectWebappInjectsTheConsoleRelative(t *testing.T) {
	html := InjectWebapp("<head></head>", WebappState{
		BasePath: "./", InjectRemoteConsole: true, SerializedState: "{}",
	})
	if !strings.Contains(html, `<script src="remote-console.js"></script></head>`) {
		t.Errorf("html = %q", html)
	}
}

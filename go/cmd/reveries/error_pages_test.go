package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/server"
)

func serveAccepting(handler http.Handler, path, accept string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

const browserAccept = "text/html,application/xhtml+xml,*/*;q=0.8"

func TestErrorPagesReplaceJSONForBrowsers(t *testing.T) {
	gallery := newGallery(t, "")
	cases := []struct {
		status int
		title  string
		back   bool
	}{
		{http.StatusNotFound, "Not found", true},
		{http.StatusForbidden, "No access", true},
		{http.StatusUnauthorized, "No access", true},
		{http.StatusInternalServerError, "Something went wrong", true},
		{http.StatusBadRequest, "Something went wrong", true},
		{http.StatusServiceUnavailable, "Something went wrong", true},
	}
	for _, test := range cases {
		handler := gallery.errorPages(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeError(writer, test.status, "the message")
		}))
		page := serveAccepting(handler, "/", browserAccept)
		body := page.Body.String()
		if page.Code != test.status || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") ||
			!strings.Contains(body, "<h1>"+test.title+"</h1>") ||
			strings.Contains(body, "the message") ||
			strings.Contains(body, "Back to gallery") != test.back {
			t.Errorf("%d: got %d %s %s", test.status, page.Code, page.Header().Get("Content-Type"), body)
		}
		for _, accept := range []string{"", "*/*", "application/json"} {
			api := serveAccepting(handler, "/", accept)
			want, err := server.ErrorBody(test.status, "the message")
			if err != nil {
				t.Fatal(err)
			}
			if api.Code != test.status || api.Body.String() != want ||
				!strings.HasPrefix(api.Header().Get("Content-Type"), "application/json") {
				t.Errorf("%d accept %q: got %d %s", test.status, accept, api.Code, api.Body)
			}
		}
	}
}

func TestUnloadedGallerySaysThatItStarts(t *testing.T) {
	gallery := newGallery(t, "")
	gallery.stateMutex.Lock()
	gallery.generation = nil
	gallery.stateMutex.Unlock()
	routes := gallery.routes()

	page := serveAccepting(routes, "/", browserAccept)
	body := page.Body.String()
	if page.Code != http.StatusServiceUnavailable ||
		!strings.Contains(body, "<h1>The gallery is starting</h1>") ||
		!strings.Contains(body, "Reload this page in a minute") ||
		strings.Contains(body, "Back to gallery") {
		t.Fatalf("browser: %d %s", page.Code, body)
	}
	for _, accept := range []string{"", "*/*", "application/json"} {
		api := serveAccepting(routes, "/", accept)
		if api.Code != http.StatusServiceUnavailable ||
			api.Body.String() != `{"error":{"code":503,"message":"The gallery is starting. Try again in a minute."}}` {
			t.Errorf("accept %q: %d %s", accept, api.Code, api.Body)
		}
	}
}

func TestUnknownRouteShowsTheNotFoundPage(t *testing.T) {
	routes := newRoutes(t, "")
	page := serveAccepting(routes, "/api/nothing", browserAccept)
	if page.Code != http.StatusNotFound || !strings.Contains(page.Body.String(), "<h1>Not found</h1>") {
		t.Fatalf("browser: %d %s", page.Code, page.Body)
	}
	api := serveAccepting(routes, "/api/nothing", "")
	if api.Code != http.StatusNotFound ||
		api.Body.String() != `{"error":{"code":404,"message":"Unknown API route"}}` {
		t.Fatalf("api: %d %s", api.Code, api.Body)
	}
}

func TestSentenceReadsAsOneLineOfAPage(t *testing.T) {
	for text, want := range map[string]string{
		"": "", "the current password is wrong": "The current password is wrong.",
		"Choose a folder.": "Choose a folder.", `"a/b" cannot be a folder name`: `"a/b" cannot be a folder name.`,
	} {
		if got := sentence(text); got != want {
			t.Errorf("sentence(%q) = %q, want %q", text, got, want)
		}
	}
}

package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestSearchPageExplainsWhatItCouldNotDo(t *testing.T) {
	routes := newRoutes(t, "")
	for query, want := range map[string]struct {
		status int
		body   string
	}{
		"q=sunset":                    {200, `"notice":"Search cannot see what is in the photos right now.`},
		"q=a%2Cb":                     {200, `"title":"Results for “a,b”"`},
		"q=or":                        {200, `"notice":"Search cannot see what is in the photos right now.`},
		"q=https%3A%2F%2Fexample.com": {400, "Search does not understand “https:”."},
		"q=tag%3A%28":                 {400, "Search could not read this: unexpected"},
	} {
		recorder := call{path: "/api/search.json?" + query, peer: loopback}.serve(routes)
		if recorder.Code != want.status || !strings.Contains(recorder.Body.String(), want.body) {
			t.Errorf("%s: %d %s", query, recorder.Code, recorder.Body)
		}
		if recorder.Code == http.StatusOK && strings.Contains(recorder.Body.String(), "127.0.0.1") {
			t.Errorf("%s leaks the service address: %s", query, recorder.Body)
		}
	}
}

func TestBrowseAndSearchSayTheSameOfAMistake(t *testing.T) {
	routes := newRoutes(t, "")
	want := `Search could not read this: unexpected \")\" at line 1, column 7.`
	for _, path := range []string{"/api/search.json?", "/api/suggest.json?", "/api/suggest.json?browse=years&",
		"/api/suggest.json?browse=stories&"} {
		recorder := call{path: path + "q=tag%3Aa+%29", peer: loopback}.serve(routes)
		if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("%s = %d %s, want %s", path, recorder.Code, recorder.Body.String(), want)
		}
	}
}

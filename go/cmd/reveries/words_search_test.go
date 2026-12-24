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
		"q=sunset":                    {200, `"notice":"Description search is unavailable.`},
		"q=a%2Cb":                     {200, `"title":"Results for “a,b”"`},
		"q=or":                        {200, `"notice":"Description search is unavailable.`},
		"q=https%3A%2F%2Fexample.com": {400, "Search does not understand “https:”."},
		"q=tag%3A%28":                 {400, "Search could not read this."},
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

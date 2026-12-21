package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestPolicyPagesArePublic(t *testing.T) {
	for _, mount := range []string{"", "/family"} {
		routes := newRoutes(t, withUsers+"  publicUrl: https://photos.example/family/\n  prefix: '"+mount+"'\n")
		for path, title := range map[string]string{"/terms": "Terms of service", "/privacy": "Privacy policy"} {
			page := adminCall{path: mount + path}.serve(routes)
			if page.Code != http.StatusOK {
				t.Fatalf("GET %s returned %d", mount+path, page.Code)
			}
			for _, want := range []string{"<h1>" + title + "</h1>", `href="/family/"`, `href="/family/fonts/source-sans.css"`} {
				if !strings.Contains(page.Body.String(), want) {
					t.Errorf("GET %s missing %s", mount+path, want)
				}
			}
		}
	}
}

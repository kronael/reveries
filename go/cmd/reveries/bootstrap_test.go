package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

type bootstrapState struct {
	Page  searchPage `json:"searchPage"`
	Query string     `json:"searchQuery"`
}

func readBootstrap(t *testing.T, gallery *Gallery, path string) bootstrapState {
	t.Helper()
	response := webappResponse(gallery, path)
	if response.Code != http.StatusOK {
		t.Fatalf("%s = %d %s", path, response.Code, response.Body)
	}
	_, state, found := strings.Cut(response.Body.String(), `<script id="gallery" type="application/json">`)
	if !found {
		t.Fatal("missing bootstrap state")
	}
	var fields map[string]json.RawMessage
	if err := json.NewDecoder(strings.NewReader(state)).Decode(&fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"entries", "pluginManager"} {
		if _, found := fields[name]; found {
			t.Fatalf("bootstrap contains retired field %s", name)
		}
	}
	var result bootstrapState
	if err := json.NewDecoder(strings.NewReader(state)).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRetiredTreeRouteReturnsNotFound(t *testing.T) {
	gallery := searchTestGallery(t)
	for _, path := range []string{"/api/database/tree/root.json", "/api/database/tree/aaaaaaaaaaaa"} {
		if response := searchResponse(t, gallery, path, nil); response.Code != http.StatusNotFound {
			t.Fatalf("%s = %d %s", path, response.Code, response.Body)
		}
	}
}

func TestBootstrapMatchesSearchPageAndViewQuery(t *testing.T) {
	gallery := searchTestGallery(t)
	filterSearchGallery(t, gallery, "tag:visible")
	var page searchPage
	searchResponse(t, gallery, "/api/search.json", &page)
	bootstrap := readBootstrap(t, gallery, "/")
	if bootstrap.Query != "" || !reflect.DeepEqual(page, bootstrap.Page) {
		t.Fatalf("bootstrap = %+v, route = %+v", bootstrap, page)
	}
	bootstrap = readBootstrap(t, gallery, "/view/"+searchSecondID+"?q=year:2025")
	if bootstrap.Query != "year:2025" || bootstrap.Page.Total != 1 || bootstrap.Page.Items[0].ID != searchSecondID {
		t.Fatalf("view bootstrap = %+v", bootstrap)
	}
	if response := webappResponse(gallery, "/?q=unknown:bad"); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid query = %d %s", response.Code, response.Body)
	}
}

func TestBootstrapNamesTheListLikeTheSearchRoute(t *testing.T) {
	gallery := searchTestGallery(t)
	for _, text := range []string{`(year:2025) (tag:"beach")`, ""} {
		var page searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(text), &page)
		bootstrap := readBootstrap(t, gallery, "/photos?q="+url.QueryEscape(text))
		if !reflect.DeepEqual(page, bootstrap.Page) {
			t.Fatalf("%q: bootstrap = %+v, route = %+v", text, bootstrap.Page, page)
		}
		if text != "" && bootstrap.Page.Title != "Year 2025 · Tag beach" {
			t.Fatalf("title = %q", bootstrap.Page.Title)
		}
	}
}

func TestBootstrapRejectsBracketedQueryParameters(t *testing.T) {
	gallery := searchTestGallery(t)
	for _, query := range []string{"q[x]=y", "q[]=a", "q[0]=a"} {
		t.Run(query, func(t *testing.T) {
			response := webappResponse(gallery, "/?"+query)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("%s = %d, want 400", query, response.Code)
			}
			message := errorMessage(t, response)
			if !strings.HasSuffix(message, "TypeError: text?.trim is not a function") {
				t.Fatalf("%s: message = %q", query, message)
			}
			api := searchResponse(t, gallery, "/api/database.json?"+query, nil)
			if api.Code != http.StatusBadRequest || !strings.HasSuffix(errorMessage(t, api), message) {
				t.Fatalf("%s: page = %s, API = %d %s", query, response.Body, api.Code, api.Body)
			}
		})
	}
	if response := webappResponse(gallery, "/?other[]=a"); response.Code != http.StatusOK {
		t.Fatalf("other[] = %d %s", response.Code, response.Body)
	}
}

func TestShareBootstrapContainsOnlyTheVisibleAddressedEntry(t *testing.T) {
	gallery := searchTestGallery(t)
	filterSearchGallery(t, gallery, "tag:visible")
	for _, id := range []string{searchFirstID, searchThirdID} {
		bootstrap := readBootstrap(t, gallery, "/share/"+id)
		if id == searchFirstID {
			if bootstrap.Page.Total != 1 || len(bootstrap.Page.Items) != 1 || bootstrap.Page.Items[0].ID != id {
				t.Fatalf("share = %+v", bootstrap)
			}
		} else if bootstrap.Page.Total != 0 || len(bootstrap.Page.Items) != 0 {
			t.Fatalf("hidden share = %+v", bootstrap)
		}
		response := webappResponse(gallery, "/share/"+id)
		for _, secret := range []string{"semanticEmbedding", "similarityHash", `"faces"`, searchSecondID, searchThirdID} {
			if strings.Contains(response.Body.String(), secret) {
				t.Fatalf("share contains %s", secret)
			}
		}
	}
}

func TestBootstrapEscapesStoredTextAndEntrySuppliesTagQueries(t *testing.T) {
	name := `</script><script>alert("tag")</script>`
	raw, err := json.Marshal(map[string]any{"id": searchFirstID, "type": "image", "date": "2026-01-01", "tags": []string{name}})
	if err != nil {
		t.Fatal(err)
	}
	gallery := stateTestGallery(t, []json.RawMessage{raw})
	response := webappResponse(gallery, "/")
	if strings.Contains(response.Body.String(), "</script><script>alert") || !strings.Contains(response.Body.String(), `\u003c/script\u003e`) {
		t.Fatalf("unsafe HTML = %s", response.Body)
	}
	bootstrap := readBootstrap(t, gallery, "/")
	if len(bootstrap.Page.Items) != 1 || bootstrap.Page.Items[0].Tags[0] != name {
		t.Fatalf("bootstrap = %+v", bootstrap)
	}
	var entry struct {
		Tags    []string   `json:"tags"`
		Queries []tagQuery `json:"tagQueries"`
	}
	searchResponse(t, gallery, "/api/entry/"+searchFirstID, &entry)
	if len(entry.Queries) != 1 || entry.Queries[0].Name != name || entry.Tags[0] != name {
		t.Fatalf("entry = %+v", entry)
	}
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(entry.Queries[0].Query), &page)
	if page.Total != 1 {
		t.Fatalf("query %q did not match", entry.Queries[0].Query)
	}
	raw, err = json.Marshal(map[string]any{"id": searchFirstID, "tags": []string{`Anna's "summer trip"`}})
	if err != nil {
		t.Fatal(err)
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{raw})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	entry.Queries = nil
	searchResponse(t, gallery, "/api/entry/"+searchFirstID, &entry)
	if len(entry.Queries) != 1 || entry.Queries[0].Query != "" || entry.Queries[0].Error == "" || entry.Tags[0] != `Anna's "summer trip"` {
		t.Fatalf("unrepresentable tag = %+v", entry)
	}
}

func TestPlayBootstrapIsASlideshowPage(t *testing.T) {
	gallery := searchTestGallery(t)
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?slideshow=1", &page)
	bootstrap := readBootstrap(t, gallery, "/play")
	if !bootstrap.Page.Slideshow || !reflect.DeepEqual(page, bootstrap.Page) {
		t.Fatalf("play bootstrap = %+v, search = %+v", bootstrap.Page, page)
	}
	if bootstrap := readBootstrap(t, gallery, "/"); bootstrap.Page.Slideshow {
		t.Fatalf("home bootstrap = %+v", bootstrap.Page)
	}
}

func TestEveryRouteCarriesSecurityHeaders(t *testing.T) {
	routes := newRoutes(t, "")
	headers := []string{
		"X-Content-Type-Options", "Referrer-Policy",
		"Cross-Origin-Opener-Policy", "Permissions-Policy",
	}
	for _, path := range []string{"/", "/health"} {
		response := call{path: path, peer: loopback}.serve(routes)
		for _, name := range headers {
			if response.Header().Get(name) == "" {
				t.Errorf("GET %s lacks %s", path, name)
			}
		}
	}
	page := call{path: "/", peer: loopback}.serve(routes)
	if policy := page.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "script-src 'self';") {
		t.Errorf("GET / Content-Security-Policy = %q", policy)
	}
}

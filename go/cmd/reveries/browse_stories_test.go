package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/server"
)

// storyRows reads the rows of a screen as headers see it, one line per row: the
// title, the count and the numbers of the pictures. It checks that every row
// and picture opens the story's photos and no others.
func storyRows(t *testing.T, routes http.Handler, headers map[string]string,
	screen string,
) (rows []string, total int) {
	t.Helper()
	var page browsePage
	body := answerAs(t, routes, "/api/suggest.json?limit=48&"+screen, headers)
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	for _, row := range page.Sections {
		var lane browsePage
		body := answerAs(t, routes,
			"/api/suggest.json?limit=48&"+screen+"&section="+url.QueryEscape(row.Key), headers)
		if err := json.Unmarshal([]byte(body), &lane); err != nil {
			t.Fatal(err)
		}
		members := strings.Fields(storyNumbers(t, routes, headers, row.Query))
		if len(members) != row.Count {
			t.Errorf("row %s counts %d, its query %s finds %v", row.Title, row.Count, row.Query, members)
		}
		pictures := []string{}
		for _, card := range lane.Groups {
			number := strings.TrimLeft(card.Key, "0")
			if card.Kind != "photo" || card.Query != row.Query || !slices.Contains(members, number) {
				t.Errorf("row %s card = %+v", row.Title, card)
			}
			pictures = append(pictures, number)
		}
		rows = append(rows, fmt.Sprintf("%s (%d): %s", row.Title, row.Count, strings.Join(pictures, " ")))
	}
	return rows, page.Count
}

func TestStoriesRows(t *testing.T) {
	const lisbon = "journey/trip/Lisbon June 2025"
	inFolder := func(number int, folder string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"id":%q,"type":"image","date":"","files":[{"filename":"%s/a.jpg"}]}`,
			discoverID(number), folder))
	}
	gallery := stateTestGallery(t, []json.RawMessage{
		storyPhoto(1, "2025-05-01T10:00:00Z"),
		storyPhoto(2, "2025-05-20T10:00:00Z"),
		storyPhoto(3, "2025-06-01T10:00:00Z", lisbon),
		inFolder(4, "old scans"),
		inFolder(5, "film"),
		storyPhoto(6, "2025-07-01T10:00:00Z"),
	})
	routes := gallery.routes()
	rows, total := storyRows(t, routes, nil, "browse=stories")
	want := []string{"May 2025 (2): 1 2", "Lisbon June 2025 (1): 3", "July 2025 (1): 6",
		"film (1): 5", "old scans (1): 4"}
	if !slices.Equal(rows, want) || total != 6 {
		t.Errorf("rows = %q of %d photos, want %q of 6", rows, total, want)
	}

	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=stories&limit=2&around=2025-07", &page)
	if page.Offset != 2 || page.Total != 5 || len(page.Sections) != 2 || page.Sections[0].Key != "2025-07" {
		t.Errorf("rows around July = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=stories&section=2025-05&limit=1&offset=1", &page)
	if page.Total != 2 || len(page.Groups) != 1 || page.Groups[0].Key != discoverID(2) {
		t.Errorf("second picture of May = %+v", page)
	}

	for _, test := range []struct {
		suffix string
		status int
	}{
		{"section=2025-08", http.StatusNotFound},
		{"around=2025-08", http.StatusNotFound},
		{"day=2025-05-01", http.StatusBadRequest},
		{"section=2025-05&section=2025-07", http.StatusBadRequest},
	} {
		path := "/api/suggest.json?browse=stories&" + test.suffix
		if response := searchResponse(t, gallery, path, nil); response.Code != test.status {
			t.Errorf("%s = %d, want %d", test.suffix, response.Code, test.status)
		}
	}

	for _, flag := range []string{"date", "tag", "journey"} {
		gallery.config.Webapp = &webappConfig{Pages: &pagesConfig{Disabled: []string{flag}}}
		response := searchResponse(t, gallery, "/api/suggest.json?browse=stories&limit=47", nil)
		if response.Code != http.StatusBadRequest {
			t.Errorf("stories with %s disabled = %d", flag, response.Code)
		}
	}
}

func TestStoriesShowOnlyVisiblePhotos(t *testing.T) {
	gallery := storyGallery(t)
	routes := gallery.routes()
	viewers := []struct {
		name    string
		headers map[string]string
		rows    []string
		total   int
	}{
		{"admin", basicHeader("root:rootpw"), []string{"May 2024 (4): 1 2 4"}, 4},
		{"member", basicHeader("alice:alicepw"), []string{"May 2024 (1): 1", "June 2024 (2): 3 4"}, 3},
		{"filtered account", basicHeader("bob:bobpw"), []string{"May 2024 (1): 1"}, 1},
		{"album link", map[string]string{"Cookie": shareCookie(t, routes).String()}, []string{"June 2024 (1): 3"}, 1},
		{"signed out", nil, []string{"May 2024 (1): 1", "June 2024 (1): 3"}, 2},
	}
	for _, viewer := range viewers {
		rows, total := storyRows(t, routes, viewer.headers, "browse=stories")
		if !slices.Equal(rows, viewer.rows) || total != viewer.total {
			t.Errorf("%s sees %q of %d photos, want %q of %d", viewer.name, rows, total, viewer.rows, viewer.total)
		}
	}
}

func TestSearchAsStories(t *testing.T) {
	const trip = "journey/trip/Lisbon June 2025"
	photo := func(number int, date, folder, extra string, tags ...string) json.RawMessage {
		encoded, _ := json.Marshal(tags)
		return json.RawMessage(fmt.Sprintf(`{"id":%q,"type":"image","date":%q,"tags":%s,`+
			`"files":[{"filename":"%s/p%d.jpg"}]%s}`,
			discoverID(number), date, encoded, folder, number, extra))
	}
	vector := func(data string) string {
		return `,"semanticEmbedding":{"schema":1,"model":"siglip","version":"test",` +
			`"encoding":"float32","dimensions":2,"data":` + data + `}`
	}
	const face = `,"faces":[{"descriptorModel":"face-api","descriptor":[0,0],"width":0.5,"height":0.5}]`
	gallery := stateTestGallery(t, []json.RawMessage{
		// One night: it starts in May and stays a May story for any search.
		photo(1, "2025-05-31T23:00:00Z", "home", vector("[1,0]"), "cat"),
		photo(2, "2025-06-01T01:00:00Z", "home", vector("[1,0.1]"), "dog"),
		photo(3, "2025-06-20T10:00:00Z", "holiday", "", "dog", "person/Anna", trip),
		photo(4, "2025-06-20T10:30:00Z", "holiday", face, trip),
		photo(5, "2025-07-01T10:00:00Z", "07", vector("[0,1]")+face, "b", "a"),
		photo(6, "2025-08-01T10:00:00Z", "home", "", "cat"),
	})
	routes := gallery.routes()
	search := func(text string) searchPage {
		t.Helper()
		var page searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(text), &page)
		return page
	}
	tests := []struct {
		search, label string
		rows          []string
	}{
		{"tag:dog", "Tag dog", []string{"May 2025 (1): 2", "Lisbon June 2025 (1): 3"}},
		{"dog", "dog", []string{"May 2025 (1): 2", "Lisbon June 2025 (1): 3"}},
		{"dog order by date desc", "dog", []string{"May 2025 (1): 2", "Lisbon June 2025 (1): 3"}},
		{"tag:person/Anna", "Anna", []string{"Lisbon June 2025 (1): 3"}},
		{`path:"holiday"`, "Folder holiday", []string{"Lisbon June 2025 (2): 3 4"}},
		{"a,b", "a,b", []string{"July 2025 (1): 5"}},
		{`a,"b'`, `a,"b'`, []string{"July 2025 (1): 5"}},
		{"tag:dog or tag:cat", "tag:dog or tag:cat",
			[]string{"May 2025 (2): 1 2", "Lisbon June 2025 (1): 3", "August 2025 (1): 6"}},
		{"similar:" + discoverID(1), "Similar photos", []string{"May 2025 (2): 1 2"}},
		{"face:" + discoverID(4) + ".0", "Unnamed person",
			[]string{"Lisbon June 2025 (1): 4", "July 2025 (1): 5"}},
		{"tag:none", "Tag none", nil},
	}
	for _, test := range tests {
		screen := "browse=stories&q=" + url.QueryEscape(test.search)
		rows, total := storyRows(t, routes, nil, screen)
		found := search(test.search)
		if !slices.Equal(rows, test.rows) || total != found.Total {
			t.Errorf("%s = %q of %d photos, want %q of %d", test.search, rows, total, test.rows, found.Total)
		}
		var page browsePage
		searchResponse(t, gallery, "/api/suggest.json?"+screen, &page)
		if page.Notice != found.Notice || (page.Note == "No photos found.") != (len(test.rows) == 0) {
			t.Errorf("%s rows say %q and %q, the search %q", test.search, page.Notice, page.Note, found.Notice)
		}
		if want := searchLabel(storySearch(test.search)); page.Search != want || want == "" {
			t.Errorf("%s rows name the search %q, want %q", test.search, page.Search, want)
		}
		if len(page.Sections) == 0 {
			continue
		}
		row := page.Sections[0] // the oldest, which has a next story
		viewed := search(row.Query)
		full, err := storyQuery(row.Key, "")
		if err != nil {
			t.Fatal(err)
		}
		want := storyPlace{Search: test.label, Query: full}
		if viewed.Story == nil || *viewed.Story != want || viewed.Total != row.Count ||
			viewed.Title != row.Title+" · "+test.label {
			t.Errorf("%s: viewer of %s = %+v titled %q", test.search, row.Query, viewed.Story, viewed.Title)
		}
		var card browsePage
		searchResponse(t, gallery, "/api/suggest.json?browse=after&q="+url.QueryEscape(row.Query), &card)
		if len(card.Sections) == 0 && len(test.rows) > 1 {
			t.Errorf("%s: end card of %s is empty", test.search, row.Title)
		}
		for _, next := range card.Sections {
			if search(next.Query).Total != next.Count || search(next.Query).Story.Search != test.label {
				t.Errorf("%s: end card row %s = %s", test.search, next.Title, next.Query)
			}
		}
	}
	if search("dog").Notice == "" {
		t.Error("a word search without inference gives no notice")
	}

	var card browsePage
	alone := `(story:"2025-07") (a,b) order by date asc`
	quoted, err := storyQuery("2025-07", "a,b")
	if err != nil || quoted != `(story:"2025-07") ("a,b") order by date asc` {
		t.Errorf("story of a,b = %q, %v", quoted, err)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=after&q="+url.QueryEscape(quoted), &card)
	if len(card.Sections) != 0 || card.Note != "No more matching stories." {
		t.Errorf("end card of %s = %+v", alone, card)
	}

	gallery.snapshot().stories.lists = nil
	storyRows(t, routes, nil, "browse=stories&q=dog")
	if got := len(gallery.snapshot().stories.lists); got != 2 {
		t.Errorf("after a search %d lists are kept, want the whole one and its own", got)
	}
	storyRows(t, routes, nil, "browse=stories&q=tag:dog")
	if got := len(gallery.snapshot().stories.lists); got != 3 {
		t.Errorf("after a tag search too %d lists are kept, want 3", got)
	}

	for _, text := range []string{"tag:(", "nokey:value", "similar:xyz"} {
		path := "?q=" + url.QueryEscape(text)
		want := searchResponse(t, gallery, "/api/search.json"+path, nil)
		got := searchResponse(t, gallery, "/api/suggest.json"+path+"&browse=stories", nil)
		if want.Code == http.StatusOK || got.Code != want.Code || got.Body.String() != want.Body.String() {
			t.Errorf("%s = %d %s, the search %d %s", text, got.Code, got.Body, want.Code, want.Body)
		}
	}
}

func TestTheRowsOfAScreenAskTheInferenceServiceOnce(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		storyPhoto(1, "2025-05-01T10:00:00Z", "dog"), storyPhoto(2, "2025-06-01T10:00:00Z", "dog"),
	})
	var calls atomic.Int32
	broken := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer broken.Close()
	executor, err := server.NewQueryExecutor(
		server.QuerySettings{APIServerURL: broken.URL, APIServerTimeout: time.Second}, gallery.logf)
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState.queries = executor
	for screen := int32(1); screen <= 2; screen++ {
		var page browsePage
		searchResponse(t, gallery, "/api/suggest.json?browse=stories&q=dog", &page)
		for _, row := range page.Sections {
			var lane browsePage
			searchResponse(t, gallery, "/api/suggest.json?browse=stories&q=dog&section="+row.Key, &lane)
			if len(lane.Groups) != 1 {
				t.Errorf("row %s = %+v", row.Key, lane.Groups)
			}
		}
		if len(page.Sections) != 2 || page.Notice == "" || calls.Load() != screen {
			t.Errorf("screen %d: %d rows, notice %q, %d calls",
				screen, len(page.Sections), page.Notice, calls.Load())
		}
	}
}

func TestAStoryKeepsTheSearchAsTyped(t *testing.T) {
	for _, search := range []string{
		"", "dog", "a,b", `"tag:dog"`, `"red boat"`, `a,"b'`, "red boat", "tag:dog or tag:cat",
	} {
		for _, story := range []string{"2025-05", `journey/trip/Anna's "big" day`} {
			text, err := storyQuery(story, search)
			if err != nil {
				t.Fatal(err)
			}
			if key, got := splitStory(text); key != story || got != search {
				t.Errorf("%s gives story %q and search %q, want %q and %q", text, key, got, story, search)
			}
		}
	}
}

func TestSearchedStoriesShowOnlyVisiblePhotos(t *testing.T) {
	routes := storyGallery(t).routes()
	for headers, want := range map[string][]string{
		"root:rootpw":   {"May 2024 (3): 1 2 3"},
		"alice:alicepw": {"May 2024 (1): 1", "June 2024 (1): 3"},
		"bob:bobpw":     {"May 2024 (1): 1"},
	} {
		rows, _ := storyRows(t, routes, basicHeader(headers), "browse=stories&q=tag:dog")
		if !slices.Equal(rows, want) {
			t.Errorf("%s sees %q, want %q", headers, rows, want)
		}
	}
}

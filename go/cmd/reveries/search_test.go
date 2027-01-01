package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const searchFirstID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const searchSecondID = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
const searchThirdID = "cccccccccccccccccccccccccccccccccccccccc"

func searchTestGallery(t *testing.T) *Gallery {
	t.Helper()
	return stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchThirdID + `","type":"image","date":"2024-02-01T00:00:00Z","width":600,"height":400,"tags":["secret"],"files":[{"filename":"secret/photo.jpg"}],"city":"Hidden city","semanticEmbedding":{"model":"siglip","data":[1,0]},"similarityHash":"AAAA","faces":[{"descriptorModel":"face-api","descriptor":[1,0],"x":2}]}`),
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"video","date":"2026-03-01T00:00:00Z","width":1920,"height":1080,"duration":"1:30","tags":["visible","beach"],"files":[{"filename":"trip/photo.jpg"},{"filename":"trip/photo.raw"}],"previews":["a-image-preview-1920.jpg","a-image-preview-128.jpg","a-video-preview.mp4"],"vibrantColors":["#111111","#222222"],"latitude":40,"longitude":18,"city":"Coastal town"}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","type":"image","date":"2025-02-01T00:00:00Z","width":800,"height":600,"tags":["visible","beach"],"files":[{"filename":"trip/day/photo.jpg"}],"previews":["b-image-preview-128.jpg"],"city":"Coastal town"}`),
	})
}

func searchResponse(t *testing.T, gallery *Gallery, path string, target any) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	gallery.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil))
	if target != nil {
		if response.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, response.Code, response.Body)
		}
		if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	return response
}

func filterSearchGallery(t *testing.T, gallery *Gallery, filter string) {
	t.Helper()
	executor, err := server.NewQueryExecutor(server.QuerySettings{PublicFilter: &filter}, gallery.logf)
	if err != nil {
		t.Fatal(err)
	}
	next := *gallery.accessState
	next.queries = executor
	gallery.accessState = &next
}

func TestSearchPagesUseDateOrderAndAlignedAround(t *testing.T) {
	gallery := searchTestGallery(t)
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?limit=1&offset=1", &page)
	if page.Total != 3 || page.Offset != 1 || page.Limit != 1 || len(page.Items) != 1 || page.Items[0].ID != searchSecondID {
		t.Fatalf("page = %+v", page)
	}
	if page.Months == nil || len(*page.Months) != 3 || (*page.Months)[1] != (searchMonth{"2025-02", 1}) {
		t.Fatalf("months = %+v", page.Months)
	}
	if page.OrderBy != nil {
		t.Fatalf("implicit order = %+v", page.OrderBy)
	}
	searchResponse(t, gallery, "/api/search.json?limit=2&around="+searchFirstID[:12], &page)
	if page.Offset != 0 || len(page.Items) != 2 || page.Items[0].ID != searchFirstID {
		t.Fatalf("around page = %+v", page)
	}
	page = searchPage{}
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape("order by width asc"), &page)
	if page.Months != nil || page.Items[0].ID != searchThirdID ||
		page.OrderBy == nil || *page.OrderBy != (searchOrder{Start: 0}) {
		t.Fatalf("width page = %+v", page)
	}
	for _, test := range []struct {
		query string
		order searchOrder
	}{
		{`  tag:"😀 order by date" order by filename`, searchOrder{25, "filename", "asc"}},
		{"order by date ASC", searchOrder{0, "date", "asc"}},
		{"order by mtime", searchOrder{0, "mtime", "desc"}},
		{"order by ctime asc", searchOrder{0, "ctime", "asc"}},
	} {
		var ordered searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(test.query), &ordered)
		if ordered.OrderBy == nil || *ordered.OrderBy != test.order {
			t.Errorf("%q order = %+v, want %+v", test.query, ordered.OrderBy, test.order)
		}
	}
	searchResponse(t, gallery, "/api/search.json?offset=999", &page)
	if page.Total != 3 || len(page.Items) != 0 {
		t.Fatalf("past-end page = %+v", page)
	}
}

func TestSearchItemsAreThinAndKeepVideoSeconds(t *testing.T) {
	gallery := searchTestGallery(t)
	var body struct {
		Items []map[string]any `json:"items"`
	}
	searchResponse(t, gallery, "/api/search.json", &body)
	video := body.Items[0]
	if video["seconds"] != float64(90) || video["color"] != "#222222" || video["lat"] != float64(40) || video["lng"] != float64(18) {
		t.Fatalf("video = %#v", video)
	}
	previews := video["previews"].([]any)
	if previews[0] != "a-image-preview-128.jpg" || len(previews) != 3 {
		t.Fatalf("previews = %v", previews)
	}
	for _, item := range body.Items {
		for _, field := range []string{"files", "faces", "semanticEmbedding", "similarityHash", "duration"} {
			if _, found := item[field]; found {
				t.Fatalf("thin item contains %s", field)
			}
		}
	}
	for _, field := range []string{"seconds", "color", "lat", "lng"} {
		if _, found := body.Items[1][field]; found {
			t.Fatalf("image contains %s", field)
		}
	}
	gallery.generation.entries[0].Fields["type"] = "video"
	for _, test := range []struct {
		duration any
		seconds  float64
	}{
		{float64(12.5), 12.5},
		{"12.5", 12.5},
		{"00:00:01.000000000", 1},
		{"01:02:03.500", 3723.5},
		{"1:30", 90},
		{"NaN", 0},
		{"Inf", 0},
		{"1e308:0", 0},
		{"-1", 0},
		{"1:bad", 0},
	} {
		gallery.generation.entries[0].Fields["duration"] = test.duration
		item := thinItem(gallery.generation.entries[0])
		if item.Seconds == nil || *item.Seconds != test.seconds {
			t.Fatalf("duration %v: seconds = %v", test.duration, item.Seconds)
		}
	}
}

func TestThinItemVideoDurationFormats(t *testing.T) {
	for _, duration := range []string{"5.00 s", "00:00:05.000000000"} {
		t.Run(duration, func(t *testing.T) {
			item := thinItem(&query.Entry{Fields: map[string]any{
				"type": "video", "duration": duration,
			}})
			if item.Seconds == nil {
				t.Fatal("video seconds are absent")
			}
			if *item.Seconds != 5 {
				t.Fatalf("seconds = %v, want 5", *item.Seconds)
			}
		})
	}
}

func TestSearchAndEntryEnforceVisibility(t *testing.T) {
	gallery := searchTestGallery(t)
	filterSearchGallery(t, gallery, "tag:visible")
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?q=tag:beach", &page)
	if page.Total != 2 {
		t.Fatalf("visible total = %d", page.Total)
	}
	path := "/api/entry/" + searchThirdID
	if response := searchResponse(t, gallery, path, nil); response.Code != http.StatusNotFound {
		t.Fatalf("%s = %d %s", path, response.Code, response.Body)
	}
	page = searchPage{}
	searchResponse(t, gallery, "/api/search.json?limit=1&offset=1&around="+searchThirdID, &page)
	if page.Total != 2 || page.Offset != 1 || len(page.Items) != 1 || page.Items[0].ID == searchThirdID {
		t.Fatalf("hidden around page = %+v", page)
	}
	for _, paging := range []string{"offset=1", "around=" + searchFirstID, "slideshow=1&offset=1"} {
		var ordered searchPage
		searchResponse(t, gallery, "/api/search.json?q=order+by+filename&limit=1&"+paging, &ordered)
		if ordered.Total != 2 || ordered.Offset != 1 || ordered.Months != nil ||
			len(ordered.Items) != 1 || ordered.Items[0].ID != searchFirstID {
			t.Errorf("%s ordered page = %+v", paging, ordered)
		}
	}
	var entry map[string]any
	searchResponse(t, gallery, "/api/entry/"+searchFirstID[:12], &entry)
	if entry["id"] != searchFirstID || entry["files"] == nil {
		t.Fatalf("entry = %#v", entry)
	}
	filterSearchGallery(t, gallery, "")
	searchResponse(t, gallery, "/api/entry/"+searchThirdID, &entry)
	if _, found := entry["similarityHash"]; found {
		t.Fatal("entry contains a similarity hash")
	}
	if _, found := entry["semanticEmbedding"].(map[string]any)["data"]; found {
		t.Fatal("entry contains an embedding vector")
	}
	if _, found := entry["faces"].([]any)[0].(map[string]any)["descriptor"]; found {
		t.Fatal("entry contains a face descriptor")
	}
}

func TestSearchRejectsInvalidRequests(t *testing.T) {
	gallery := searchTestGallery(t)
	for _, suffix := range []string{
		"limit=0", "limit=1001", "limit=one", "limit=1&limit=2",
		"offset=-1", "offset=one", "q=tag:beach&q=tag:hidden",
		"q=unknown:foo", "q=%28", "around=bad!", "around=one&around=two",
	} {
		response := searchResponse(t, gallery, "/api/search.json?"+suffix, nil)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s", suffix, response.Code, response.Body)
		}
	}
	for _, path := range []string{"/api/search.json", "/api/suggest.json", "/api/entry/" + searchFirstID} {
		response := httptest.NewRecorder()
		gallery.routes().ServeHTTP(response, httptest.NewRequest(http.MethodHead, "http://localhost"+path, nil))
		if response.Code != http.StatusOK || response.Body.Len() != 0 {
			t.Fatalf("HEAD %s = %d %s", path, response.Code, response.Body)
		}
	}
	gallery.generation = nil
	for _, path := range []string{"/api/search.json", "/api/suggest.json", "/api/entry/" + searchFirstID} {
		if response := searchResponse(t, gallery, path, nil); response.Code != http.StatusServiceUnavailable {
			t.Fatalf("unloaded %s = %d", path, response.Code)
		}
	}
}

func TestNewSearchRoutesRequireAuthentication(t *testing.T) {
	routes := newRoutes(t, withUsers(t))
	for _, path := range []string{"/api/search.json", "/api/suggest.json", "/api/entry/" + searchFirstID} {
		if response := (call{path: path, peer: remote}).serve(routes); response.Code != http.StatusUnauthorized {
			t.Fatalf("%s = %d", path, response.Code)
		}
	}
}

func TestSuggestionsCountVisibleEntries(t *testing.T) {
	gallery := searchTestGallery(t)
	filterSearchGallery(t, gallery, "tag:visible")
	var body suggestions
	searchResponse(t, gallery, "/api/suggest.json", &body)
	if len(body.Tags) != 2 || body.Tags[0].Name != "beach" || body.Tags[0].Count != 2 || body.Tags[0].Cover != "a-image-preview-128.jpg" {
		t.Fatalf("tags = %+v", body.Tags)
	}
	if len(body.Directories) != 2 || body.Directories[0].Path != "trip" || body.Directories[0].Count != 2 {
		t.Fatalf("directories = %+v", body.Directories)
	}
	for _, directory := range body.Directories {
		var page searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(directory.Query), &page)
		if page.Total != directory.Count {
			t.Fatalf("directory query %q gives %d, want %d", directory.Query, page.Total, directory.Count)
		}
	}
	if len(body.Years) != 2 || body.Years[0].Year != 2026 || body.Videos.Count != 1 || len(body.Places) != 1 {
		t.Fatalf("suggestions = %+v", body)
	}
	searchResponse(t, gallery, "/api/suggest.json?text=DAY&limit=1", &body)
	if len(body.Tags) != 0 || len(body.Directories) != 1 || body.Directories[0].Path != "trip/day" || len(body.Places) != 0 ||
		len(body.Years) != 0 || body.Videos.Count != 0 {
		t.Fatalf("prefix suggestions = %+v", body)
	}
	searchResponse(t, gallery, "/api/suggest.json?text=2025", &body)
	if len(body.Years) != 1 || body.Years[0].Year != 2025 {
		t.Fatalf("year suggestions = %+v", body.Years)
	}
	searchResponse(t, gallery, "/api/suggest.json?q=year:2025", &body)
	if len(body.Tags) != 2 || body.Tags[0].Count != 1 || body.Videos.Count != 0 || body.Years[0].Year != 2025 {
		t.Fatalf("query suggestions = %+v", body)
	}
}

func TestRecentTagsUseVisibleExactTargets(t *testing.T) {
	gallery := searchTestGallery(t)
	for _, event := range []events.Event{
		{Type: "userAction", ID: "shown", TargetIDs: []string{searchFirstID}, Actions: []events.Action{{Action: "addTag", Value: "recent"}}},
		{Type: "userAction", ID: "hidden", TargetIDs: []string{searchThirdID}, Actions: []events.Action{{Action: "addTag", Value: "private"}}},
		{Type: "userAction", ID: "prefix", TargetIDs: []string{searchFirstID[:12]}, Actions: []events.Action{{Action: "addTag", Value: "not-applied"}}},
	} {
		if _, err := gallery.acceptEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	filterSearchGallery(t, gallery, "tag:visible")
	var body suggestions
	response := searchResponse(t, gallery, "/api/suggest.json", &body)
	if len(body.Recent) != 1 || body.Recent[0] != "recent" || strings.Contains(response.Body.String(), "private") {
		t.Fatalf("recent = %v, body = %s", body.Recent, response.Body)
	}
}

func TestAQueryThatIsNoValidTextGetsAnAnswer(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{storyPhoto(1, "2025-05-01T10:00:00Z", "dog")})
	for _, route := range []string{"search.json?q=", "database.json?q=", "suggest.json?browse=stories&q="} {
		for _, broken := range []string{"%ff%fe", "dog%ff", "tag:%ff", "%22%ff"} {
			response := searchResponse(t, gallery, "/api/"+route+broken, nil)
			if response.Code != http.StatusOK && response.Code != http.StatusBadRequest {
				t.Errorf("%s%s = %d", route, broken, response.Code)
			}
		}
	}
}

func TestSuggestionQueriesPreservePunctuation(t *testing.T) {
	for index, name := range []string{"beach", "summer trip", "Anna's trip", `say "hello"`, `folder\name`, "a:b", "a(b),c",
		`Anna's "summer trip"`, `it's 5"`} {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			fields := map[string]any{"id": searchFirstID, "type": "image", "date": "2026-01-01", "tags": []string{name}}
			raw, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			gallery := stateTestGallery(t, []json.RawMessage{raw})
			var body suggestions
			searchResponse(t, gallery, "/api/suggest.json", &body)
			var page searchPage
			searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(body.Tags[0].Query), &page)
			if page.Total != 1 {
				t.Fatalf("query %q does not match %q", body.Tags[0].Query, name)
			}
		})
	}
	if _, err := suggestionQuery("tag:", `Anna's "summer\ trip"`); err == nil {
		t.Fatal("unrepresentable name must fail visibly")
	}
}

func TestDirectorySuggestionQueriesPreserveCase(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"image","files":[{"filename":"Vacation/Sunset.JPG"}]}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","type":"image","files":[{"filename":"vacation/Sunset.JPG"}]}`),
		json.RawMessage(`{"id":"` + searchThirdID + `","type":"image","files":[{"filename":"Vacation/day/Sunset.JPG"}]}`),
	})
	var body suggestions
	searchResponse(t, gallery, "/api/suggest.json", &body)
	expected := map[string][]string{
		"Vacation": {searchFirstID, searchThirdID}, "vacation": {searchSecondID}, "Vacation/day": {searchThirdID}}
	if len(body.Directories) != len(expected) {
		t.Fatalf("directories = %+v", body.Directories)
	}
	for _, directory := range body.Directories {
		var page searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(directory.Query), &page)
		ids := []string{}
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		slices.Sort(ids)
		if directory.Count != len(ids) || !slices.Equal(ids, expected[directory.Path]) {
			t.Fatalf("directory %+v returned %+v", directory, page)
		}
	}
	// A folder that is shut out takes its folders along.
	filterSearchGallery(t, gallery, "not path:Vacation")
	searchResponse(t, gallery, "/api/suggest.json", &body)
	if len(body.Directories) != 1 || body.Directories[0].Path != "vacation" || body.Directories[0].Count != 1 {
		t.Fatalf("filtered directories = %+v", body.Directories)
	}
	var hidden searchPage
	searchResponse(t, gallery, "/api/search.json?q=path:Vacation", &hidden)
	if hidden.Total != 0 {
		t.Fatalf("hidden page = %+v", hidden)
	}
}

var (
	playBase    = []float64{1, 0, 0, 0}
	playNear    = []float64{0.8999, math.Sqrt(1 - 0.8999*0.8999), 0, 0}
	playSimilar = []float64{9, 3, 3, 1}
)

func playEntry(t *testing.T, fields map[string]any, version, revision string, data []float64) *query.Entry {
	t.Helper()
	fields["semanticEmbedding"] = map[string]any{
		"model": "siglip", "version": version, "revision": revision,
		"dimensions": len(data), "data": data,
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := query.DecodeEntry(raw)
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestPlaySecondsFollowsTheEightRowsAndTheThreshold(t *testing.T) {
	for _, test := range []struct {
		favorite, faces, duplicate bool
		play                       int
	}{
		{false, false, false, 4},
		{false, true, false, 6},
		{true, false, false, 8},
		{true, true, false, 10},
		{false, false, true, 1},
		{false, true, true, 3},
		{true, false, true, 5},
		{true, true, true, 7},
	} {
		fields := map[string]any{"tags": []string{"Beach"}}
		if test.favorite {
			fields["tags"] = []string{"Beach", "FAVORITE"}
		}
		if test.faces {
			fields["faces"] = []any{map[string]any{"descriptor": []float64{1}}}
		}
		data := playNear
		if test.duplicate {
			data = playSimilar
		}
		previous := playEntry(t, map[string]any{}, "v1", "r1", playBase)
		entry := playEntry(t, fields, "v1", "r1", data)
		if play := playSeconds(entry, previous); play != test.play {
			t.Fatalf("%+v: play = %d", test, play)
		}
	}
}

func TestPlaySecondsNeverCallsMismatchedEmbeddingsDuplicates(t *testing.T) {
	previous := playEntry(t, map[string]any{}, "v1", "r1", playBase)
	for name, entry := range map[string]*query.Entry{
		"first item":   playEntry(t, map[string]any{}, "v1", "r1", playSimilar),
		"version":      playEntry(t, map[string]any{}, "v2", "r1", playSimilar),
		"revision":     playEntry(t, map[string]any{}, "v1", "r2", playSimilar),
		"dimensions":   playEntry(t, map[string]any{}, "v1", "r1", []float64{9, 3, 3}),
		"no embedding": mustDecodePlayEntry(t, `{}`),
		"other model":  mustDecodePlayEntry(t, `{"semanticEmbedding":{"model":"clip","version":"v1","revision":"r1","dimensions":4,"data":[9,3,3,1]}}`),
	} {
		before := previous
		if name == "first item" {
			before = nil
		}
		if play := playSeconds(entry, before); play != 4 {
			t.Fatalf("%s: play = %d", name, play)
		}
	}
}

func mustDecodePlayEntry(t *testing.T, raw string) *query.Entry {
	t.Helper()
	entry, err := query.DecodeEntry(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestSearchItemsCarryPlayAcrossPageBoundaries(t *testing.T) {
	embedding := func(data string) string {
		return `"semanticEmbedding":{"model":"siglip","version":"v1","revision":"r1","dimensions":4,"data":` + data + `}`
	}
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"video","date":"2026-03-01T00:00:00Z","duration":"1:30",` + embedding("[1,0,0,0]") + `}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","type":"image","date":"2025-02-01T00:00:00Z",` + embedding("[9,3,3,1]") + `}`),
		json.RawMessage(`{"id":"` + searchThirdID + `","type":"image","date":"2024-02-01T00:00:00Z"}`),
	})
	var all, second searchPage
	searchResponse(t, gallery, "/api/search.json", &all)
	searchResponse(t, gallery, "/api/search.json?limit=1&offset=1", &second)
	plays := []int{all.Items[0].Play, all.Items[1].Play, all.Items[2].Play}
	if plays[0] != 4 || plays[1] != 1 || plays[2] != 4 {
		t.Fatalf("plays = %v", plays)
	}
	if len(second.Items) != 1 || second.Items[0].ID != searchSecondID || second.Items[0].Play != 1 {
		t.Fatalf("second page = %+v", second)
	}
	if seconds := all.Items[0].Seconds; seconds == nil || *seconds != 90 {
		t.Fatalf("video seconds = %v", seconds)
	}
	if all.Items[1].Seconds != nil {
		t.Fatalf("image seconds = %v", all.Items[1].Seconds)
	}
}

func TestSlideshowPagesCarryTheCompleteSchedule(t *testing.T) {
	gallery := searchTestGallery(t)
	var whole searchPage
	searchResponse(t, gallery, "/api/search.json?slideshow=1", &whole)
	if !whole.Slideshow || len(whole.Items) < 2 {
		t.Fatalf("slideshow page = %+v", whole)
	}
	for index, item := range whole.Items {
		previous := whole.Items[(index+len(whole.Items)-1)%len(whole.Items)]
		if item.Transition == nil || item.Transition.From != previous.ID {
			t.Fatalf("item %d transition = %+v, want from %s", index, item.Transition, previous.ID)
		}
	}
	for limit := 1; limit <= len(whole.Items); limit++ {
		for offset := 0; offset < len(whole.Items); offset += limit {
			var page searchPage
			searchResponse(t, gallery, fmt.Sprintf("/api/search.json?slideshow=1&limit=%d&offset=%d", limit, offset), &page)
			for index, item := range page.Items {
				if !reflect.DeepEqual(item, whole.Items[offset+index]) {
					t.Fatalf("limit %d offset %d item %d = %+v, want %+v", limit, offset, index, item, whole.Items[offset+index])
				}
			}
		}
	}
	var around searchPage
	searchResponse(t, gallery, "/api/search.json?slideshow=1&limit=1&around="+whole.Items[1].ID[:10], &around)
	if !reflect.DeepEqual(around.Items, whole.Items[1:2]) {
		t.Fatalf("around = %+v", around.Items)
	}
	var plain searchPage
	searchResponse(t, gallery, "/api/search.json", &plain)
	if plain.Slideshow || plain.Items[0].Transition != nil {
		t.Fatalf("plain page = %+v", plain)
	}
	var empty map[string]json.RawMessage
	searchResponse(t, gallery, "/api/search.json?slideshow=1&q=id:0", &empty)
	if string(empty["slideshow"]) != "true" || string(empty["items"]) != "[]" {
		t.Fatalf("empty slideshow page = %s", empty)
	}
	for _, query := range []string{"slideshow=0", "slideshow=1&slideshow=1", "slideshow="} {
		if response := searchResponse(t, gallery, "/api/search.json?"+query, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d", query, response.Code)
		}
	}
}

func TestSlideshowSkipsHiddenPredecessors(t *testing.T) {
	gallery := searchTestGallery(t)
	filterSearchGallery(t, gallery, "tag:visible")
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?slideshow=1", &page)
	visible := map[string]bool{}
	for _, item := range page.Items {
		visible[item.ID] = true
	}
	if len(page.Items) < 2 {
		t.Fatalf("filtered page = %+v", page.Items)
	}
	for _, item := range page.Items {
		if item.Transition == nil || !visible[item.Transition.From] {
			t.Fatalf("item %s transition = %+v", item.ID, item.Transition)
		}
	}
}

func TestSearchPagesAndEntriesNameTheirLists(t *testing.T) {
	gallery := searchTestGallery(t)
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?q=tag:beach", &page)
	if page.Title != "Tag beach" || page.Nameable {
		t.Fatalf("tag page = %q %v", page.Title, page.Nameable)
	}
	seed := searchThirdID[:12]
	searchResponse(t, gallery, "/api/search.json?q=face:"+seed+".0", &page)
	if !page.Nameable || page.Title != "Unnamed person" {
		t.Fatalf("face page = %q %v", page.Title, page.Nameable)
	}
	var entry map[string]json.RawMessage
	searchResponse(t, gallery, "/api/entry/"+searchFirstID, &entry)
	if string(entry["dayQuery"]) != `"year:2026 month:03 day:01"` {
		t.Fatalf("dayQuery = %s", entry["dayQuery"])
	}
	gallery = stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"image","width":10,"height":10}`),
	})
	entry = nil
	searchResponse(t, gallery, "/api/entry/"+searchFirstID, &entry)
	if _, found := entry["dayQuery"]; found {
		t.Fatalf("undated entry = %v", entry)
	}
}

func TestSearchMarksABurstOnlyInDateOrder(t *testing.T) {
	photo := func(id, kind, date, vector string) json.RawMessage {
		return json.RawMessage(`{"id":"` + id + `","type":"` + kind + `","date":"` + date + `","width":4,"height":3,` +
			`"semanticEmbedding":{"model":"siglip","version":"v1","revision":"r1","dimensions":2,"data":` + vector + `}}`)
	}
	id := func(digit string) string { return strings.Repeat(digit, 40) }
	gallery := stateTestGallery(t, []json.RawMessage{
		photo(id("1"), "image", "2025-05-01T10:00:00Z", "[1,0]"),
		photo(id("2"), "image", "2025-05-01T10:00:02Z", "[1,0.1]"),
		photo(id("3"), "image", "2025-05-01T10:00:04Z", "[0,1]"),
		photo(id("4"), "image", "2025-05-01T10:30:00Z", "[0,1]"),
		photo(id("5"), "video", "2025-05-01T10:30:01Z", "[0,1]"),
	})
	for query, want := range map[string][]bool{
		"":                      {false, false, false, false, true},
		"order by date asc":     {false, true, false, false, false},
		"order by filename asc": {false, false, false, false, false},
	} {
		var page searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(query), &page)
		got := []bool{}
		for _, item := range page.Items {
			got = append(got, item.Burst)
		}
		if !slices.Equal(got, want) || page.Total != 5 {
			t.Errorf("%q: bursts %v of %d, want %v", query, got, page.Total, want)
		}
	}
	var second searchPage
	searchResponse(t, gallery, "/api/search.json?limit=1&offset=4", &second)
	if len(second.Items) != 1 || !second.Items[0].Burst {
		t.Errorf("a page that starts inside a burst loses it: %+v", second.Items)
	}
}

// A dated folder is found by its words and shown with its date.
func TestADatedFolderReadsAsAName(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"image","files":[{"filename":"20240518_our-trip/a.jpg"}]}`)})
	var body suggestions
	searchResponse(t, gallery, "/api/suggest.json?text=our", &body)
	if len(body.Directories) != 1 || body.Directories[0].Name != "Our trip, 18 May 2024" || body.Directories[0].Path != "20240518_our-trip" {
		t.Fatalf("directories = %+v", body.Directories)
	}
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(body.Directories[0].Query), &page)
	if page.Total != 1 || page.Title != "Our trip, 18 May 2024" {
		t.Fatalf("page = %+v", page)
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/events"
)

func browseTestGallery(t *testing.T) *Gallery {
	t.Helper()
	return stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"video","date":"2024-06-01","tags":["Summer","summer","person/Anna","journey/holiday/Coast","experience/Swim","person/","journey/holiday/"],"city":"Coast","files":[{"filename":"Trips/photo.jpg"},{"filename":"Trips/photo.raw"}],"previews":["a-image-preview-800.jpg","a-image-preview-128.jpg","a-video-preview.mp4"],"width":800,"height":600}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","type":"image","date":"2024-06-01","tags":["summer","person/anna","journey/holiday/coast"],"city":"coast","files":[{"filename":"trips/photo.jpg"}],"previews":["b-image-preview-128.jpg"]}`),
		json.RawMessage(`{"id":"` + searchThirdID + `","type":"image","date":"2025-01-01","tags":["person/Anna","journey/holiday/Coast"],"files":[{"filename":"Trips/later.jpg"}]}`),
		json.RawMessage(`{"id":"dddddddddddddddddddddddddddddddddddddddd","type":"image","date":"broken","tags":["Summer"],"city":"Coast","previews":["d-image-preview-128.jpg"]}`),
		json.RawMessage(`{"id":"eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","type":"image","date":"","tags":[]}`),
	})
}

func usersBrowseGallery(t *testing.T) *Gallery {
	t.Helper()
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `",
			"type":"image","date":"2024-07-01",
			"tags":["@alice/summer","@alice/Summer"],
			"previews":["alice-image-preview-128.jpg"]}`),
		json.RawMessage(`{"id":"` + searchSecondID + `",
			"type":"image","date":"2025-07-01",
			"tags":["@alice/print these"],
			"previews":["print-image-preview-128.jpg"]}`),
		json.RawMessage(`{"id":"` + searchThirdID + `",
			"type":"image","date":"2023-07-01","tags":["@bob/fishing"]}`),
		json.RawMessage(`{"id":"dddddddddddddddddddddddddddddddddddddddd",
			"type":"image","date":"2026-07-01","tags":["@alice/hidden"]}`),
	})
	gallery.config.Server.Auth = &authConfig{
		Public: &publicAuthConfig{Filter: text("id:0 and not id:0")},
	}
	current, err := gallery.newAccess([]userConfig{
		{Username: "bob", Password: "{PLAIN}pb", Filter: text("not id:dddddddddd")},
		{Username: "share", Share: "token", Filter: text("year:2024")},
		{Username: "alice", Password: "{PLAIN}pa", Admin: true,
			Name: "Alice", Picture: searchFirstID},
	})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	return gallery
}

func TestUsersRowsListUsersWithPicturesAndCounts(t *testing.T) {
	gallery := usersBrowseGallery(t)
	routes := gallery.routes()
	get := func(path, login string) browsePage {
		t.Helper()
		response := adminCall{path: path, login: login, peer: loopback}.serve(routes)
		var page browsePage
		if response.Code != http.StatusOK {
			t.Fatalf("%s as %q = %d %s", path, login, response.Code, response.Body)
		}
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	page := get("/api/suggest.json?browse=users", bobPass)
	if page.Total != 2 || page.Count != 3 || len(page.Sections) != 2 ||
		page.Sections[0].Key != "alice" || page.Sections[0].Title != "Alice" ||
		page.Sections[0].Count != 2 || page.Sections[1].Key != "bob" ||
		page.Sections[1].Title != "bob" || page.Sections[1].Count != 1 {
		t.Fatalf("users rows = %+v", page)
	}
	response := adminCall{path: "/api/suggest.json?browse=users", login: bobPass}.serve(routes)
	var pictures struct {
		Sections []map[string]json.RawMessage
	}
	if err := json.Unmarshal(response.Body.Bytes(), &pictures); err != nil {
		t.Fatal(err)
	}
	if string(pictures.Sections[0]["cover"]) != `"alice-image-preview-128.jpg"` ||
		pictures.Sections[1]["cover"] != nil {
		t.Fatalf("user pictures = %s", response.Body)
	}
	for _, row := range page.Sections {
		if row.Query != "" {
			t.Fatalf("row %+v carries a query", row)
		}
	}
	page = get("/api/suggest.json?browse=users&section=alice", bobPass)
	if page.Level != "groups" || page.Count != 2 || len(page.Groups) != 2 ||
		page.Groups[0].Title != "Summer" || page.Groups[1].Title != "print these" {
		t.Fatalf("alice's groups = %+v", page)
	}
	for _, group := range page.Groups {
		var photos searchPage
		response := adminCall{path: "/api/search.json?q=" +
			url.QueryEscape(group.Query), login: bobPass}.serve(routes)
		if err := json.Unmarshal(response.Body.Bytes(), &photos); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || group.Kind != "tag" ||
			photos.Total != group.Count || group.Count != 1 || len(group.Covers) != 1 {
			t.Fatalf("group %+v opens %d: %s", group, response.Code, response.Body)
		}
	}
	for _, login := range []string{bobPass, ""} {
		page = get("/api/suggest.json?browse=home", login)
		index := slices.IndexFunc(page.Categories, func(row browseRow) bool {
			return row.Key == "users"
		})
		if login == "" && index >= 0 || login != "" &&
			(index < 0 || page.Categories[index].Count != 2 ||
				index == 0 || page.Categories[index-1].Key != "albums") {
			t.Fatalf("home as %q = %+v", login, page.Categories)
		}
	}
	for _, test := range []struct{ path, login string }{
		{"/api/suggest.json?browse=users&section=nobody", bobPass},
		{"/api/suggest.json?browse=users&section=share", bobPass},
		{"/api/suggest.json?browse=users", ""},
	} {
		response := adminCall{path: test.path, login: test.login, peer: loopback}.serve(routes)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s as %q = %d %s", test.path, test.login, response.Code, response.Body)
		}
	}
	page = get("/api/suggest.json?browse=users&limit=1&around=bob", bobPass)
	if page.Offset != 1 || page.Total != 2 || len(page.Sections) != 1 ||
		page.Sections[0].Key != "bob" {
		t.Fatalf("users paging = %+v", page)
	}
	page = get("/api/suggest.json?browse=users&section=alice&q="+
		url.QueryEscape("year:2024 order by date asc"), bobPass)
	if page.Count != 1 || len(page.Groups) != 1 ||
		!strings.Contains(page.Groups[0].Query, "order by date asc") {
		t.Fatalf("scoped users = %+v", page)
	}
}

func TestAnOwnedPersonTagIsAnAlbumNotAPerson(t *testing.T) {
	gallery := usersBrowseGallery(t)
	accepted, err := gallery.acceptEvent(events.Event{
		Type: "userAction", ID: "personal-person", TargetIDs: []string{searchFirstID},
		Actions: []events.Action{{Action: "addTag", Value: "@alice/person/Bob"}},
	})
	if err != nil || !accepted {
		t.Fatalf("personal person tag = %v, %v", accepted, err)
	}
	routes := gallery.routes()
	for _, category := range []string{"albums", "people"} {
		response := adminCall{path: "/api/suggest.json?browse=" + category +
			"&section=2024", login: alicePass}.serve(routes)
		var page browsePage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		found := slices.ContainsFunc(page.Groups, func(group browseGroup) bool {
			return group.Title == "@alice/person/Bob" && group.Kind == "tag"
		})
		if response.Code != http.StatusOK || found != (category == "albums") ||
			category == "people" && len(page.Groups) != 0 {
			t.Fatalf("owned person in %s = %d %s", category, response.Code, response.Body)
		}
	}
}

func TestUsersRowsKeepEmptyUsersAndHideInvisiblePictures(t *testing.T) {
	gallery := usersBrowseGallery(t)
	current, err := gallery.newAccess([]userConfig{
		{Username: "zoo", Password: "{PLAIN}pb", Filter: text("not id:" + searchFirstID)},
		{Username: "undated", Admin: true, Picture: searchFirstID},
	})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	gallery.config.Webapp = &webappConfig{Pages: &pagesConfig{Disabled: []string{"date"}}}
	routes := gallery.routes()
	for _, section := range []string{"", "&section=undated"} {
		response := adminCall{path: "/api/suggest.json?browse=users" + section,
			login: "zoo:pb"}.serve(routes)
		var page browsePage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || page.Count != 0 ||
			strings.Contains(response.Body.String(), `"cover"`) {
			t.Fatalf("empty users = %d %s", response.Code, response.Body)
		}
		if section == "" && (page.Total != 2 || len(page.Sections) != 2 ||
			page.Sections[0].Key != "undated" || page.Sections[1].Key != "zoo") {
			t.Fatalf("username order = %+v", page)
		}
		if section != "" && (page.Total != 0 || len(page.Groups) != 0 ||
			len(page.Sections) != 0) {
			t.Fatalf("empty user's rail = %+v", page)
		}
	}
}

func peopleBrowseGallery(t *testing.T) *Gallery {
	t.Helper()
	var raw []json.RawMessage
	for index := range 9 {
		value, width := float64(index)/10, 0.1
		if index >= 5 {
			value += 3
		}
		if index >= 7 {
			value += 3
		}
		if index == 1 {
			width = 0.3
		} else if index == 6 {
			width = 0.25
		}
		face := peopleFace(peopleModel, value, width, width)
		face["x"], face["y"] = (1-width)/2, (1-width)/2
		faces := []map[string]any{face}
		if index == 0 {
			faces = append(faces, peopleFace(peopleModel, 3.5, 0.08, 0.08))
		}
		entry := peopleEntry(t, index+1, faces...)
		entry.Fields["date"] = "2025-01-01"
		if index == 0 || index == 1 || index == 6 {
			entry.Fields["date"] = "2024-01-01"
		}
		entry.Fields["previews"] = []string{
			fmt.Sprintf("%d-image-preview-128.jpg", index+1),
		}
		encoded, err := json.Marshal(entry.Fields)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, encoded)
	}
	return stateTestGallery(t, raw)
}

func TestPeopleListsUnnamedGroupsWhoseQueryMatchesTheirCount(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=people", &page)
	if page.Count != 7 || len(page.Sections) != 2 ||
		page.Sections[0].Key != "2024" || page.Sections[1].Key != "2025" {
		t.Fatalf("people sections = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=home", &page)
	if index := slices.IndexFunc(page.Categories, func(row browseRow) bool {
		return row.Key == "people"
	}); index < 0 || page.Categories[index].Count != 7 {
		t.Fatalf("people category = %+v", page.Categories)
	}
	for _, year := range []string{"2024", "2025"} {
		searchResponse(t, gallery,
			"/api/suggest.json?browse=people&section="+year+
				"&q="+url.QueryEscape("year:"+year+" order by date asc"), &page)
		if len(page.Groups) != 2 {
			t.Fatalf("people %s groups = %+v", year, page.Groups)
		}
		for _, group := range page.Groups {
			if group.Kind != "person" || group.Title != "Unnamed person" {
				t.Fatalf("unnamed card = %+v", group)
			}
			var photos searchPage
			searchResponse(t, gallery, "/api/search.json?q="+
				url.QueryEscape(group.Query), &photos)
			if photos.Total != group.Count || len(group.Covers) != 1 ||
				!slices.ContainsFunc(photos.Items, func(item searchItem) bool {
					return item.ID == group.Covers[0].ID
				}) {
				t.Fatalf("card = %+v; photos = %+v", group, photos)
			}
			coverID, count := 2, 2
			size := "222.2% 222.2%"
			if strings.Contains(group.Key, fmt.Sprintf("%040x", 7)) {
				coverID, size = 7, "266.7% 266.7%"
			}
			if year == "2025" {
				coverID, count, size = 3, 3, "666.7% 666.7%"
				if strings.Contains(group.Key, fmt.Sprintf("%040x", 7)) {
					coverID, count = 6, 1
				}
			}
			if group.Count != count || group.Covers[0].ID != fmt.Sprintf("%040x", coverID) ||
				group.Face == nil || group.Face.Size != size ||
				group.Face.Position != "50.0% 50.0%" {
				t.Fatalf("face cover %s = %+v, crop = %+v", year, group, group.Face)
			}
		}
	}
}

func TestPeopleNamedCoverUsesVisibleFacesAcrossFoldedGroups(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	for index, name := range []string{"Anna", "anna"} {
		id := 3
		if index == 1 {
			id = 7
		}
		accepted, err := gallery.acceptEvent(events.Event{
			Type: "userAction", ID: fmt.Sprintf("name-%d", index),
			TargetIDs: []string{fmt.Sprintf("%040x", id)},
			Actions:   []events.Action{{Action: "addTag", Value: "person/" + name}},
		})
		if err != nil || !accepted {
			t.Fatalf("accept = %v, %v", accepted, err)
		}
	}
	filterSearchGallery(t, gallery, "not id:"+fmt.Sprintf("%040x", 2))
	var page browsePage
	searchResponse(t, gallery,
		"/api/suggest.json?browse=people&section=2024", &page)
	if len(page.Groups) != 1 || page.Groups[0].Count != 2 {
		t.Fatalf("folded cards = %+v", page.Groups)
	}
	group := page.Groups[0]
	if len(group.Covers) != 1 || group.Covers[0].ID != fmt.Sprintf("%040x", 7) ||
		group.Face == nil || group.Face.Size != "266.7% 266.7%" ||
		group.Face.Position != "50.0% 50.0%" {
		t.Fatalf("visible folded cover = %+v, crop = %+v", group, group.Face)
	}
	var photos searchPage
	searchResponse(t, gallery, "/api/search.json?q="+
		url.QueryEscape(group.Query), &photos)
	if photos.Total != group.Count {
		t.Fatalf("folded count = %d; query returned %d", group.Count, photos.Total)
	}
}

func TestANamedGroupHasOneCardWithAFaceCover(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	accepted, err := gallery.acceptEvent(events.Event{
		Type: "userAction", ID: "name-anna",
		TargetIDs: []string{fmt.Sprintf("%040x", 3)},
		Actions:   []events.Action{{Action: "addTag", Value: "person/Anna"}},
	})
	if err != nil || !accepted {
		t.Fatalf("accept = %v, %v", accepted, err)
	}
	var page browsePage
	searchResponse(t, gallery,
		"/api/suggest.json?browse=people&section=2024", &page)
	anna := slices.IndexFunc(page.Groups, func(group browseGroup) bool {
		return group.Title == "Anna"
	})
	if len(page.Groups) != 2 || anna < 0 || page.Groups[anna].Count != 2 ||
		page.Groups[1-anna].Key != "face:"+fmt.Sprintf("%040x", 7)+".0" {
		t.Fatalf("named cards = %+v", page.Groups)
	}
	group := page.Groups[anna]
	if group.Face == nil || group.Face.Size != "222.2% 222.2%" ||
		group.Face.Position != "50.0% 50.0%" ||
		len(group.Covers) != 1 || group.Covers[0].ID != fmt.Sprintf("%040x", 2) {
		t.Fatalf("named face cover = %+v", group)
	}
}

func TestAHiddenSeedHidesTheUnnamedCard(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	filterSearchGallery(t, gallery, "not id:"+fmt.Sprintf("%040x", 2))
	var page browsePage
	searchResponse(t, gallery,
		"/api/suggest.json?browse=people&section=2024", &page)
	if len(page.Groups) != 1 ||
		page.Groups[0].Key != "face:"+fmt.Sprintf("%040x", 7)+".0" ||
		page.Groups[0].Count != 2 {
		t.Fatalf("visible cards = %+v", page.Groups)
	}
	var photos searchPage
	searchResponse(t, gallery, "/api/search.json?q="+
		url.QueryEscape(page.Groups[0].Query), &photos)
	if photos.Total != 2 {
		t.Fatalf("visible card query = %+v", photos)
	}
	if len(page.Groups[0].Covers) != 1 ||
		page.Groups[0].Covers[0].ID != fmt.Sprintf("%040x", 7) ||
		page.Groups[0].Face == nil {
		t.Fatalf("visible face cover = %+v", page.Groups[0])
	}
}

func TestBrowseHomeCountsDistinctVisibleMembersAndRealCategories(t *testing.T) {
	gallery := browseTestGallery(t)
	var home browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=home", &home)
	if home.Level != "home" || home.Count != 5 || len(home.Categories) != 7 {
		t.Fatalf("home = %+v", home)
	}
	want := []int{3, 3, 5, 3, 4, 3, 5}
	keys := []string{"years", "people", "stories", "trips", "albums", "places", "all"}
	for index, row := range home.Categories {
		if row.Key != keys[index] || row.Count != want[index] {
			t.Fatalf("category = %+v", row)
		}
	}
	filterSearchGallery(t, gallery, "tag:summer")
	searchResponse(t, gallery, "/api/suggest.json?browse=home&q=year:2024", &home)
	if home.Count != 2 || home.Categories[len(home.Categories)-1].Count != 2 {
		t.Fatalf("filtered home = %+v", home)
	}
	var photos searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(home.Categories[len(home.Categories)-1].Query), &photos)
	if photos.Total != 2 {
		t.Fatalf("home all query = %+v", photos)
	}
}

func TestBrowseGroupsKeepCompleteQueriesCaseAndStillCovers(t *testing.T) {
	gallery := browseTestGallery(t)
	for _, category := range []string{"years", "people", "trips", "albums", "places"} {
		var page browsePage
		path := "/api/suggest.json?browse=" + category + "&section=2024&q=" + url.QueryEscape("(tag:summer or id:"+searchThirdID+") order by date asc")
		searchResponse(t, gallery, path, &page)
		if page.Count != 2 || page.Total != len(page.Groups) {
			t.Fatalf("%s = %+v", category, page)
		}
		for _, group := range page.Groups {
			var photos searchPage
			searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(group.Query), &photos)
			if photos.Total != group.Count {
				t.Fatalf("%s count=%d query=%q returned=%d", group.Key, group.Count, group.Query, photos.Total)
			}
			if len(group.Covers) == 0 || len(group.Covers) > browseCoverCount {
				t.Fatalf("covers = %+v", group)
			}
			for _, cover := range group.Covers {
				if !slices.ContainsFunc(photos.Items, func(item searchItem) bool { return item.ID == cover.ID }) {
					t.Fatalf("cover outside query: %+v", group)
				}
				for _, preview := range cover.Previews {
					if !strings.Contains(preview, "-image-preview-") || strings.HasSuffix(preview, ".mp4") {
						t.Fatal(preview)
					}
				}
			}
			if (group.Key == "tag:summer" || group.Kind == "person" || group.Kind == "journey" || group.Kind == "city") &&
				(group.Count != 2 || category != "years" && group.Covers[0].ID != searchFirstID) {
				t.Fatalf("merged/tied cover = %+v", group)
			}
			if group.Key == "tag:summer" && group.Title != "Summer" {
				t.Fatalf("display spelling = %+v", group)
			}
			if group.Covers[0].ID == searchFirstID && !slices.Equal(group.Covers[0].Previews, []string{"a-image-preview-128.jpg", "a-image-preview-800.jpg"}) {
				t.Fatalf("preview order = %+v", group)
			}
		}
		if category == "albums" {
			keys := []string{}
			for _, group := range page.Groups {
				keys = append(keys, group.Key)
			}
			if !slices.Contains(keys, "folder:Trips") || !slices.Contains(keys, "folder:trips") || !slices.Contains(keys, "tag:person/") ||
				slices.Contains(keys, "tag:person/anna") {
				t.Fatalf("album identity = %v", keys)
			}
		}
	}
}

func TestBrowseFolderTitlesKeepFullPathsAndExactMembership(t *testing.T) {
	const tagOnlyID = "dddddddddddddddddddddddddddddddddddddddd"
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","date":"2024-06-01","files":[{"filename":"trips/beach/a.jpg"}],"tags":["beach"]}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","date":"2024-06-01","files":[{"filename":"family/beach/b.jpg"}]}`),
		json.RawMessage(`{"id":"` + searchThirdID + `","date":"2024-06-01","files":[{"filename":"trips/beach/day2/c.jpg"}]}`),
		json.RawMessage(`{"id":"` + tagOnlyID + `","date":"2024-06-01","tags":["beach"]}`),
	})
	for _, category := range []string{"albums", "years"} {
		t.Run(category, func(t *testing.T) {
			want := []struct {
				key, kind, title, query string
				ids                     []string
			}{
				{"folder:trips/beach", "folder", "trips/beach",
					`(year:2024) (path:"trips/beach")`, []string{searchFirstID}},
				{"folder:family/beach", "folder", "family/beach",
					`(year:2024) (path:"family/beach")`, []string{searchSecondID}},
				{"folder:trips/beach/day2", "folder", "trips/beach/day2",
					`(year:2024) (path:"trips/beach/day2")`, []string{searchThirdID}},
				{"tag:beach", "tag", "beach",
					`(year:2024) (tag:"beach")`, []string{searchFirstID, tagOnlyID}},
			}
			var page browsePage
			searchResponse(t, gallery,
				"/api/suggest.json?browse="+category+"&section=2024", &page)
			groups := map[string]browseGroup{}
			for _, group := range page.Groups {
				groups[group.Key] = group
			}
			total := len(want)
			if category == "years" {
				total++
				if group, found := groups["all:2024"]; !found || group.Count != 4 {
					t.Errorf("all photos = %+v, found %v", group, found)
				}
			}
			if page.Count != 4 || page.Total != total || len(page.Groups) != total {
				t.Fatalf("page = %+v", page)
			}
			for _, test := range want {
				t.Run(test.key, func(t *testing.T) {
					group, found := groups[test.key]
					if !found {
						t.Fatalf("missing group %s", test.key)
					}
					if group.Kind != test.kind || group.Title != test.title ||
						group.Query != test.query || group.Count != len(test.ids) {
						t.Errorf("group = %+v, want %+v", group, test)
					}
					var photos searchPage
					searchResponse(t, gallery, "/api/search.json?q="+
						url.QueryEscape(group.Query), &photos)
					ids := []string{}
					for _, item := range photos.Items {
						ids = append(ids, item.ID)
					}
					slices.Sort(ids)
					if photos.Total != len(test.ids) || !slices.Equal(ids, test.ids) {
						t.Errorf("query %q returned %v, want %v", group.Query, ids, test.ids)
					}
				})
			}
		})
	}
}

func TestBrowseSectionsKeepUndatedAndCrossYearMembership(t *testing.T) {
	gallery := browseTestGallery(t)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=albums", &page)
	if len(page.Sections) != 3 || page.Sections[0].Key != "2024" || page.Sections[1].Key != "2025" ||
		page.Sections[2].Key != "undated" || page.Count != 4 {
		t.Fatalf("sections = %+v", page)
	}
	for offset, key := range []string{"2024", "2025", "undated"} {
		searchResponse(t, gallery,
			"/api/suggest.json?browse=albums&limit=1&around="+key, &page)
		if page.Offset != offset || page.Total != 3 || page.Count != 4 ||
			len(page.Sections) != 1 || page.Sections[0].Key != key {
			t.Fatalf("section anchor %s = %+v", key, page)
		}
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=undated", &page)
	if page.Count != 1 || len(page.Groups) != 1 {
		t.Fatalf("undated = %+v", page)
	}
	var photos searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(page.Groups[0].Query), &photos)
	if photos.Total != 1 || photos.Items[0].Date != "broken" {
		t.Fatalf("undated query = %+v", photos)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=trips&section=2025", &page)
	if page.Count != 1 || page.Groups[0].Count != 1 || len(page.Groups[0].Covers) != 0 {
		t.Fatalf("trip without previews = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=years", &page)
	if page.Count != 3 || len(page.Sections) != 2 {
		t.Fatalf("dated years = %+v", page)
	}
}

func TestBrowseUserFilterRemovesHiddenCountsCoversAndAnchors(t *testing.T) {
	gallery := browseTestGallery(t)
	filterSearchGallery(t, gallery, "id:"+searchSecondID)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024", &page)
	if page.Count != 1 || len(page.Groups) != 2 {
		t.Fatalf("visible groups = %+v", page)
	}
	for _, group := range page.Groups {
		if group.Count != 1 || len(group.Covers) != 1 || group.Covers[0].ID != searchSecondID {
			t.Fatalf("hidden member leak = %+v", group)
		}
	}
	if response := searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024&around=folder:Trips", nil); response.Code != http.StatusNotFound {
		t.Fatalf("hidden anchor = %d", response.Code)
	}
}

func TestBrowsePagesReachAllGroupsAndRestoreStableAnchors(t *testing.T) {
	entries := []json.RawMessage{}
	for index := 0; index < 1201; index++ {
		entries = append(entries, json.RawMessage(fmt.Sprintf(`{"id":"%040x","date":"2024-01-01","tags":["album%04d"]}`, index+1, index)))
	}
	gallery := stateTestGallery(t, entries)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024&limit=48&offset=1200", &page)
	if page.Count != 1201 || page.Total != 1201 || page.Offset != 1200 || len(page.Groups) != 1 || page.Groups[0].Key != "tag:album1200" {
		t.Fatalf("last page = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024&limit=48&around=tag:album1200", &page)
	if page.Offset != 1200 || len(page.Groups) != 1 {
		t.Fatalf("around = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024&offset=9999", &page)
	if len(page.Groups) != 0 || page.Total != 1201 {
		t.Fatalf("past end = %+v", page)
	}
	var body map[string]any
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2023", &body)
	if body["offset"] != float64(0) || body["total"] != float64(0) || len(body["groups"].([]any)) != 0 {
		t.Fatalf("empty wire = %#v", body)
	}
	accepted, err := gallery.acceptEvent(events.Event{
		Type: "userAction", ID: "rerank-browse", TargetIDs: []string{fmt.Sprintf("%040x", 1)},
		Actions: []events.Action{{Action: "addTag", Value: "album1200"}},
	})
	if err != nil || !accepted {
		t.Fatalf("accept = %v, %v", accepted, err)
	}
	searchResponse(t, gallery,
		"/api/suggest.json?browse=albums&section=2024&limit=48&around=tag:album1200", &page)
	if page.Offset != 1200 || page.Total != 1201 || len(page.Groups) != 1 ||
		page.Groups[0].Key != "tag:album1200" || page.Groups[0].Count != 2 {
		t.Fatalf("reranked anchor = %+v", page)
	}
	var photos searchPage
	searchResponse(t, gallery, "/api/search.json?q="+
		url.QueryEscape(page.Groups[0].Query), &photos)
	if photos.Total != 2 {
		t.Fatalf("reranked group query = %+v", photos)
	}
}

func TestBrowseFlagsNeverBroadenDisabledCategories(t *testing.T) {
	gallery := browseTestGallery(t)
	gallery.config.Webapp = &webappConfig{Pages: &pagesConfig{Disabled: []string{"date", "tag", "map"}}}
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=home", &page)
	if len(page.Categories) != 2 || page.Categories[0].Key != "albums" || page.Categories[0].Count != 3 {
		t.Fatalf("flags = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=albums", &page)
	if len(page.Sections) != 1 || page.Sections[0].Key != "all" {
		t.Fatalf("all dates = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=all", &page)
	if len(page.Groups) != 2 || page.Groups[0].Kind != "folder" || page.Count != 3 {
		t.Fatalf("folder-only = %+v", page)
	}
	for _, category := range []string{"years", "people", "stories", "trips", "places"} {
		if response := searchResponse(t, gallery, "/api/suggest.json?browse="+category, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("%s=%d", category, response.Code)
		}
	}
	gallery.config.Webapp = nil
	for _, suffix := range []string{"browse=no", "browse=albums&browse=places", "browse=albums&limit=49", "browse=albums&offset=-1",
		"browse=albums&section=garbage", "browse=years&section=undated", "browse=home&section=2024", "browse=home&offset=1"} {
		if response := searchResponse(t, gallery, "/api/suggest.json?"+suffix, nil); response.Code != http.StatusBadRequest {
			t.Fatalf("%s=%d", suffix, response.Code)
		}
	}
	for _, suffix := range []string{"browse=albums&around=1900", "browse=albums&section=2024&around=tag:hidden"} {
		if response := searchResponse(t, gallery, "/api/suggest.json?"+suffix, nil); response.Code != http.StatusNotFound {
			t.Fatalf("%s=%d", suffix, response.Code)
		}
	}
}

func TestBrowseOrderedUnicodeScopeKeepsPredicateAndOrdering(t *testing.T) {
	for _, text := range []string{`tag:"café 😀" order by date asc`, "tag:\"line\nword\" order by date desc",
		`tag:"order by and/or" order by date desc`, `order by date asc`} {
		scope, order, err := browseScope(text)
		if err != nil {
			t.Fatal(err)
		}
		composed := browseQuery(scope, order, "year:2024", "tag:summer")
		if _, _, err := browseScope(composed); err != nil {
			t.Fatalf("%q: %v", composed, err)
		}
		if !strings.HasSuffix(composed, order) || !strings.Contains(composed, "(year:2024)") {
			t.Fatal(composed)
		}
	}
}

func TestBrowsePreparedYearFactsMatchExecutorNumericDates(t *testing.T) {
	entries := []json.RawMessage{}
	for index, date := range []string{"2024-01-01", "2e03-rest", "1e03-rest", "1e04-rest", "bad", "", "0000", "9999-12-01"} {
		entries = append(entries, json.RawMessage(fmt.Sprintf(`{"id":"%040x","date":%q,"tags":["album"]}`, index+1, date)))
	}
	gallery := stateTestGallery(t, entries)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=albums", &page)
	if len(page.Sections) != 5 || page.Sections[0].Key != "1000" || page.Sections[len(page.Sections)-1].Count != 4 {
		t.Fatalf("numeric date sections = %+v", page)
	}
	for _, section := range page.Sections {
		searchResponse(t, gallery, "/api/suggest.json?browse=albums&section="+section.Key, &page)
		var photos searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(page.Groups[0].Query), &photos)
		if photos.Total != page.Count || page.Groups[0].Count != page.Count {
			t.Fatalf("section %s = %+v; query returned %d", section.Key, page, photos.Total)
		}
	}
}

func TestBrowseGenerationFactsRebuildForAcceptedPersonTagsAndRestart(t *testing.T) {
	gallery := searchTestGallery(t)
	before := gallery.snapshot()
	accepted, err := gallery.acceptEvent(events.Event{Type: "userAction", ID: "browse-person",
		TargetIDs: []string{searchFirstID}, Actions: []events.Action{{Action: "addTag", Value: "person/Anna"}}})
	if err != nil || !accepted {
		t.Fatalf("accept = %v, %v", accepted, err)
	}
	for _, metadata := range before.metadata {
		if metadata.hasPerson {
			t.Fatal("accepted tag changed the old generation")
		}
	}
	restarted, err := loadGallery(stateTestConfig(t, gallery.DatabaseFile, gallery.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range []*Gallery{gallery, restarted} {
		var page browsePage
		searchResponse(t, current, "/api/suggest.json?browse=people&section=2026", &page)
		if page.Count != 1 || len(page.Groups) != 1 || page.Groups[0].Key != "person:person/anna" {
			t.Fatalf("projected person = %+v", page)
		}
	}
}

func TestBrowseIncompleteExperienceTagsRemainAlbums(t *testing.T) {
	for _, name := range []string{"experience/", "EXPERIENCE/   "} {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{
				"id": searchFirstID, "date": "2024-01-01",
				"tags": []string{name, "experience/Swim"},
			})
			if err != nil {
				t.Fatal(err)
			}
			gallery := stateTestGallery(t, []json.RawMessage{raw})
			var page browsePage
			searchResponse(t, gallery,
				"/api/suggest.json?browse=albums&section=2024", &page)
			if page.Count != 1 || len(page.Groups) != 1 {
				t.Fatalf("incomplete experience album = %+v", page)
			}
			group := page.Groups[0]
			if group.Kind != "tag" || group.Title != name || group.Count != 1 {
				t.Fatalf("incomplete experience group = %+v", group)
			}
			var photos searchPage
			searchResponse(t, gallery, "/api/search.json?q="+
				url.QueryEscape(group.Query), &photos)
			if photos.Total != 1 || photos.Items[0].ID != searchFirstID {
				t.Fatalf("incomplete experience query = %+v", photos)
			}
		})
	}
}

func TestBrowseWireKeepsPlainPagesAndThinCovers(t *testing.T) {
	gallery := browseTestGallery(t)
	for _, test := range []struct{ params, level, rows string }{
		{"home", "home", "categories"},
		{"albums", "sections", "sections"},
		{"albums&section=2024", "groups", "groups"},
	} {
		var body map[string]json.RawMessage
		searchResponse(t, gallery, "/api/suggest.json?browse="+test.params, &body)
		if len(body) != 10 || string(body["level"]) != `"`+test.level+`"` {
			t.Fatalf("plain page = %s", body)
		}
		for _, key := range []string{"categories", "sections", "groups"} {
			var rows []map[string]json.RawMessage
			if err := json.Unmarshal(body[key], &rows); err != nil {
				t.Fatal(err)
			}
			if rows == nil || (key == test.rows) != (len(rows) > 0) {
				t.Fatalf("%s rows = %s", key, body[key])
			}
			if key != "groups" {
				continue
			}
			for _, row := range rows {
				if len(row) != 6 {
					t.Fatalf("group fields = %s", row)
				}
				var covers []map[string]json.RawMessage
				if err := json.Unmarshal(row["covers"], &covers); err != nil {
					t.Fatal(err)
				}
				if covers == nil || len(covers) > browseCoverCount {
					t.Fatalf("covers = %s", row["covers"])
				}
				for _, cover := range covers {
					if len(cover) != 5 {
						t.Fatalf("cover fields = %s", cover)
					}
					for _, field := range []string{"id", "type", "width", "height", "previews"} {
						if _, found := cover[field]; !found {
							t.Fatalf("missing cover field %s: %s", field, cover)
						}
					}
				}
			}
		}
	}
}

func TestBrowseUnrepresentableNamesFailWithoutPartialGroups(t *testing.T) {
	raw, err := json.Marshal(map[string]any{
		"id": searchFirstID, "date": "2024-01-01",
		"tags": []string{"visible", `Anna's "summer\ trip"`},
	})
	if err != nil {
		t.Fatal(err)
	}
	gallery := stateTestGallery(t, []json.RawMessage{raw})
	response := searchResponse(t, gallery,
		"/api/suggest.json?browse=albums&section=2024", nil)
	if response.Code != http.StatusInternalServerError ||
		!strings.Contains(response.Body.String(), "cannot represent suggestion") ||
		strings.Contains(response.Body.String(), `"groups"`) {
		t.Fatalf("unrepresentable group = %d %s", response.Code, response.Body)
	}
}

func browseCoverGallery(t *testing.T, entries ...string) *Gallery {
	t.Helper()
	raws := []json.RawMessage{}
	for index, entry := range entries {
		raws = append(raws, json.RawMessage(fmt.Sprintf(`{"id":"%040x",%s}`, index+1, entry)))
	}
	return stateTestGallery(t, raws)
}

func TestBrowseGroupsSortOldestFirst(t *testing.T) {
	gallery := browseCoverGallery(t,
		`"date":"2024-02-01","files":[{"filename":"a/first.jpg"}]`,
		`"date":"2024-01-02","files":[{"filename":"a/second.jpg"}]`,
		`"date":"2024-01-01","files":[{"filename":"a/third.jpg"}]`,
		`"date":"2024-11-01","tags":["late"]`)
	var page browsePage
	searchResponse(t, gallery,
		"/api/suggest.json?browse=years&section=2024", &page)
	keys := []string{}
	for _, group := range page.Groups {
		keys = append(keys, group.Key)
	}
	want := []string{"all:2024", "folder:a", "tag:late"}
	if !slices.Equal(keys, want) {
		t.Fatalf("groups = %v, want %v", keys, want)
	}
}

func TestBrowseYearCardNamesItsYear(t *testing.T) {
	gallery := browseCoverGallery(t,
		`"date":"2024-06-02","files":[{"filename":"a/first.jpg"}]`,
		`"date":"2024-06-01","files":[{"filename":"b/second.jpg"}]`)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=years&section=2024", &page)
	if len(page.Groups) == 0 || page.Groups[0].Kind != "all" || page.Groups[0].Title != "All of 2024" {
		t.Fatalf("groups = %+v", page.Groups)
	}
}

func TestBrowseGroupsTakeTheRunnerUpWhenTheCoverIsTaken(t *testing.T) {
	gallery := browseCoverGallery(t,
		`"date":"2024-06-02","tags":["cars","solo"],"previews":["a-image-preview-128.jpg"]`,
		`"date":"2024-06-01","tags":["cars"],"previews":["b-image-preview-128.jpg"]`)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=years&section=2024", &page)
	covers := map[string]string{}
	for _, group := range page.Groups {
		covers[group.Title] = group.Covers[0].ID
	}
	want := map[string]string{
		"All of 2024": fmt.Sprintf("%040x", 1),
		"cars":        fmt.Sprintf("%040x", 2),
		"solo":        fmt.Sprintf("%040x", 1),
	}
	if !maps.Equal(covers, want) {
		t.Fatalf("covers = %v, want %v", covers, want)
	}
}

func TestBrowseGroupsKeepTheCoverWhenTheRunnerUpIsTaken(t *testing.T) {
	gallery := browseCoverGallery(t,
		`"date":"2024-06-02","files":[{"filename":"Trips/a.jpg"}],"tags":["cars"],"previews":["a-image-preview-128.jpg"]`,
		`"date":"2024-06-01","files":[{"filename":"Trips/b.jpg"}],"tags":["cars"],"previews":["b-image-preview-128.jpg"]`)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=years&section=2024", &page)
	covers := map[string]string{}
	for _, group := range page.Groups {
		covers[group.Title] = group.Covers[0].ID
	}
	want := map[string]string{
		"All of 2024": fmt.Sprintf("%040x", 1),
		"Trips":       fmt.Sprintf("%040x", 2),
		"cars":        fmt.Sprintf("%040x", 1),
	}
	if !maps.Equal(covers, want) {
		t.Fatalf("covers = %v, want %v", covers, want)
	}
}

func TestBrowseGroupsPreferCoversTheEarlierCardsDoNotShow(t *testing.T) {
	entries := []string{`"date":"2024-01-01","files":[{"filename":"older/a.jpg"}],"previews":["o-image-preview-128.jpg"]`}
	for index := range 8 {
		entries = append(entries, fmt.Sprintf(
			`"date":"2024-06-0%d","files":[{"filename":"cars/%d.jpg"}],"previews":["%d-image-preview-128.jpg"]`,
			index+1, index, index))
	}
	gallery := browseCoverGallery(t, entries...)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=years&section=2024", &page)
	shown := map[string]string{}
	for _, group := range page.Groups {
		for _, cover := range group.Covers {
			if shown[cover.ID] != "" {
				t.Fatalf("%s and %s both show %s", shown[cover.ID], group.Title, cover.ID)
			}
			shown[cover.ID] = group.Title
		}
	}
	if len(shown) != 2*browseCoverCount+1 {
		t.Fatalf("covers = %v, want %d distinct", shown, 2*browseCoverCount+1)
	}
}

func TestBrowseSectionDropsAllPhotosForOneFolderOfTheSameCount(t *testing.T) {
	gallery := browseCoverGallery(t,
		`"date":"2024-06-02","files":[{"filename":"Trips/a.jpg"}],"previews":["a-image-preview-128.jpg"]`,
		`"date":"2024-06-01","files":[{"filename":"Trips/b.jpg"}],"previews":["b-image-preview-128.jpg"]`)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=years&section=2024", &page)
	if page.Total != 1 || len(page.Groups) != 1 || page.Groups[0].Title != "Trips" {
		t.Fatalf("groups = %+v", page.Groups)
	}
}

func TestBrowseGroupsShowUpToFourNewestStillCovers(t *testing.T) {
	for count := range 6 {
		entries := []string{}
		for index := range count {
			entries = append(entries, fmt.Sprintf(`"date":"2024-06-0%d","tags":["cars"],"previews":["%d-image-preview-128.jpg"]`, index+1, index))
		}
		entries = append(entries,
			`"date":"2024-06-09","tags":["cars"]`,
			`"date":"2024-06-09","tags":["cars"],"type":"video","previews":["v-image-preview-128.jpg","v-video-preview.mp4"]`)
		gallery := browseCoverGallery(t, entries...)
		var page browsePage
		searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024", &page)
		ids := []string{}
		for _, cover := range page.Groups[0].Covers {
			ids = append(ids, cover.ID)
		}
		want := []string{fmt.Sprintf("%040x", count+2)}
		for index := count; index > 0 && len(want) < browseCoverCount; index-- {
			want = append(want, fmt.Sprintf("%040x", index))
		}
		if page.Groups[0].Count != count+2 || !slices.Equal(ids, want) {
			t.Fatalf("%d members: covers = %v, want %v", count, ids, want)
		}
	}
}

func TestBrowseGroupsBreakEqualDatesByID(t *testing.T) {
	gallery := browseCoverGallery(t,
		`"date":"2024-06-01","tags":["cars"],"previews":["a-image-preview-128.jpg"]`,
		`"date":"2024-06-01","tags":["cars"],"previews":["b-image-preview-128.jpg"]`,
		`"date":"2024-06-01","tags":["cars"],"previews":["c-image-preview-128.jpg"]`)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024", &page)
	ids := []string{}
	for _, cover := range page.Groups[0].Covers {
		ids = append(ids, cover.ID)
	}
	want := []string{fmt.Sprintf("%040x", 1), fmt.Sprintf("%040x", 2), fmt.Sprintf("%040x", 3)}
	if !slices.Equal(ids, want) {
		t.Fatalf("covers = %v, want %v", ids, want)
	}
}

func TestBrowsePersonWithoutFaceKeepsOneCover(t *testing.T) {
	gallery := browseCoverGallery(t,
		`"date":"2024-06-01","tags":["person/Anna"],"previews":["a-image-preview-128.jpg"]`,
		`"date":"2024-06-02","tags":["person/Anna"],"previews":["b-image-preview-128.jpg"]`,
		`"date":"2024-06-03","tags":["person/Anna"],"previews":["c-image-preview-128.jpg"]`)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=people&section=2024", &page)
	for _, group := range page.Groups {
		if group.Kind == "person" && len(group.Covers) != 1 {
			t.Fatalf("person covers = %+v", group)
		}
	}
	if !slices.ContainsFunc(page.Groups, func(group browseGroup) bool { return group.Kind == "person" }) {
		t.Fatalf("no person group: %+v", page.Groups)
	}
}

func TestPeopleObjectCardMatchesSearchWithoutFaceGroups(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"one","date":"2024-01-01","objects":[{"class":"Person"},{"class":"person"}]}`),
		json.RawMessage(`{"id":"two","date":"2024-01-01","objects":[{"class":"horse"}]}`),
		json.RawMessage(`{"id":"three","date":"2025-01-01","objects":[{"class":"person"}]}`),
	})
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=people&section=2024", &page)
	if len(page.Groups) != 1 || page.Groups[0].Key != "object:person" || page.Groups[0].Count != 1 {
		t.Fatalf("people groups = %+v", page.Groups)
	}
	var photos searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(page.Groups[0].Query), &photos)
	if photos.Total != 1 || photos.Items[0].ID != "one" {
		t.Fatalf("people photos = %+v", photos)
	}
}

// One dated photo showing a person box and one face per value.
func crowdPhoto(t *testing.T, id int, date string, values ...float64) json.RawMessage {
	t.Helper()
	var faces []map[string]any
	for _, value := range values {
		faces = append(faces, peopleFace(peopleModel, value, 0.1, 0.1))
	}
	raw, err := json.Marshal(map[string]any{
		"id": fmt.Sprintf("%040x", id), "type": "image", "date": date,
		"width": 1000, "height": 1000, "faces": faces,
		"objects": []map[string]any{{"class": "person"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func peopleRail(t *testing.T, gallery *Gallery) (keys []string) {
	t.Helper()
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=people&section=2024", &page)
	for _, group := range page.Groups {
		keys = append(keys, group.Key)
	}
	return keys
}

func TestAPersonAloneInFewPhotosComesBeforeOneInManyCrowds(t *testing.T) {
	var raw []json.RawMessage
	for id := 1; id <= 4; id++ {
		other := float64(10 * id)
		raw = append(raw, crowdPhoto(t, id, "2024-01-01", 0, other, other+3, other+6))
	}
	for id := 5; id <= 7; id++ {
		raw = append(raw, crowdPhoto(t, id, "2024-05-01", 5))
	}
	gallery := stateTestGallery(t, raw)
	want := []string{"object:person",
		fmt.Sprintf("face:%040x.0", 5), fmt.Sprintf("face:%040x.0", 1)}
	if got := peopleRail(t, gallery); !slices.Equal(got, want) {
		t.Fatalf("cards = %v, want %v", got, want)
	}
}

func TestAFilteredPhotoGivesNoPoints(t *testing.T) {
	var raw []json.RawMessage
	for id := 1; id <= 4; id++ {
		raw = append(raw, crowdPhoto(t, id, "2024-01-01", 0))
	}
	for id := 5; id <= 7; id++ {
		raw = append(raw, crowdPhoto(t, id, "2024-01-01", 5))
	}
	gallery := stateTestGallery(t, raw)
	first := fmt.Sprintf("face:%040x.0", 1)
	second := fmt.Sprintf("face:%040x.0", 5)
	if got := peopleRail(t, gallery); !slices.Equal(got,
		[]string{"object:person", first, second}) {
		t.Fatalf("all photos: cards = %v", got)
	}
	filterSearchGallery(t, gallery, fmt.Sprintf("not id:%040x not id:%040x", 3, 4))
	if got := peopleRail(t, gallery); !slices.Equal(got,
		[]string{"object:person", second, first}) {
		t.Fatalf("two photos filtered: cards = %v", got)
	}
}

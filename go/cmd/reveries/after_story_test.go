package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const quotedTrip = `journey/trip/The "Big" one`

func relatedPhoto(number int, date, city, vector string, tags ...string) json.RawMessage {
	encoded, _ := json.Marshal(tags)
	fields := fmt.Sprintf(`{"id":%q,"type":"image","date":%q,"tags":%s,"city":%q,`+
		`"previews":["p%d-image-preview-128.jpg"]`, discoverID(number), date, encoded, city, number)
	if vector != "" {
		fields += `,"semanticEmbedding":{"schema":1,"model":"siglip","version":"test",` +
			`"encoding":"float32","dimensions":2,"data":` + vector + `}`
	}
	return json.RawMessage(fields + "}")
}

func endCardScreen(t *testing.T, key string) string {
	t.Helper()
	text, err := storyQuery(key, "")
	if err != nil {
		t.Fatal(err)
	}
	return "browse=after&q=" + url.QueryEscape(text)
}

// Each earlier story has one thing in common with May 2024.
func relatedGallery(t *testing.T) *Gallery {
	t.Helper()
	return stateTestGallery(t, []json.RawMessage{
		relatedPhoto(1, "2023-05-10T10:00:00Z", "Porto", "[0,1]"),
		relatedPhoto(2, "2023-08-01T10:00:00Z", "", "", "person/Anna"),
		relatedPhoto(3, "2023-09-01T10:00:00Z", "Lisbon", ""),
		relatedPhoto(4, "2023-11-01T10:00:00Z", "", "[1,0.1]"),
		relatedPhoto(5, "2024-05-08T10:00:00Z", "Lisbon", "[1,0]", "person/Anna", "person/Ben"),
		relatedPhoto(6, "2024-05-08T10:05:00Z", "Lisbon", "", "person/anna"),
		relatedPhoto(7, "2024-07-01T10:00:00Z", "", "", quotedTrip),
		relatedPhoto(8, "2024-10-01T10:00:00Z", "Lisbon", "", "person/Anna", "person/Ben"),
		relatedPhoto(9, "", "", ""),
	})
}

func TestRelatedStories(t *testing.T) {
	gallery := relatedGallery(t)
	routes := gallery.routes()
	card := func(key string) []string {
		t.Helper()
		rows, _ := storyRows(t, routes, nil, endCardScreen(t, key))
		return rows
	}
	all := []string{
		`Next · The "Big" one (1): 7`,
		"With Anna · August 2023 (1): 2",
		"In Lisbon · September 2023 (1): 3",
		"Same week, another year · May 2023 (1): 1",
		"Looks similar · November 2023 (1): 4",
	}
	if got := card("2024-05"); !slices.Equal(got, all) {
		t.Errorf("after May 2024 = %q, want %q", got, all)
	}
	// Nothing is earlier than August 2023, so May 2024 is both next and the one with Anna.
	want := []string{"Next · September 2023 (1): 3", "With Anna · May 2024 (2): 5 6"}
	if got := card("2023-08"); !slices.Equal(got, want) {
		t.Errorf("after August 2023 = %q, want %q", got, want)
	}
	// The photos without a date follow the newest dated story and are the last.
	if got := card("2024-10"); len(got) == 0 || got[0] != "Next · Without a date (1): 9" {
		t.Errorf("after October 2024 = %q", got)
	}
	for _, row := range card("folder/") {
		if strings.HasPrefix(row, "Next") {
			t.Errorf("after the last story: %s", row)
		}
	}
	for limit, test := range []struct {
		flag string
		rows []string
	}{
		{"people", slices.Delete(slices.Clone(all), 1, 2)},
		{"map", slices.Delete(slices.Clone(all), 2, 3)},
		{"similar", all[:4]},
	} {
		gallery.config.Webapp = &webappConfig{Pages: &pagesConfig{Disabled: []string{test.flag}}}
		response := searchResponse(t, gallery,
			fmt.Sprintf("/api/suggest.json?limit=%d&%s", 30+limit, endCardScreen(t, "2024-05")), nil)
		for _, row := range test.rows {
			title, _, _ := strings.Cut(row, " (")
			encoded, _ := json.Marshal(title)
			if !strings.Contains(response.Body.String(), string(encoded)) {
				t.Errorf("%s disabled: %s is missing from %s", test.flag, title, response.Body)
			}
		}
		var page browsePage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || len(page.Sections) != len(test.rows) {
			t.Errorf("%s disabled = %+v, %v", test.flag, page.Sections, err)
		}
	}

	for limit, flag := range []string{"date", "tag", "journey"} {
		gallery.config.Webapp = &webappConfig{Pages: &pagesConfig{Disabled: []string{flag}}}
		response := searchResponse(t, gallery, "/api/suggest.json?"+endCardScreen(t, "2024-05"), nil)
		if response.Code != http.StatusBadRequest {
			t.Errorf("end card with %s disabled = %d", flag, response.Code)
		}
		var page searchPage
		searchResponse(t, gallery, fmt.Sprintf("/api/search.json?limit=%d&q=story:2024-05", 30+limit), &page)
		if page.Story != nil {
			t.Errorf("story of a list with %s disabled = %+v", flag, page.Story)
		}
	}
}

func TestSearchNamesTheStory(t *testing.T) {
	gallery := relatedGallery(t)
	plain := func(key string) string {
		text, err := storyQuery(key, "")
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	for _, test := range []struct {
		text string
		want *storyPlace
	}{
		{plain("2024-05"), &storyPlace{Query: plain("2024-05")}},
		{plain(quotedTrip), &storyPlace{Query: plain(quotedTrip)}},
		{`(story:"2024-05") (dog) order by date asc`, &storyPlace{Search: "dog", Query: plain("2024-05")}},
		{`story:2024-05 tag:a or tag:b`, &storyPlace{Search: "tag:a or tag:b", Query: plain("2024-05")}},
		{`(story:"2024-05" or story:"2024-07")`, nil},
		{`not story:"2024-05"`, nil},
		{`tag:person/Anna`, nil},
		{``, nil},
	} {
		var page searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(test.text), &page)
		if (page.Story == nil) != (test.want == nil) || page.Story != nil && *page.Story != *test.want {
			t.Errorf("story of %s = %+v, want %+v", test.text, page.Story, test.want)
		}
	}
}

func TestEndCardOfTheOnlyStory(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{storyPhoto(1, "2024-05-01T10:00:00Z")})
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?"+endCardScreen(t, "2024-05"), &page)
	if page.Total != 0 || page.Note != "There is no other story to go on to." {
		t.Errorf("end card of the only story = %+v", page)
	}
	searchResponse(t, gallery, "/api/suggest.json?"+endCardScreen(t, "2024-06"), &page)
	if page.Total != 0 || page.Note != "This story has no photos any more." {
		t.Errorf("end card of a story that is gone = %+v", page)
	}
}

// Zed and Porto are on hidden photos only, so only the admin reads them.
func TestEndCardShowsOnlyVisiblePhotos(t *testing.T) {
	directory := t.TempDir()
	database := filepath.Join(directory, "database.db")
	mustReplaceDatabase(t, database, []json.RawMessage{
		relatedPhoto(1, "2023-08-01T10:00:00Z", "Lisbon", "", "bob", "public", "person/Anna"),
		relatedPhoto(2, "2023-09-01T10:00:00Z", "Porto", "", "Hidden", "bob", "public", "person/Zed"),
		relatedPhoto(3, "2024-05-08T10:00:00Z", "Lisbon", "", "bob", "public", "person/Anna"),
		relatedPhoto(4, "2024-05-08T10:05:00Z", "Porto", "", "Hidden", "bob", "public", "person/Zed"),
		relatedPhoto(5, "2024-05-08T10:10:00Z", "Porto", "", "Hidden", "bob", "public", "person/Zed"),
	})
	users := filepath.Join(directory, "users.yml")
	if err := os.WriteFile(users, []byte(storyUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	config := stateTestConfig(t, database, filepath.Join(directory, "events.db"))
	settings := string(readBytes(t, config)) + "server:\n  auth:\n    usersFile: " + users +
		"\n    rules: [{allow: all}]\n    public: {filter: 'tag:public'}\n"
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	routes := gallery.routes()
	screen := endCardScreen(t, "2024-05")
	rows, total := storyRows(t, routes, basicHeader("root:rootpw"), screen)
	want := []string{"With Zed · September 2023 (1): 2"}
	if !slices.Equal(rows, want) || total != 1 {
		t.Errorf("admin sees %q of %d photos, want %q of 1", rows, total, want)
	}
	for _, viewer := range []struct {
		name    string
		headers map[string]string
	}{
		{"member", basicHeader("alice:alicepw")},
		{"filtered account", basicHeader("bob:bobpw")},
		{"signed out", nil},
	} {
		rows, total := storyRows(t, routes, viewer.headers, screen)
		want := []string{"With Anna · August 2023 (1): 1"}
		if !slices.Equal(rows, want) || total != 1 {
			t.Errorf("%s sees %q of %d photos, want %q of 1", viewer.name, rows, total, want)
		}
		body := answerAs(t, routes, "/api/suggest.json?"+screen, viewer.headers)
		if strings.Contains(body, "Zed") || strings.Contains(body, "Porto") {
			t.Errorf("%s reads a hidden name: %s", viewer.name, body)
		}
	}
}

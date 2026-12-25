package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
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
	want := []string{"July 2025 (1): 6", "Lisbon June 2025 (1): 3", "May 2025 (2): 1 2",
		"film (1): 5", "old scans (1): 4"}
	if !slices.Equal(rows, want) || total != 6 {
		t.Errorf("rows = %q of %d photos, want %q of 6", rows, total, want)
	}

	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=stories&limit=2&around=2025-05", &page)
	if page.Offset != 2 || page.Total != 5 || len(page.Sections) != 2 || page.Sections[0].Key != "2025-05" {
		t.Errorf("rows around May = %+v", page)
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
		{"member", basicHeader("alice:alicepw"), []string{"June 2024 (2): 3 4", "May 2024 (1): 1"}, 3},
		{"filtered account", basicHeader("bob:bobpw"), []string{"May 2024 (1): 1"}, 1},
		{"album link", map[string]string{"Cookie": shareCookie(t, routes).String()}, []string{"June 2024 (1): 3"}, 1},
		{"signed out", nil, []string{"June 2024 (1): 3", "May 2024 (1): 1"}, 2},
	}
	for _, viewer := range viewers {
		rows, total := storyRows(t, routes, viewer.headers, "browse=stories")
		if !slices.Equal(rows, viewer.rows) || total != viewer.total {
			t.Errorf("%s sees %q of %d photos, want %q of %d", viewer.name, rows, total, viewer.rows, viewer.total)
		}
	}
}

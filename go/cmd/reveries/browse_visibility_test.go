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

func TestAlbumsCountOnlyVisibleTags(t *testing.T) {
	for _, test := range []struct {
		name, login string
		follows     []string
		count       int
	}{
		{"unfollowed", bobPass, nil, 1},
		{"followed", bobPass, []string{"alice"}, 3},
		{"owner", alicePass, nil, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			gallery := usersBrowseGallery(t)
			gallery.accessState.users[0].Follows = test.follows
			routes := gallery.routes()
			for _, category := range []string{"home", "albums"} {
				response := adminCall{path: "/api/suggest.json?browse=" + category,
					login: test.login}.serve(routes)
				var page browsePage
				if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				if response.Code != http.StatusOK {
					t.Fatalf("%s = %d %s", category, response.Code, response.Body)
				}
				if category == "home" {
					count := 0
					for _, row := range page.Categories {
						if row.Key == "albums" {
							count = row.Count
						}
					}
					if count != test.count {
						t.Fatalf("home albums count = %d, want %d", count, test.count)
					}
					continue
				}
				if page.Count != test.count || len(page.Sections) != test.count {
					t.Fatalf("album sections = %+v, want %d", page, test.count)
				}
				for _, section := range page.Sections {
					response := adminCall{path: "/api/suggest.json?browse=albums&section=" +
						section.Key, login: test.login}.serve(routes)
					var groups browsePage
					if err := json.Unmarshal(response.Body.Bytes(), &groups); err != nil {
						t.Fatal(err)
					}
					if response.Code != http.StatusOK || section.Count != 1 ||
						groups.Count != 1 || len(groups.Groups) != 1 {
						t.Fatalf("album section %+v = %d %+v", section, response.Code, groups)
					}
				}
			}
		})
	}
}

func TestShareSessionHasNoUsersCategory(t *testing.T) {
	gallery := usersBrowseGallery(t)
	token := gallery.sessions.start("share")
	headers := map[string]string{"Cookie": sessionCookie + "=" + token}
	routes := gallery.routes()
	response := adminCall{path: "/api/suggest.json?browse=home",
		headers: headers}.serve(routes)
	var page browsePage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	hasUsers := slices.ContainsFunc(page.Categories, func(row browseRow) bool {
		return row.Key == "users"
	})
	if response.Code != http.StatusOK || page.Count != 1 || hasUsers {
		t.Fatalf("share home = %d %+v", response.Code, page)
	}
	for _, path := range []string{
		"/api/suggest.json?browse=users", "/api/suggest.json?browse=users&section=alice",
	} {
		response := adminCall{path: path, headers: headers}.serve(routes)
		if response.Code != http.StatusBadRequest {
			t.Errorf("share %s = %d %s", path, response.Code, response.Body)
		}
	}
}

func TestAPersonCardIsKeyedOnAFaceTheViewerSees(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	seed := fmt.Sprintf("%040x", 2) // the largest face of the first person
	filterSearchGallery(t, gallery, "not id:"+seed)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=people&section=all", &page)
	cards := 0
	for _, group := range page.Groups {
		if group.Kind != "person" {
			continue
		}
		cards++
		if strings.Contains(group.Key+group.Query+group.Face+fmt.Sprint(group.Covers), seed) {
			t.Fatalf("card shows the hidden photo: %+v", group)
		}
		var photos searchPage
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(group.Query), &photos)
		if photos.Total != group.Count || photos.Total == 0 {
			t.Fatalf("card counts %d; its list %d", group.Count, photos.Total)
		}
	}
	if cards != 2 {
		t.Fatalf("cards = %d, want both persons: %+v", cards, page.Groups)
	}
}

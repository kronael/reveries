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

func discoverID(n int) string { return fmt.Sprintf("%040x", n) }

func discoverEntry(n int, date, file string, tags []string, vector string) json.RawMessage {
	embedding := ""
	if vector != "" {
		embedding = `,"semanticEmbedding":{"schema":1,"model":"siglip","version":"test",` +
			`"encoding":"float32","dimensions":2,"data":` + vector + `}`
	}
	encoded, _ := json.Marshal(tags)
	return json.RawMessage(fmt.Sprintf(`{"id":%q,"type":"image","date":%q,"tags":%s,`+
		`"files":[{"filename":%q}],"previews":["p%d-image-preview-128.jpg"]%s}`,
		discoverID(n), date, encoded, file, n, embedding))
}

func discoverGallery(t *testing.T) *Gallery {
	t.Helper()
	return stateTestGallery(t, []json.RawMessage{
		discoverEntry(1, "2024-05-01T10:00:00Z", "a.jpg", []string{"Trip"}, "[1,0]"),
		discoverEntry(2, "2024-05-02T10:00:00Z", "b.jpg", []string{"Trip"}, "[0,1]"),
		discoverEntry(3, "2023-03-01T10:00:00Z", "c.jpg", []string{"Sea"}, "[1,0.5]"),
		discoverEntry(4, "2023-03-02T10:00:00Z", "d.jpg", []string{"Sea"}, "[1,0.2]"),
		discoverEntry(5, "2023-03-03T10:00:00Z", "e.jpg", []string{"Sea"}, "[0,1]"),
		discoverEntry(6, "2022-12-24T10:00:00Z", "f.jpg", nil, "[1,0.3]"),
		discoverEntry(7, "2022-12-24T12:00:00Z", "g.jpg", nil, "[0,1]"),
		discoverEntry(8, "2021-12-24T12:00:00Z", "h.jpg", nil, ""),
		discoverEntry(9, "2021-02-28T12:00:00Z", "i.jpg", []string{"Hidden"}, "[1,0.1]"),
		discoverEntry(10, "2020-02-29T12:00:00Z", "j.jpg", nil, ""),
		discoverEntry(11, "2026-12-24T12:00:00Z", "k.jpg", nil, ""),
	})
}

func discoverPage(t *testing.T, gallery *Gallery, path, login string) browsePage {
	t.Helper()
	response := adminCall{path: path, login: login, peer: loopback}.serve(gallery.routes())
	if response.Code != http.StatusOK {
		t.Fatalf("%s = %d %s", path, response.Code, response.Body)
	}
	var page browsePage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	return page
}

func discoverKeys(page browsePage) []string {
	keys := []string{}
	for _, row := range page.Sections {
		keys = append(keys, row.Title+"="+strings.TrimLeft(row.Key, "0"))
	}
	for _, row := range page.Groups {
		keys = append(keys, strings.TrimLeft(row.Key, "0"))
	}
	return keys
}

func TestSimilarLanesAreOwnMomentThenOneLanePerSimilarMoment(t *testing.T) {
	gallery := discoverGallery(t)
	path := "/api/suggest.json?browse=similar:" + discoverID(1)
	page := discoverPage(t, gallery, path, "")
	want := []string{"Trip=1", "28 February 2021=9", "Sea=4", "24 December 2022=6"}
	if got := discoverKeys(page); !slices.Equal(got, want) || page.Note != "" {
		t.Fatalf("lanes = %v %q", got, page.Note)
	}
	sea := discoverPage(t, gallery, path+"&section="+discoverID(4), "")
	if got := discoverKeys(sea); !slices.Equal(got, []string{"4", "5", "3"}) || sea.Total != 3 {
		t.Fatalf("sea lane = %v %d", got, sea.Total)
	}
	row := page.Sections[2]
	var photos searchPage
	response := adminCall{path: "/api/search.json?q=" + url.QueryEscape(row.Query)}.serve(gallery.routes())
	if err := json.Unmarshal(response.Body.Bytes(), &photos); err != nil {
		t.Fatal(err)
	}
	if row.Count != 3 || photos.Total != 3 || sea.Groups[0].Query != row.Query {
		t.Fatalf("row %+v opens %d, card %q", row, photos.Total, sea.Groups[0].Query)
	}
}

func TestSimilarLanesCapAtTwentyFour(t *testing.T) {
	entries := []json.RawMessage{}
	for n := 1; n <= 60; n++ {
		date := fmt.Sprintf("20%02d-01-01T10:00:00Z", n%30)
		entries = append(entries, discoverEntry(n, date, "a.jpg", nil, "[1,0]"))
	}
	for n := 61; n <= 100; n++ {
		entries = append(entries, discoverEntry(n, "2040-01-01T10:00:00Z", "b.jpg", nil, "[1,0]"))
	}
	gallery := stateTestGallery(t, entries)
	path := "/api/suggest.json?limit=48&browse=similar:" + discoverID(61)
	page := discoverPage(t, gallery, path, "")
	lane := discoverPage(t, gallery, path+"&section="+discoverID(61), "")
	if len(page.Sections) != 24 || page.Sections[0].Count != 40 || lane.Total != 24 {
		t.Fatalf("lanes %d, first %d, shown %d", len(page.Sections), page.Sections[0].Count, lane.Total)
	}
}

func TestSimilarLanesExplainAPhotoWithoutAFingerprint(t *testing.T) {
	gallery := discoverGallery(t)
	page := discoverPage(t, gallery, "/api/suggest.json?browse=similar:"+discoverID(8), "")
	if got := discoverKeys(page); !slices.Equal(got, []string{"24 December 2021=8"}) ||
		page.Note != "The gallery has not compared this photo yet. Similar photos appear here later." {
		t.Fatalf("lanes = %v %q", got, page.Note)
	}
}

func TestSimilarLanesAndOnThisDayShowOnlyVisiblePhotos(t *testing.T) {
	gallery := discoverGallery(t)
	gallery.config.Server.Auth = &authConfig{}
	current, err := gallery.newAccess([]userConfig{
		{Username: "bob", Password: "{PLAIN}pb", Filter: text("not id:" + discoverID(6) + " and not id:" + discoverID(9))},
	})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	path := "/api/suggest.json?browse=similar:" + discoverID(1)
	if got := discoverKeys(discoverPage(t, gallery, path, bobPass)); !slices.Equal(got, []string{"Trip=1", "Sea=4"}) {
		t.Fatalf("lanes = %v", got)
	}
	hidden := adminCall{path: "/api/suggest.json?browse=similar:" + discoverID(6), login: bobPass}.serve(gallery.routes())
	if hidden.Code != http.StatusNotFound {
		t.Fatalf("hidden seed = %d %s", hidden.Code, hidden.Body)
	}
	row := discoverPage(t, gallery, "/api/suggest.json?browse=years&section=day:2025-12-24", bobPass)
	if got := discoverKeys(row); !slices.Equal(got, []string{"day:2022", "day:2021"}) || row.Count != 2 {
		t.Fatalf("on this day = %v %d", got, row.Count)
	}
}

func TestOnThisDayIsARowAboveTheYears(t *testing.T) {
	gallery := discoverGallery(t)
	page := discoverPage(t, gallery, "/api/suggest.json?browse=years&day=2026-12-24", "")
	if page.Sections[0].Key != "day:2026-12-24" || page.Sections[0].Title != "On this day" ||
		page.Sections[0].Count != 3 || page.Sections[1].Key != "2026" ||
		page.Total != len(page.Sections) {
		t.Fatalf("sections = %+v", page.Sections)
	}
	row := discoverPage(t, gallery, "/api/suggest.json?browse=years&section=day:2026-12-24", "")
	if len(row.Groups) != 2 || row.Groups[0].Title != "2022" || row.Groups[1].Title != "2021" ||
		row.Groups[1].Query != "(year:2021 month:12 day:24)" || row.Groups[0].Count != 2 {
		t.Fatalf("cards = %+v", row.Groups)
	}
	for day, total := range map[string]int{"2026-02-28": 1, "2028-02-29": 1, "2026-07-01": 0} {
		page := discoverPage(t, gallery, "/api/suggest.json?browse=years&day="+day, "")
		count := 0
		if page.Sections[0].Title == "On this day" {
			count = page.Sections[0].Count
		}
		if count != total {
			t.Fatalf("%s shows %d, want %d", day, count, total)
		}
	}
	response := adminCall{path: "/api/suggest.json?browse=years&day=tomorrow"}.serve(gallery.routes())
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid day = %d", response.Code)
	}
}

func TestAMatchInTheChosenAlbumStillLeadsToItsOwnSmallerAlbum(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		discoverEntry(1, "2024-05-01T10:00:00Z", "a.jpg", []string{"Trip"}, "[1,0]"),
		discoverEntry(2, "2024-05-02T10:00:00Z", "b.jpg", []string{"Trip", "Lake"}, "[1,0.1]"),
		discoverEntry(3, "2024-05-03T10:00:00Z", "c.jpg", []string{"Trip", "Lake"}, "[0,1]"),
		discoverEntry(4, "2024-05-04T10:00:00Z", "d.jpg", []string{"Trip"}, "[0,1]"),
	})
	page := discoverPage(t, gallery, "/api/suggest.json?browse=similar:"+discoverID(1), "")
	if got := discoverKeys(page); !slices.Equal(got, []string{"Trip=1", "Lake=2"}) {
		t.Errorf("lanes = %v", got)
	}
}

func TestSimilarSaysNothingWhenTheMatchIsInTheSameAlbum(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		discoverEntry(1, "2024-05-01T10:00:00Z", "a.jpg", []string{"Trip"}, "[1,0]"),
		discoverEntry(2, "2024-05-02T10:00:00Z", "b.jpg", []string{"Trip"}, "[1,0.1]"),
	})
	if page := discoverPage(t, gallery, "/api/suggest.json?browse=similar:"+discoverID(1), ""); len(page.Sections) != 1 || page.Note != "" {
		t.Errorf("lanes %v, note %q", discoverKeys(page), page.Note)
	}
}

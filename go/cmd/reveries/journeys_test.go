package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
	"github.com/reveries-gallery/reveries/go/internal/export"
	"github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

const tripTag = "journey/trip/Lisbon June 2024"

func tripID(member int) string {
	return fmt.Sprintf("%040x", member)
}

func tripGallery(t *testing.T) *Gallery {
	t.Helper()
	dates := []string{
		"2024-05-01T09:00:00Z", "2024-05-02T09:00:00Z", "2024-05-03T09:00:00Z",
		"2024-06-10T08:00:00Z", "2024-06-10T14:00:00Z", "2024-06-10T20:00:00Z",
		"2024-06-11T08:00:00Z",
	}
	var raw []json.RawMessage
	for index, date := range dates {
		member := index + 1
		fields := map[string]any{
			"id": tripID(member), "type": "image", "date": date,
			"files":    []map[string]any{{"index": "photos", "filename": fmt.Sprintf("%d.jpg", member)}},
			"previews": []string{tripID(member) + "-image-preview-128.jpg"},
		}
		switch {
		case member <= 3:
			fields["latitude"], fields["longitude"] = 50.08, 14.42
		case member != 6:
			fields["latitude"], fields["longitude"] = 38.72, -9.14
			fields["city"], fields["country"] = "Lisbon", "Portugal"
		}
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, data)
	}
	return stateTestGallery(t, raw)
}

func tripTotal(t *testing.T, gallery *Gallery, query string) searchPage {
	t.Helper()
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(query), &page)
	return page
}

func TestARemovedJourneyTagStaysRemoved(t *testing.T) {
	gallery := tripGallery(t)
	query := `tag:"` + tripTag + `"`
	if page := tripTotal(t, gallery, query); page.Total != 4 {
		t.Fatalf("trip total = %d, want 4", page.Total)
	}
	assertEntryTags(t, databaseResponse(t, gallery, "q=id:"+tripID(4)), tripID(4),
		[]string{tripTag}, []string{"journey/" + tripID(4)})
	postPersonTag(t, gallery, "drop", "removeTag", tripTag, 5)
	check := func() {
		t.Helper()
		page := tripTotal(t, gallery, query)
		if page.Total != 3 {
			t.Fatalf("trip total = %d, want 3", page.Total)
		}
		for _, item := range page.Items {
			if item.ID == tripID(5) {
				t.Fatalf("entry 5 still carries the removed tag")
			}
		}
	}
	check()
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	check()
	var stored struct {
		Data []events.Event `json:"data"`
	}
	searchResponse(t, gallery, "/api/events.json", &stored)
	if len(stored.Data) != 1 || stored.Data[0].ID != "drop" {
		t.Fatalf("stored events = %+v", stored.Data)
	}
}

func TestATagEventReusesTheDerivedJourneys(t *testing.T) {
	gallery := tripGallery(t)
	before := gallery.snapshot()
	if len(before.journeys) != 1 {
		t.Fatalf("journeys = %d, want 1", len(before.journeys))
	}
	postPersonTag(t, gallery, "red", "addTag", "red", 4)
	after := gallery.snapshot()
	if after == before || &after.journeys[0] != &before.journeys[0] {
		t.Fatal("an accepted event must reuse the derived journeys in a new generation")
	}
	entries := databaseResponse(t, gallery, "q=id:"+tripID(4))
	assertEntryTags(t, entries, tripID(4), []string{tripTag, "red"},
		[]string{"journey/" + tripID(4), "red"})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	if &gallery.snapshot().journeys[0] == &before.journeys[0] {
		t.Fatal("a database reload must derive the journeys again")
	}
	if page := tripTotal(t, gallery, `tag:"`+tripTag+`"`); page.Total != 4 {
		t.Fatalf("trip total = %d, want 4", page.Total)
	}
}

func TestExportMetaWritesNoJourneyTag(t *testing.T) {
	gallery := tripGallery(t)
	postPersonTag(t, gallery, "red", "addTag", "red", 4)
	root := t.TempDir()
	for member := 1; member <= 7; member++ {
		filename := filepath.Join(root, fmt.Sprintf("%d.jpg", member))
		if err := os.WriteFile(filename, []byte("photo"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(t.TempDir(), "photos.idx")
	if err := index.Write(indexFile, index.File{
		Type: index.Type, Base: root, Data: []index.Entry{},
	}); err != nil {
		t.Fatal(err)
	}
	result, err := export.ExportMeta(export.MetaOptions{
		DatabaseFile: gallery.DatabaseFile, EventsFile: gallery.EventsFile,
		IndexFiles: []string{indexFile},
	})
	if err != nil || result.Selected != 1 || result.Written != 1 {
		t.Fatalf("export = %+v, %v", result, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "4.jpg.xmp"))
	if err != nil || !strings.Contains(string(data), "red") || strings.Contains(string(data), "journey/") {
		t.Fatalf("sidecar = %s, %v", data, err)
	}
	for _, member := range []int{5, 6, 7} {
		_, err := os.Stat(filepath.Join(root, fmt.Sprintf("%d.jpg.xmp", member)))
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("derived sidecar %d: %v", member, err)
		}
	}
}

func tripGroups(t *testing.T, gallery *Gallery) browsePage {
	t.Helper()
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=trips&section=2024", &page)
	if len(page.Groups) != 1 {
		t.Fatalf("groups = %+v", page.Groups)
	}
	return page
}

func TestTripsListDerivedJourneysUnderTheUserFilter(t *testing.T) {
	gallery := tripGallery(t)
	group := tripGroups(t, gallery).Groups[0]
	if group.Kind != "journey" || group.Title != "Lisbon June 2024" || group.Count != 4 {
		t.Fatalf("group = %+v", group)
	}
	filterSearchGallery(t, gallery, "not id:"+tripID(5))
	group = tripGroups(t, gallery).Groups[0]
	if group.Count != 3 {
		t.Fatalf("filtered count = %d, want 3", group.Count)
	}
	for _, cover := range group.Covers {
		if cover.ID == tripID(5) {
			t.Fatalf("cover %s is filtered out", cover.ID)
		}
	}
	if page := tripTotal(t, gallery, group.Query); page.Total != 3 {
		t.Fatalf("group query total = %d, want 3", page.Total)
	}
}

func TestJourneyReloadLatency(t *testing.T) {
	if os.Getenv("REVERIES_LATENCY") != "1" {
		t.Skip("set REVERIES_LATENCY=1 to measure journey derivation at 100000 entries")
	}
	raw := make([]json.RawMessage, 100000)
	for index := range raw {
		fields := map[string]any{
			"id": fmt.Sprintf("%040x", index+1), "type": "image",
			"date": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).
				Add(-time.Duration(index) * time.Hour * 7 / 4).Format(time.RFC3339),
			"files":    []map[string]any{{"index": "photos", "filename": fmt.Sprintf("%d.jpg", index)}},
			"previews": []string{fmt.Sprintf("%040x-image-preview-128.jpg", index+1)},
		}
		block, position := index/400, index%400
		switch {
		case position < 40 && position%5 != 4:
			fields["latitude"], fields["longitude"] = 41+float64(block%10)/10, 18.0
			fields["city"] = fmt.Sprintf("City %d", block%100)
		case index%10 == 0:
			fields["latitude"], fields["longitude"] = 40.0, 18.0
		}
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		raw[index] = data
	}
	gallery := stateTestGallery(t, raw)
	base := gallery.snapshot().baseEntries
	runtime.GC()
	start := time.Now()
	derived := journeyEvents(base)
	deriveTime := time.Since(start)
	start = time.Now()
	if _, err := query.ProjectEvents(base, derived); err != nil {
		t.Fatal(err)
	}
	projectionTime := time.Since(start)
	start = time.Now()
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	reloadTime := time.Since(start)
	t.Logf("%d entries, %d journeys: derive %s, projection %s, reload %s",
		len(raw), len(derived), deriveTime, projectionTime, reloadTime)
	if len(derived) != 250 || len(gallery.snapshot().journeys) != 250 {
		t.Fatalf("derived = %d, stored = %d, want 250",
			len(derived), len(gallery.snapshot().journeys))
	}
	if deriveTime > time.Second {
		t.Errorf("derive %s exceeds 1s", deriveTime)
	}
}

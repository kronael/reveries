package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/export"
	"github.com/kronael/reveries/go/internal/index"
)

const metresPerDegree = 111195

func placeGallery(t *testing.T) *Gallery {
	t.Helper()
	var raw []json.RawMessage
	for index, metres := range []float64{300, 700} {
		member := index + 1
		data, err := json.Marshal(map[string]any{
			"id": tripID(member), "type": "image", "date": "2024-05-01T09:00:00Z",
			"latitude": 50 + metres/metresPerDegree, "longitude": 14.0,
			"files":    []map[string]any{{"index": "photos", "filename": fmt.Sprintf("%d.jpg", member)}},
			"previews": []string{tripID(member) + "-image-preview-128.jpg"},
		})
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, data)
	}
	gallery := stateTestGallery(t, raw)
	setPlaces(t, gallery, placeConfig{Name: "Grandma's", Latitude: 50, Longitude: 14})
	return gallery
}

func setPlaces(t *testing.T, gallery *Gallery, places ...placeConfig) {
	t.Helper()
	gallery.config.Places = places
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
}

func TestAPlaceTagsThePhotosInsideItsRadius(t *testing.T) {
	gallery := placeGallery(t)
	const query = `tag:"Grandma's"`
	page := tripTotal(t, gallery, query)
	if page.Total != 1 || page.Items[0].ID != tripID(1) {
		t.Fatalf("search = %+v", page)
	}
	var entry map[string]any
	searchResponse(t, gallery, "/api/entry/"+tripID(1), &entry)
	assertEntryTags(t, []map[string]any{entry}, tripID(1),
		[]string{"Grandma's"}, []string{"place/Grandma's"})
	var suggested suggestions
	searchResponse(t, gallery, "/api/suggest.json", &suggested)
	if len(suggested.Tags) != 1 || suggested.Tags[0].Name != "Grandma's" || suggested.Tags[0].Count != 1 {
		t.Fatalf("suggested tags = %+v", suggested.Tags)
	}
	var albums browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=albums&section=2024", &albums)
	isAlbum := slices.ContainsFunc(albums.Groups, func(group browseGroup) bool {
		return group.Title == "Grandma's" && group.Count == 1
	})
	if !isAlbum {
		t.Fatalf("albums = %+v", albums.Groups)
	}
	server := startHTTPTestGallery(t, httpTestGallery{routes: gallery.routes()})
	result := mcpTool(t, server, "", "", "search", map[string]any{"query": query})
	if result.IsError || !strings.Contains(string(result.StructuredContent.Data), tripID(1)) {
		t.Fatalf("mcp search = %+v", result)
	}
	if _, err := os.Stat(gallery.EventsFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("events file = %v, want none", err)
	}

	postPersonTag(t, gallery, "red", "addTag", "red", 1)
	if page := tripTotal(t, gallery, query); page.Total != 1 {
		t.Fatalf("total after a tag event = %d, want 1", page.Total)
	}
	root := t.TempDir()
	for member := 1; member <= 2; member++ {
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
	if _, err := export.ExportMeta(export.MetaOptions{
		DatabaseFile: gallery.DatabaseFile, EventsFile: gallery.EventsFile,
		IndexFiles: []string{indexFile},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "1.jpg.xmp"))
	if err != nil || !strings.Contains(string(data), "red") ||
		strings.Contains(string(data), "Grandma") {
		t.Fatalf("sidecar = %s, %v", data, err)
	}

	setPlaces(t, gallery, placeConfig{Name: "Grandma's", Latitude: 50, Longitude: 14, Radius: 800})
	if page := tripTotal(t, gallery, query); page.Total != 2 {
		t.Fatalf("total at 800 m = %d, want 2", page.Total)
	}
}

func TestARemovedPlaceTagStaysRemoved(t *testing.T) {
	gallery := placeGallery(t)
	postPersonTag(t, gallery, "drop", "removeTag", "Grandma's", 1)
	for range 2 {
		if page := tripTotal(t, gallery, `tag:"Grandma's"`); page.Total != 0 {
			t.Fatalf("total = %d, want 0", page.Total)
		}
		if err := gallery.reload(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAHomePlaceReplacesTheInferredHome(t *testing.T) {
	gallery := tripGallery(t)
	trips := func() []string {
		var tags []string
		for _, event := range gallery.snapshot().journeys {
			tags = append(tags, event.Actions[0].Value)
		}
		return tags
	}
	setPlaces(t, gallery, placeConfig{Name: "Home", Latitude: 38.72, Longitude: -9.14})
	if got := trips(); !reflect.DeepEqual(got, []string{"journey/trip/May 2024"}) {
		t.Fatalf("trips from a Lisbon home = %v", got)
	}
	setPlaces(t, gallery, placeConfig{Name: "Cabin", Latitude: 38.72, Longitude: -9.14})
	if got := trips(); !reflect.DeepEqual(got, []string{tripTag}) {
		t.Fatalf("trips from the inferred home = %v", got)
	}
}

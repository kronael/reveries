package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kronael/reveries/go/internal/events"

	"github.com/kronael/reveries/go/internal/query"
)

// One 1280 by 960 preview, red where the face of each of three photos is.
func faceGallery(t *testing.T) *Gallery {
	t.Helper()
	var raw []json.RawMessage
	for id := 1; id <= 3; id++ {
		face := peopleFace(peopleModel, 0, 0.25, 0.25)
		face["x"], face["y"] = 0.5, 0.25
		entry := peopleEntry(t, id, face)
		entry.Fields["width"], entry.Fields["height"] = 4000, 3000
		entry.Fields["previews"] = []string{"ab/cd/face-image-preview-1280.jpg"}
		encoded, err := json.Marshal(entry.Fields)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, encoded)
	}
	gallery := stateTestGallery(t, raw)
	gallery.StorageDir = t.TempDir()
	picture := image.NewRGBA(image.Rect(0, 0, 1280, 960))
	draw.Draw(picture, image.Rect(640, 240, 960, 480), image.NewUniform(color.RGBA{R: 255, A: 255}),
		image.Point{}, draw.Src)
	name := filepath.Join(gallery.StorageDir, "ab", "cd", "face-image-preview-1280.jpg")
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(file, picture, nil); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return gallery
}

func TestAFaceIsASmallSquarePicture(t *testing.T) {
	gallery := faceGallery(t)
	path := fmt.Sprintf("/files/faces/%040x.0", 1)
	response := searchResponse(t, gallery, path, nil)
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/jpeg" ||
		response.Header().Get("Cache-Control") != "public, no-cache" {
		t.Fatalf("face = %d %v", response.Code, response.Header())
	}
	if response.Body.Len() > 8<<10 {
		t.Fatalf("face is %d bytes", response.Body.Len())
	}
	cut, err := jpeg.Decode(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	// Half as large again as the 320 px face, shrunk to 320.
	if cut.Bounds() != image.Rect(0, 0, 320, 320) {
		t.Fatalf("size = %v", cut.Bounds())
	}
	if red, green, _, _ := cut.At(160, 160).RGBA(); red < 0xe000 || green > 0x2000 {
		t.Fatalf("centre = %x %x, want the face", red, green)
	}
	if red, _, _, _ := cut.At(4, 4).RGBA(); red > 0x2000 {
		t.Fatalf("corner red = %x, want around the face", red)
	}
	request := httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil)
	request.Header.Set("If-None-Match", response.Header().Get("ETag"))
	again := httptest.NewRecorder()
	gallery.routes().ServeHTTP(again, request)
	if again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Fatalf("cached face = %d, %d bytes", again.Code, again.Body.Len())
	}
}

func TestAFaceIsOnlyForWhoMaySeeItsPhoto(t *testing.T) {
	gallery := faceGallery(t)
	for _, name := range []string{"1", "x.0", fmt.Sprintf("%040x.1", 1), fmt.Sprintf("%040x.0", 9)} {
		if got := searchResponse(t, gallery, "/files/faces/"+name, nil).Code; got != http.StatusNotFound {
			t.Errorf("faces/%s = %d", name, got)
		}
	}
	// A photo in Trash is in the Trash generation, which gives no face.
	live := gallery.snapshot()
	live.trash = &galleryGeneration{byID: live.byID}
	if got := searchResponse(t, gallery, fmt.Sprintf("/files/faces/%040x.0", 2), nil).Code; got != http.StatusNotFound {
		t.Errorf("trashed face = %d", got)
	}
	live.trash = nil
	filterSearchGallery(t, gallery, fmt.Sprintf("not id:%040x", 1))
	gallery.accessState.gated = true
	for id, want := range map[int]int{1: http.StatusNotFound, 2: http.StatusOK} {
		path := fmt.Sprintf("/files/faces/%040x.0", id)
		if got := searchResponse(t, gallery, path, nil).Code; got != want {
			t.Errorf("filtered %s = %d, want %d", path, got, want)
		}
	}
}

func TestAListOfOnePersonHasTheirNameAndFace(t *testing.T) {
	gallery := faceGallery(t)
	list := func(text string) (page searchPage) {
		searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(text), &page)
		return page
	}
	face := fmt.Sprintf("%040x.0", 1)
	seed := "(face:" + face + ")"
	if page := list(seed); page.Face != face || !page.Nameable || page.Title != "Unnamed person" {
		t.Fatalf("unnamed = %+v", page)
	}
	if accepted, err := gallery.acceptEvent(events.Event{
		Type: "userAction", ID: "name", TargetIDs: []string{fmt.Sprintf("%040x", 2)},
		Actions: []events.Action{{Action: "addTag", Value: "person/Anna"}},
	}); err != nil || !accepted {
		t.Fatalf("accept = %v, %v", accepted, err)
	}
	// The same link after the naming, and the named card's own link.
	for _, text := range []string{seed, `(tag:"person/Anna")`} {
		if page := list(text); page.Face != face || page.Name != "Anna" || page.Title != "Anna" || page.Total != 3 {
			t.Fatalf("%s = %+v", text, page)
		}
	}
	for _, text := range []string{"", "tag:summer", seed + " year:2000"} {
		if page := list(text); page.Face != "" {
			t.Fatalf("%q has face %s", text, page.Face)
		}
	}
}

// The clearest face wins over a larger one, and a wider face only breaks a tie.
func TestACardAndItsListShowTheClearestFace(t *testing.T) {
	var raw []json.RawMessage
	for index, face := range []struct{ width, clearness float64 }{
		{0.3, 0.93}, {0.1, 0.95}, {0.15, 0.95}, {0.5, 0},
	} {
		shown := peopleFace(peopleModel, 0, face.width, face.width)
		shown["clearness"] = face.clearness
		entry := peopleEntry(t, index+1, shown)
		entry.Fields["previews"] = []string{fmt.Sprintf("ab/cd/%d-image-preview-1280.jpg", index)}
		encoded, err := json.Marshal(entry.Fields)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(raw, encoded)
	}
	gallery := stateTestGallery(t, raw)
	want := fmt.Sprintf("%040x.0", 3)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=people&section=all", &page)
	if len(page.Groups) != 1 || page.Groups[0].Face != want || page.Groups[0].Covers[0].ID+".0" != want {
		t.Fatalf("cards = %+v, want the face %s", page.Groups, want)
	}
	var list searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(page.Groups[0].Query), &list)
	if list.Face != want || list.Total != 4 {
		t.Fatalf("list face = %s of %d, want %s of 4", list.Face, list.Total, want)
	}
}

// A database from before faces had a clearness keeps its named people, and
// the next import brings the other cards back.
func TestAnOlderDatabaseGetsItsCardsAtTheNextImport(t *testing.T) {
	photos := func(clearness any) []json.RawMessage {
		var raw []json.RawMessage
		for index, value := range []float64{0, 0, 0, 3, 3, 3} {
			face := peopleFace(peopleModel, value, 0.1, 0.1)
			if face["clearness"] = clearness; clearness == nil {
				delete(face, "clearness")
			}
			raw = append(raw, peopleEntry(t, index+1, face).Raw())
		}
		return raw
	}
	gallery := stateTestGallery(t, photos(nil))
	if _, err := gallery.acceptEvent(events.Event{
		Type: "userAction", ID: "name", TargetIDs: []string{fmt.Sprintf("%040x", 4)},
		Actions: []events.Action{{Action: "addTag", Value: "person/Anna"}},
	}); err != nil {
		t.Fatal(err)
	}
	counts, before := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{3}) || gallery.snapshot().names[0] != "Anna" {
		t.Fatalf("older database: cards = %v, want Anna's only", counts)
	}
	reloadPhotos(t, gallery, photos(0.95))
	counts, after := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{3, 3}) || !slices.Contains(after, before[0]) {
		t.Fatalf("after the import: cards = %v %v, want two with seed %v", counts, after, before)
	}
}

func TestPeopleIsOneListOverAllYears(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	var page browsePage
	searchResponse(t, gallery, "/api/suggest.json?browse=people&section=all", &page)
	counts := map[string]int{}
	for _, group := range page.Groups {
		counts[group.Query] += group.Count
	}
	// Two people, each once, with their photos of 2024 and 2025 together.
	want := map[string]int{
		fmt.Sprintf("(face:%040x.0)", 2): 5, fmt.Sprintf("(face:%040x.0)", 7): 3,
	}
	if len(page.Groups) != len(want) || fmt.Sprint(counts) != fmt.Sprint(want) {
		t.Fatalf("people = %v, want %v", counts, want)
	}
	for _, path := range []string{"browse=albums&section=all", "browse=years&section=all"} {
		if got := searchResponse(t, gallery, "/api/suggest.json?"+path, nil).Code; got != http.StatusBadRequest {
			t.Errorf("%s = %d", path, got)
		}
	}
}

func TestAFaceIsCutFromTheSmallestPreviewThatShowsItSharp(t *testing.T) {
	item := searchItem{Width: 4000, Height: 3000, Previews: []string{
		"a-image-preview-320.jpg", "a-image-preview-800.jpg", "a-image-preview-1920.jpg",
		"a-video-preview-720.mp4", "a-image-preview-2560.jpg",
	}}
	for _, test := range []struct {
		width float64 // of the face, as a part of the photo's
		want  string
	}{
		{0.6, "a-image-preview-320.jpg"},
		{0.21, "a-image-preview-800.jpg"},
		{0.1, "a-image-preview-1920.jpg"},
		{0.02, "a-image-preview-2560.jpg"}, // no preview shows it sharp
	} {
		face := query.Face{X: 0.1, Y: 0.1, Width: test.width, Height: test.width}
		if got := facePreview(face, item); got != test.want {
			t.Errorf("face of width %g: %s, want %s", test.width, got, test.want)
		}
	}
}

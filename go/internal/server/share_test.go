package server

import (
	"reflect"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

func TestSharePath(t *testing.T) {
	cases := []struct {
		path, kind, id string
	}{
		{"/view/abcd", "view", "abcd"},
		{"/share/abcd/more/x", "share", "abcd"},
		{"/Share/ab%20cd", "share", "ab cd"},
		{"/view/", "", ""},
		{"/view", "", ""},
		{"/views/abcd", "", ""},
		{"/", "", ""},
		{"/view/%zz", "", ""},
	}
	for _, test := range cases {
		kind, id := SharePath(test.path)
		if kind != test.kind || id != test.id {
			t.Errorf("%s: %q %q, want %q %q", test.path, kind, id, test.kind, test.id)
		}
	}
}

func TestShareWebappStateAppendsAfterWhatIsConfigured(t *testing.T) {
	state := &common.JSObject{Properties: []common.Property{
		{Name: "disabled", Value: []string{"map"}},
		{Name: "pages", Value: &common.JSObject{Properties: []common.Property{
			{Name: "disabled", Value: []string{"year"}},
		}}},
	}}
	shared := ShareWebappState(state)

	disabled, _ := propertyValue(shared, "disabled").([]string)
	want := []string{"map", "database", "serverEvents", "events", "edit", "pwa"}
	if !reflect.DeepEqual(disabled, want) {
		t.Errorf("disabled = %v", disabled)
	}
	pages := objectProperty(shared, "pages")
	pagesDisabled, _ := propertyValue(pages, "disabled").([]string)
	if want := []string{"year", "date", "map", "edit", "video", "tag"}; !reflect.DeepEqual(pagesDisabled, want) {
		t.Errorf("pages.disabled = %v", pagesDisabled)
	}
	mediaView, _ := propertyValue(objectProperty(pages, "mediaView"), "disabled").([]string)
	if want := []string{"nav", "edit", "map", "similar", "annotation"}; !reflect.DeepEqual(mediaView, want) {
		t.Errorf("pages.mediaView.disabled = %v", mediaView)
	}

	original, _ := propertyValue(state, "disabled").([]string)
	if len(original) != 1 {
		t.Errorf("the state it was given changed: %v", original)
	}
}

func TestMetaEntryOfWritesDimensionsAsTemplateLiteralsDo(t *testing.T) {
	entry := MetaEntryOf(map[string]any{
		"id":       "0123456789",
		"files":    []any{map[string]any{"filename": "a/b.jpg"}},
		"previews": []any{"x-image-preview-320.jpg", 7.0},
		"model":    "Cam",
		"iso":      0.0,
		"aperture": 2.8,
		"width":    1600.0,
		"height":   nil,
	})
	want := MetaEntry{
		ID: "0123456789", Files: []string{"a/b.jpg"},
		Previews: []string{"x-image-preview-320.jpg"},
		Model:    "Cam", Aperture: "2.8", Width: "1600", Height: "null",
	}
	if !reflect.DeepEqual(entry, want) {
		t.Errorf("entry = %+v", entry)
	}
	if got := MetaEntryOf(map[string]any{}); got.Width != "undefined" || got.Height != "undefined" {
		t.Errorf("a missing size = %q x %q", got.Width, got.Height)
	}
}

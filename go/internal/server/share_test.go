package server

import (
	"reflect"
	"testing"
)

func TestViewID(t *testing.T) {
	for path, want := range map[string]string{
		"/view/abcd": "abcd", "/view/abcd/more/x": "abcd", "/View/ab%20cd": "ab cd",
		"/view/": "", "/view": "", "/views/abcd": "", "/share/abcd": "", "/": "", "/view/%zz": "",
	} {
		if id := ViewID(path); id != want {
			t.Errorf("%s: %q, want %q", path, id, want)
		}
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

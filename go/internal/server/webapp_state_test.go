package server

import (
	"encoding/json"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

func render(t *testing.T, state *common.JSObject) string {
	t.Helper()
	rendered, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(rendered)
}

func TestStaticWebappStateFillsWhatTheFileLeavesOut(t *testing.T) {
	got := render(t, StaticWebappState(nil, nil))
	want := `{"title":"Reveries","disabled":[],` +
		`"sources":[]}`
	if got != want {
		t.Errorf("state = %s, want %s", got, want)
	}
}

func TestStaticWebappStateKeepsTheFilesKeyOrder(t *testing.T) {
	webapp := &common.JSObject{Properties: []common.Property{
		{Name: "disabled", Value: []string{"edit"}},
		{Name: "format", Value: &common.JSObject{}},
		{Name: "title", Value: "Mine"},
	}}
	sources := []DownloadableSource{{IndexName: "camera", Dir: "/photos"}}

	got := render(t, StaticWebappState(webapp, sources))
	want := `{"disabled":["edit"],"format":{},"title":"Mine",` +
		`"sources":[{"indexName":"camera","downloadable":true}]}`
	if got != want {
		t.Errorf("state = %s, want %s", got, want)
	}
}

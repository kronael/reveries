package server

import (
	"encoding/json"
	"reflect"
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

func TestAppendDisabledPreservesPropertyOrderAndSource(t *testing.T) {
	configured := []string{"map", "unused", "unused"}
	for _, test := range []struct {
		name       string
		properties []common.Property
		want       string
	}{
		{
			name: "configured",
			properties: []common.Property{
				{Name: "title", Value: "Mine"},
				{Name: "disabled", Value: configured[:1]},
				{Name: "format", Value: &common.JSObject{}},
			},
			want: `{"title":"Mine","disabled":["map","edit","map"],` +
				`"format":{}}`,
		},
		{
			name: "absent",
			properties: []common.Property{
				{Name: "title", Value: "Mine"},
				{Name: "format", Value: &common.JSObject{}},
			},
			want: `{"title":"Mine","format":{},"disabled":["edit","map"]}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := &common.JSObject{Properties: test.properties}
			original := render(t, state)
			updated := AppendDisabled(state, "edit", "map")
			if got := render(t, updated); got != test.want {
				t.Fatalf("state = %s, want %s", got, test.want)
			}
			disabled, ok := propertyValue(updated, "disabled").([]string)
			if !ok {
				t.Fatal("disabled is not a string slice")
			}
			disabled[0] = "changed"
			if got := render(t, state); got != original {
				t.Errorf("source = %s, want %s", got, original)
			}
			want := []string{"map", "unused", "unused"}
			if !reflect.DeepEqual(configured, want) {
				t.Errorf("configured backing array = %v, want %v", configured, want)
			}
		})
	}
}

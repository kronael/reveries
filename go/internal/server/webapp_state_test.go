package server

import (
	"encoding/json"
	"strings"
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
	got := render(t, StaticWebappState(nil, nil, []string{}))
	want := `{"title":"Home Gallery","disabled":[],` +
		`"pluginManager":{"plugins":[]},"sources":[]}`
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

	got := render(t, StaticWebappState(webapp, sources, []string{}))
	want := `{"disabled":["edit"],"format":{},"title":"Mine",` +
		`"pluginManager":{"plugins":[]},` +
		`"sources":[{"indexName":"camera","downloadable":true}]}`
	if got != want {
		t.Errorf("state = %s, want %s", got, want)
	}
}

func TestRequestWebappStateDisablesPWAForANamedUserOnly(t *testing.T) {
	static := StaticWebappState(&common.JSObject{Properties: []common.Property{
		{Name: "disabled", Value: []string{"edit"}},
	}}, nil, []string{})
	entries := []any{json.RawMessage(`{"id":"a"}`)}

	anonymous := render(t, RequestWebappState(static, "", entries))
	if want := `"disabled":["edit"]`; !strings.Contains(anonymous, want) {
		t.Errorf("anonymous state = %s, want %s", anonymous, want)
	}
	named := render(t, RequestWebappState(static, "alice", entries))
	if want := `"disabled":["edit","pwa"]`; !strings.Contains(named, want) {
		t.Errorf("named state = %s, want %s", named, want)
	}
	if want := `"entries":[{"id":"a"}]`; !strings.Contains(named, want) {
		t.Errorf("named state = %s, want %s", named, want)
	}
	again := render(t, RequestWebappState(static, "", nil))
	if strings.Contains(again, "pwa") {
		t.Errorf("the static state kept pwa: %s", again)
	}
}

func TestStaticWebappStateExposesConfiguredBrowserPlugins(t *testing.T) {
	got := render(t, StaticWebappState(nil, nil, []string{
		"assets/browser-plugin.js", "https://plugins.example/plugin.js",
	}))
	want := `"pluginManager":{"plugins":["assets/browser-plugin.js",` +
		`"https://plugins.example/plugin.js"]}`
	if !strings.Contains(got, want) {
		t.Fatalf("state = %s, want %s", got, want)
	}
}

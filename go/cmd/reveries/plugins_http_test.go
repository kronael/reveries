package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPPluginDescriptorsAndBrowserAssets(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSON(writer, http.StatusOK, map[string]any{
				"name": "objects", "version": "1.2.3", "apiVersion": "1.0",
				"capabilities": []any{map[string]any{
					"name": "detect", "hooks": []string{"database"},
					"entrySuffix": "objects.json", "mediaTypes": []string{"image"},
					"fields": []any{map[string]any{"from": "data", "to": "plugin.objects"}},
				}},
			})
		case "/ready":
			writeJSON(writer, http.StatusOK, map[string]any{"ready": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(service.Close)
	failed := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeError(writer, http.StatusServiceUnavailable, "not ready")
	}))
	t.Cleanup(failed.Close)
	gallery := newHTTPTestGallery(t,
		"pluginManager: {plugins: [{url: "+service.URL+"}, {url: "+failed.URL+"}]}\n"+
			"webapp: {pluginManager: {plugins: [assets/browser-plugin.js]}}\n",
	)
	if err := os.WriteFile(
		filepath.Join(gallery.webapp, "assets", "browser-plugin.js"),
		[]byte("export default true"), 0o600,
	); err != nil {
		t.Fatal(err)
	}
	httpServer := startHTTPTestGallery(t, gallery)

	status, _, body := httpCall(
		t, httpServer.Client(), http.MethodGet,
		httpServer.URL+"/api/plugins.json", "", nil,
	)
	if status != http.StatusOK || !json.Valid(body) {
		t.Fatalf("plugins = %d %s", status, body)
	}
	for _, value := range []string{
		`"name":"objects"`, `"kind":"service"`, `"state":"registered"`,
		`"ready":true`, `"entryFields":["plugin.objects"]`,
		`"name":"` + failed.URL + `"`, `"state":"failed"`,
		`"error":"request to ` + failed.URL + `/plugin.json failed: HTTP 503"`,
	} {
		if !strings.Contains(string(body), value) {
			t.Errorf("plugin response lacks %s: %s", value, body)
		}
	}

	status, _, body = httpCall(
		t, httpServer.Client(), http.MethodGet, httpServer.URL+"/", "", nil,
	)
	if status != http.StatusOK ||
		!strings.Contains(string(body), `"plugins":["assets/browser-plugin.js"]`) {
		t.Fatalf("page = %d %s", status, body)
	}
	status, _, body = httpCall(
		t, httpServer.Client(), http.MethodGet,
		httpServer.URL+"/assets/browser-plugin.js", "", nil,
	)
	if status != http.StatusOK || string(body) != "export default true" {
		t.Fatalf("browser plugin = %d %s", status, body)
	}
}

func TestLoadGalleryRejectsBackendJavaScriptPlugins(t *testing.T) {
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	webapp := t.TempDir()
	if err := os.WriteFile(filepath.Join(webapp, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	config := writeConfig(t,
		"database: {file: "+filepath.Join(fixture, "database.db")+"}\n"+
			"storage: {dir: "+t.TempDir()+"}\n"+
			"pluginManager: {plugins: [./legacy.js]}\n",
	)
	_, err = loadGallery(config)
	if err == nil || !strings.Contains(err.Error(), "backend JavaScript plugin") {
		t.Fatalf("error = %v", err)
	}
}

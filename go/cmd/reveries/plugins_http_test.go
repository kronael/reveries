package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/plugins"
)

func TestHTTPPluginDescriptors(t *testing.T) {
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
		"pluginManager: {plugins: [{url: "+service.URL+"}, {url: "+failed.URL+"}]}\n",
	)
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
}

func TestHTTPPluginRefreshesExpiredReadiness(t *testing.T) {
	var ready atomic.Bool
	var probes atomic.Int32
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSON(writer, http.StatusOK, plugins.RemoteDescriptor{
				Name: "objects", Version: "1.0.0", APIVersion: "1.0",
				Capabilities: []plugins.RemoteCapability{{
					Name: "objects", Hooks: []string{"database"},
					EntrySuffix: "objects.json", MediaTypes: []string{"image"},
				}},
			})
		case "/ready":
			probes.Add(1)
			if ready.Load() {
				writeJSON(writer, http.StatusOK, map[string]bool{"ready": true})
			} else {
				writeError(writer, http.StatusServiceUnavailable, "warming up")
			}
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(service.Close)
	now := time.Now()
	registry := plugins.NewExtensionRegistry()
	_, err := plugins.LoadServicesInto(t.Context(), registry, []string{service.URL}, plugins.ServiceOptions{
		ReadyTTL: time.Second, Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	gallery := &Gallery{plugins: registry}
	check := func(wantReady bool, wantProbes int32) {
		t.Helper()
		recorder := httptest.NewRecorder()
		gallery.handlePlugins(recorder, httptest.NewRequest(http.MethodGet, "/api/plugins.json", nil))
		var response pluginAPIResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if len(response.Data) != 1 || response.Data[0].Name != "objects" ||
			response.Data[0].State != "registered" || response.Data[0].Ready != wantReady ||
			(response.Data[0].HealthError == "") != wantReady || probes.Load() != wantProbes {
			t.Fatalf("plugin status = %+v, probes = %d", response.Data, probes.Load())
		}
	}
	check(false, 1)
	ready.Store(true)
	check(false, 1)
	now = now.Add(time.Second)
	check(true, 2)
	service.Close()
	check(true, 2)
	now = now.Add(time.Second)
	check(false, 2)
}

func TestHTTPPluginListingBeforeTheFirstDatabase(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte("{"))
	}))
	t.Cleanup(service.Close)
	webapp := t.TempDir()
	if err := os.WriteFile(filepath.Join(webapp, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	config := writeConfig(t, "database: {file: "+filepath.Join(t.TempDir(), "missing.db")+"}\n"+
		"storage: {dir: "+t.TempDir()+"}\n"+
		"server: {prefix: /reveries, basePath: /reveries, importSources: false}\n"+
		"pluginManager: {plugins: [{url: "+service.URL+"}]}\n")
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path string
		code int
		body string
	}{
		{"/reveries/plugin-status", http.StatusOK, `"items":[]`},
		{"/reveries/api/plugins.json", http.StatusOK, `"state":"failed"`},
		{"/reveries/", http.StatusServiceUnavailable, "Database file is not loaded yet."},
	} {
		recorder := httptest.NewRecorder()
		gallery.routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
		if recorder.Code != test.code || !strings.Contains(recorder.Body.String(), test.body) {
			t.Errorf("%s = %d %s", test.path, recorder.Code, recorder.Body.String())
		}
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

package main

import (
	"context"
	"encoding/json"
	"fmt"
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
	failed := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		user, password, ok := request.BasicAuth()
		if request.URL.Path != "/plugin.json" || request.URL.Query().Get("token") != "plugin-token" ||
			!ok || user != "plugin-user" || password != "plugin-password" {
			t.Error("discovery request did not retain the configured authentication")
		}
		writeError(writer, http.StatusServiceUnavailable, "not ready")
	}))
	t.Cleanup(failed.Close)
	gallery := newHTTPTestGallery(t,
		"extractor: {apiServer: {url: ''}}\n"+
			fmt.Sprintf("pluginManager: {plugins: [{url: %q}, {url: %q}]}\n",
				service.URL, strings.Replace(failed.URL, "://", "://plugin-user:plugin-password@", 1)+"?token=plugin-token"),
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
		`"error":"Plugin registration failed.`,
	} {
		if !strings.Contains(string(body), value) {
			t.Errorf("plugin response lacks %s: %s", value, body)
		}
	}
	for _, secret := range []string{"plugin-user", "plugin-password", "plugin-token"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("plugin response leaked %s: %s", secret, body)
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
		"extractor: {apiServer: {url: ''}}\n"+
		fmt.Sprintf("server: {prefix: /reveries, port: %d}\n", availablePort(t))+
		"pluginManager: {plugins: [{url: "+service.URL+"}]}\n")
	runtime, err := defaultCLIRuntime()
	if err != nil {
		t.Fatal(err)
	}
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- runCLI(ctx, []string{"serve", "--config", config}, runtime) }()
	base := "http://" + gallery.Address + "/reveries"
	waitForHTTPStatus(t, result, base+"/api/plugins.json", http.StatusOK)
	for _, test := range []struct {
		path string
		code int
		body string
	}{
		{"/plugin-status", http.StatusOK, `"items":[]`},
		{"/api/plugins.json", http.StatusOK, `"state":"failed"`},
		{"/", http.StatusServiceUnavailable, "The gallery is starting. Try again in a minute."},
	} {
		code, _, body := httpCall(t, &http.Client{Timeout: time.Second}, http.MethodGet, base+test.path, "", nil)
		if code != test.code || !strings.Contains(string(body), test.body) {
			t.Errorf("%s = %d %s", test.path, code, body)
		}
	}
	cancel()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPPluginShowsDiscoveryWarningWithReadyCache(t *testing.T) {
	var malformed atomic.Bool
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			if malformed.Load() {
				fmt.Fprint(writer, "{")
				return
			}
			writeJSON(writer, http.StatusOK, plugins.RemoteDescriptor{
				Name: "objects", Version: "1.0.0", APIVersion: "1.0",
				Capabilities: []plugins.RemoteCapability{{
					Name: "objects", Hooks: []string{"database"},
					EntrySuffix: "objects.json", MediaTypes: []string{"image"},
				}},
			})
		case "/ready":
			writeJSON(writer, http.StatusOK, map[string]bool{"ready": true})
		}
	}))
	t.Cleanup(service.Close)
	options := plugins.ServiceOptions{CacheFile: filepath.Join(t.TempDir(), "cache.json")}
	if _, err := plugins.LoadServicesInto(t.Context(), plugins.NewExtensionRegistry(), []string{service.URL}, options); err != nil {
		t.Fatal(err)
	}
	malformed.Store(true)
	registry := plugins.NewExtensionRegistry()
	if _, err := plugins.LoadServicesInto(t.Context(), registry, []string{service.URL}, options); err != nil {
		t.Fatal(err)
	}
	gallery := &Gallery{plugins: registry}
	response := httptest.NewRecorder()
	gallery.handlePlugins(response, httptest.NewRequest(http.MethodGet, "/", nil))
	var result pluginAPIResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 || !result.Data[0].Ready || !result.Data[0].Cached ||
		result.Data[0].Warning == "" || result.Data[0].HealthError != "" {
		t.Fatalf("plugin inventory = %+v", result.Data)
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
	if err == nil || !strings.Contains(err.Error(), "reveries.config.schema.json") {
		t.Fatalf("error = %v", err)
	}
}

func TestPluginMessageShowsAdminsTheErrorWithoutSecrets(t *testing.T) {
	message := `Get "http://plugin-user:xxxxx@127.0.0.1:9/plugin.json?token=plugin-token": connection refused`
	if got := pluginMessage(false, message, "Plugin health check failed."); got != "Plugin health check failed." {
		t.Errorf("member message = %q", got)
	}
	want := `Get "http://127.0.0.1:9/plugin.json": connection refused`
	if got := pluginMessage(true, message, "Plugin health check failed."); got != want {
		t.Errorf("admin message = %q, want %q", got, want)
	}
	if got := pluginMessage(true, "", "Plugin health check failed."); got != "" {
		t.Errorf("no error = %q", got)
	}
}

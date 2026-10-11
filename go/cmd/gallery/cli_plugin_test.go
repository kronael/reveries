package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func TestCLIPluginListUsesServiceDescriptor(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSONResponse(t, writer, map[string]any{
				"name": "vision", "version": "1.0.0", "apiVersion": "1.0",
				"capabilities": []any{map[string]any{
					"name": "objects", "hooks": []string{"extractor", "database"},
					"entrySuffix": "objects.json", "mediaTypes": []string{"image"},
					"fields": []any{map[string]any{"from": "data", "to": "plugin.objects"}},
				}},
			})
		case "/extract.schema.json":
			writeJSONResponse(t, writer, map[string]any{"type": "object"})
		case "/ready":
			writeJSONResponse(t, writer, map[string]any{"ready": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer service.Close()
	runtime := testCLIRuntime(t)
	storageDir := filepath.Join(runtime.workingDir, "storage")
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
	config := "storage:\n  dir: '" + storageDir + "'\n" +
		"pluginManager:\n  plugins:\n    - url: '" + service.URL + "'\n"
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"plugin", "list", "--json", "--config", configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	var status []map[string]any
	if err := json.Unmarshal(output.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if len(status) != 1 || status[0]["name"] != "vision" || status[0]["ready"] != true {
		t.Fatalf("status = %+v", status)
	}
}

func TestCLIPluginListRejectsLegacyBackendJavaScript(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
	config := "pluginManager:\n  plugins:\n    - './legacy-plugin.js'\n"
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	err := runCLI(context.Background(), []string{
		"plugin", "list", "--config", configFile,
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "DOWN compiled legacy-plugin.js") ||
		!strings.Contains(output.String(), "compiled Go plugin or HTTP plugin service") {
		t.Fatalf("output = %q", output.String())
	}
}

func TestCLIPluginListUsesTheCompiledRegistryAndShowsFailedServices(t *testing.T) {
	failed := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "down", http.StatusServiceUnavailable)
	}))
	defer failed.Close()
	runtime := testCLIRuntime(t)
	runtime.plugins = plugins.NewExtensionRegistry([]plugins.SchemaBinding{
		{Type: "extractor", Schema: plugins.ExtractorSchema},
	}, nil, nil)
	compiled := &plugins.Plugin{Name: "builtin", Version: "1.0.0"}
	if err := runtime.plugins.Register(compiled, "extractor", map[string]any{
		"name": "metadata", "create": plugins.Func{},
	}); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
	config := "pluginManager:\n  plugins:\n    - url: '" + failed.URL + "'\n"
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"plugin", "list", "--config", configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "READY compiled builtin") ||
		!strings.Contains(output.String(), "DOWN service "+failed.URL) ||
		!strings.Contains(output.String(), "HTTP 503") {
		t.Fatalf("human catalog = %q", output.String())
	}
}

func TestCLIExtractFailsClosedForNeverSeenService(t *testing.T) {
	failed := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "down", http.StatusServiceUnavailable)
	}))
	defer failed.Close()
	runtime := testCLIRuntime(t)
	err := runCLI(context.Background(), []string{
		"extract", "--index", filepath.Join(t.TempDir(), "missing.idx"),
		"--storage", t.TempDir(), "--api-server", failed.URL,
	}, runtime)
	if err == nil || !strings.Contains(err.Error(), "plugin service") ||
		!strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("failed-service guard = %v", err)
	}
}

func TestPluginListAndHTTPAPIReadTheSameRegistry(t *testing.T) {
	runtime := testCLIRuntime(t)
	runtime.plugins = plugins.NewExtensionRegistry([]plugins.SchemaBinding{
		{Type: "extractor", Schema: plugins.ExtractorSchema},
	}, nil, nil)
	if err := runtime.plugins.Register(
		&plugins.Plugin{Name: "builtin", Version: "1.0.0"},
		"extractor", map[string]any{"name": "metadata", "create": plugins.Func{}},
	); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
	if err := os.WriteFile(configFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"plugin", "list", "--json", "--config", configFile,
	}, runtime); err != nil {
		t.Fatal(err)
	}
	gallery := &Gallery{plugins: runtime.plugins}
	recorder := httptest.NewRecorder()
	gallery.handlePlugins(recorder, httptest.NewRequest(http.MethodGet, "/api/plugins.json", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("API status = %d", recorder.Code)
	}
	var cliCatalog, apiCatalog []map[string]any
	if err := json.Unmarshal(output.Bytes(), &cliCatalog); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &apiCatalog); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cliCatalog, apiCatalog) {
		t.Fatalf("CLI catalog %#v differs from API %#v", cliCatalog, apiCatalog)
	}
}

func TestCLIPluginListShowsDuplicateRegistrationInHumanAndJSON(t *testing.T) {
	first := cliPluginService(t, "duplicate")
	defer first.Close()
	second := cliPluginService(t, "duplicate")
	defer second.Close()
	for _, jsonOutput := range []bool{false, true} {
		runtime := testCLIRuntime(t)
		configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
		config := "storage: {dir: '" + t.TempDir() + "'}\npluginManager:\n  plugins:\n" +
			"    - url: '" + first.URL + "'\n    - url: '" + second.URL + "'\n"
		if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		args := []string{"plugin", "list", "--config", configFile}
		if jsonOutput {
			args = append(args, "--json")
		}
		var output bytes.Buffer
		runtime.out = &output
		if err := runCLI(context.Background(), args, runtime); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output.String(), "duplicate plugin name duplicate") {
			t.Fatalf("json=%v output = %q", jsonOutput, output.String())
		}
	}
}

func TestFinalizedRoutesMountPluginAPIUnderConfiguredPrefix(t *testing.T) {
	registry := plugins.NewExtensionRegistry([]plugins.SchemaBinding{
		{Type: "extractor", Schema: plugins.ExtractorSchema},
	}, nil, nil)
	if err := registry.Register(
		&plugins.Plugin{Name: "builtin", Version: "1.0.0"},
		"extractor", map[string]any{"name": "metadata", "create": plugins.Func{}},
	); err != nil {
		t.Fatal(err)
	}
	gallery := &Gallery{
		config:  &galleryConfig{Server: serverConfig{Prefix: "/gallery"}},
		plugins: registry,
	}
	outer := http.NewServeMux()
	outer.HandleFunc("GET /api/plugins.json", gallery.handlePlugins)
	outer.HandleFunc("GET /health", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})
	handler := finalizeGalleryRoutes(gallery, outer)

	pluginResponse := httptest.NewRecorder()
	handler.ServeHTTP(pluginResponse, httptest.NewRequest(
		http.MethodGet, "/gallery/api/plugins.json", nil,
	))
	if pluginResponse.Code != http.StatusOK || !strings.Contains(pluginResponse.Body.String(), `"name":"builtin"`) {
		t.Fatalf("plugin API = %d %s", pluginResponse.Code, pluginResponse.Body.String())
	}
	healthResponse := httptest.NewRecorder()
	handler.ServeHTTP(healthResponse, httptest.NewRequest(http.MethodGet, "/gallery/health", nil))
	if healthResponse.Code != http.StatusOK {
		t.Fatalf("prefixed health = %d", healthResponse.Code)
	}
	unprefixed := httptest.NewRecorder()
	handler.ServeHTTP(unprefixed, httptest.NewRequest(http.MethodGet, "/health", nil))
	if unprefixed.Code != http.StatusNotFound {
		t.Fatalf("unprefixed health = %d", unprefixed.Code)
	}
}

func cliPluginService(t *testing.T, name string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSONResponse(t, writer, map[string]any{
				"name": name, "version": "1.0.0", "apiVersion": "1.0",
				"capabilities": []any{map[string]any{
					"name": "objects", "hooks": []string{"extractor", "database"},
					"entrySuffix": "objects.json", "mediaTypes": []string{"image"},
					"fields": []any{map[string]any{"from": "data", "to": "plugin.objects"}},
				}},
			})
		case "/extract.schema.json":
			writeJSONResponse(t, writer, map[string]any{"type": "object"})
		case "/ready":
			writeJSONResponse(t, writer, map[string]any{"ready": true})
		default:
			http.NotFound(writer, request)
		}
	}))
}

func writeJSONResponse(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Error(err)
	}
}

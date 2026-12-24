package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gallerypipeline "github.com/kronael/reveries/go/internal/pipeline"
	"github.com/kronael/reveries/go/internal/plugins"
)

type cliTestExtractor struct{}

func (cliTestExtractor) Name() string  { return "metadata" }
func (cliTestExtractor) Phase() string { return "file" }
func (cliTestExtractor) Extract(
	context.Context,
	plugins.ExtractionInput,
) ([]plugins.ExtractionArtifact, error) {
	return nil, nil
}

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
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := "storage:\n  dir: '" + storageDir + "'\n" +
		"extractor: {apiServer: {url: ''}}\n" +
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

func TestCLIConfiguredServiceTimeoutAppliesToImportAndServer(t *testing.T) {
	tests := []struct {
		name    string
		args    func(string) []string
		prepare func(*cliRuntime)
	}{
		{
			name: "import",
			args: func(configFile string) []string {
				return []string{"run", "import", "--config", configFile}
			},
		},
		{
			name: "server",
			args: func(configFile string) []string {
				return []string{"server", "--config", configFile}
			},
			prepare: func(runtime *cliRuntime) {
				runtime.serve = func(launch serverLaunch) error {
					_, err := gallerypipeline.Import(
						launch.Context, launch.Sources.Options,
					)
					return err
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			requestStarted := make(chan struct{}, 1)
			releaseRequest := make(chan struct{})
			service := httptest.NewServer(http.HandlerFunc(
				func(writer http.ResponseWriter, request *http.Request) {
					switch request.URL.Path {
					case "/plugin.json":
						writeJSONResponse(t, writer, map[string]any{
							"name": "vision", "version": "1.0.0",
							"apiVersion": "1.0",
							"capabilities": []any{map[string]any{
								"name": "objects", "hooks": []string{"extractor"},
								"entrySuffix": "objects.json",
								"mediaTypes":  []string{"image"},
							}},
						})
					case "/extract.schema.json":
						writeJSONResponse(t, writer, map[string]any{"type": "object"})
					case "/ready":
						writeJSONResponse(t, writer, map[string]any{"ready": true})
					case "/extract":
						requestStarted <- struct{}{}
						<-releaseRequest
					default:
						http.NotFound(writer, request)
					}
				},
			))
			defer service.Close()
			defer close(releaseRequest)
			runtime := testCLIRuntime(t)
			sourceDir := filepath.Join(runtime.workingDir, "photos")
			if err := os.Mkdir(sourceDir, 0o755); err != nil {
				t.Fatal(err)
			}
			writeNativeImage(t, filepath.Join(sourceDir, "photo.jpg"))
			configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
			config := "sources:\n  - dir: '" + sourceDir +
				"'\n    index: '" + filepath.Join(runtime.workingDir, "photos.idx") + "'\n" +
				"storage: {dir: '" + filepath.Join(runtime.workingDir, "storage") + "'}\n" +
				"database: {file: '" + filepath.Join(runtime.workingDir, "database.db") + "'}\n" +
				"extractor:\n  geoReverse: {geonames: ''}\n  image: {previewSizes: [16]}\n" +
				"  apiServer:\n    url: '" + service.URL + "'\n    timeout: 0.02\n"
			if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
			if test.prepare != nil {
				test.prepare(&runtime)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			started := time.Now()
			err := runCLI(ctx, test.args(configFile), runtime)
			elapsed := time.Since(started)
			if elapsed >= 10*time.Second {
				t.Fatalf("configured timeout took %v: %v", elapsed, err)
			}
			select {
			case <-requestStarted:
			default:
				t.Fatal("service extraction boundary was not reached")
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(runtime.workingDir, "database.db")); err != nil {
				t.Fatalf("the photo is not imported: %v", err)
			}
		})
	}
}

func TestCLIPluginListRejectsLegacyBackendJavaScript(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := "pluginManager:\n  plugins:\n    - './legacy-plugin.js'\n"
	if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	runtime.out = &output
	err := runCLI(context.Background(), []string{
		"plugin", "list", "--config", configFile,
	}, runtime)
	if err == nil || !strings.Contains(err.Error(), `backend JavaScript plugin "./legacy-plugin.js"`) ||
		!strings.Contains(err.Error(), "compiled Go plugin or HTTP plugin service") {
		t.Fatalf("error = %v", err)
	}
	if output.Len() != 0 {
		t.Fatalf("output = %q", output.String())
	}
}

func TestCLIPluginListIncludesTheConfiguredAPIServer(t *testing.T) {
	embeddings := cliPluginService(t, "embeddings")
	defer embeddings.Close()
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := "storage: {dir: '" + t.TempDir() + "'}\n" +
		"extractor:\n  apiServer:\n    url: '" + embeddings.URL + "'\n"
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
	if len(status) != 1 || status[0]["name"] != "embeddings" ||
		status[0]["url"] != embeddings.URL || status[0]["ready"] != true {
		t.Fatalf("status = %+v", status)
	}
}

func TestCLIPluginListUsesTheCompiledRegistryAndShowsFailedServices(t *testing.T) {
	failed := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "down", http.StatusServiceUnavailable)
	}))
	defer failed.Close()
	runtime := testCLIRuntime(t)
	runtime.plugins = plugins.NewExtensionRegistry()
	compiled := &plugins.Plugin{Name: "builtin", Version: "1.0.0"}
	if err := runtime.plugins.RegisterExtractor(compiled, cliTestExtractor{}); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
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
	runtime.plugins = plugins.NewExtensionRegistry()
	if err := runtime.plugins.RegisterExtractor(
		&plugins.Plugin{Name: "builtin", Version: "1.0.0"},
		cliTestExtractor{},
	); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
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
	var cliCatalog []map[string]any
	var apiResponse struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(output.Bytes(), &cliCatalog); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &apiResponse); err != nil {
		t.Fatal(err)
	}
	if len(cliCatalog) != len(apiResponse.Data) || cliCatalog[0]["name"] != apiResponse.Data[0]["name"] || cliCatalog[0]["kind"] != apiResponse.Data[0]["kind"] {
		t.Fatalf("CLI catalog %#v differs from API %#v", cliCatalog, apiResponse.Data)
	}
}

func TestCLIPluginListShowsDuplicateRegistrationInHumanAndJSON(t *testing.T) {
	first := cliPluginService(t, "duplicate")
	defer first.Close()
	second := cliPluginService(t, "duplicate")
	defer second.Close()
	for _, jsonOutput := range []bool{false, true} {
		runtime := testCLIRuntime(t)
		configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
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

func TestCLIPluginListPrintsInventoryWhenDependenciesFail(t *testing.T) {
	blocked := cliPluginService(t, "blocked", "absent")
	defer blocked.Close()
	dependent := cliPluginService(t, "dependent", "blocked")
	defer dependent.Close()
	runtime := testCLIRuntime(t)
	working := &plugins.Plugin{Name: "working", Version: "1.0.0"}
	if err := runtime.plugins.RegisterExtractor(working, cliTestExtractor{}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	runtime.out = &out
	config := writeConfig(t, "storage: {dir: "+t.TempDir()+"}\n"+
		"pluginManager: {plugins: [{url: "+blocked.URL+"}, {url: "+dependent.URL+"}]}\n")
	err := runCLI(t.Context(), []string{"plugin", "list", "--config", config, "--json"}, runtime)
	if err == nil || !strings.Contains(err.Error(), "Missing required dependency") {
		t.Fatalf("dependency error = %v", err)
	}
	var inventory []plugins.ServiceStatus
	if err := json.Unmarshal(out.Bytes(), &inventory); err != nil {
		t.Fatalf("decode inventory: %v (output %q)", err, &out)
	}
	status := map[string]plugins.ServiceStatus{}
	for _, item := range inventory {
		status[item.Name] = item
	}
	if !status["working"].Ready || status["blocked"].Ready || status["dependent"].Ready ||
		!strings.Contains(status["blocked"].Error, "Missing required dependency absent") ||
		!strings.Contains(status["dependent"].Error, "Missing required dependency blocked") {
		t.Fatalf("inventory = %+v", inventory)
	}
}

func cliPluginService(t *testing.T, name string, requires ...string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writeJSONResponse(t, writer, map[string]any{
				"name": name, "version": "1.0.0", "apiVersion": "1.0",
				"requires": append([]string{}, requires...),
				"capabilities": []any{map[string]any{
					"name": name, "hooks": []string{"extractor", "database"},
					"entrySuffix": name + ".json", "mediaTypes": []string{"image"},
					"fields": []any{map[string]any{"from": "data", "to": "plugin." + name}},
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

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
	err := runCLI(context.Background(), []string{
		"plugin", "list", "--config", configFile,
	}, runtime)
	if err == nil || !strings.Contains(err.Error(), "compiled Go plugin or HTTP plugin service") {
		t.Fatalf("error = %v", err)
	}
}

func writeJSONResponse(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Error(err)
	}
}

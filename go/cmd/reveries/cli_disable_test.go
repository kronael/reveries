package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIImportLeavesADisabledCapabilityOut(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			capabilities := []any{}
			for _, name := range []string{"text", "faces", "objects"} {
				capabilities = append(capabilities, map[string]any{
					"name": name, "hooks": []string{"extractor"},
					"entrySuffix": name + ".json", "mediaTypes": []string{"image"},
				})
			}
			writeJSONResponse(t, writer, map[string]any{
				"name": "stub", "version": "1.0.0", "apiVersion": "1.0",
				"capabilities": capabilities,
			})
		case "/extract.schema.json":
			writeJSONResponse(t, writer, map[string]any{"type": "object"})
		case "/ready":
			writeJSONResponse(t, writer, map[string]any{"ready": true})
		default:
			writeJSONResponse(t, writer, map[string]any{})
		}
	}))
	defer service.Close()

	runtime := testCLIRuntime(t)
	layout := newImportLifecycleLayout(t, runtime)
	writeImportLifecycleImage(t, filepath.Join(layout.sourceDir, "one.jpg"), "#cc3311")
	setNativeToolPath(t, "ffmpeg", "exiftool")
	writeContractFile(t, layout.configFile, fmt.Sprintf(`sources: [{dir: %q, index: %q}]
storage: {dir: %q}
database: {file: %q}
extractor:
  geoReverse: {geonames: ''}
  apiServer: {url: %q, disable: [textRecognition]}
`, layout.sourceDir, layout.indexFile, layout.storageDir, layout.database, service.URL))
	err := runCLI(context.Background(), []string{"run", "import", "--config", layout.configFile}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"objects": 1, "text": 0, "faces": 1} {
		files, err := filepath.Glob(filepath.Join(layout.storageDir, "*", "*", "*-"+name+".json"))
		if err != nil || len(files) != want {
			t.Errorf("%s results = %v, error = %v", name, files, err)
		}
	}
}

func TestCLIRefusesToDisableAnythingButTextRecognition(t *testing.T) {
	for _, name := range []string{"faces", "objects", "semanticEmbeddings", "faceDetection"} {
		runtime := testCLIRuntime(t)
		layout := newImportLifecycleLayout(t, runtime)
		writeContractFile(t, layout.configFile, "extractor: {apiServer: {disable: ["+name+"]}}\n")
		err := runCLI(context.Background(), []string{"run", "import", "--config", layout.configFile}, runtime)
		if err == nil || !strings.Contains(err.Error(), "/extractor/apiServer/disable/0") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestContractS13ToS17CommandInventory(t *testing.T) {
	tests := []struct {
		name string
		args []string
		path string
		want map[string]any
	}{
		{name: "database remove", args: []string{"database", "remove", "--query", "tag:keep", "--dry-run"}, path: "database remove", want: map[string]any{"query": "tag:keep", "dryRun": true}},
		{name: "storage purge", args: []string{"storage", "purge", "--dry-run"}, path: "storage purge", want: map[string]any{"dryRun": true}},
		{name: "export metadata", args: []string{"export", "meta", "--dry-run", "--changes-after", "2026-01-02T03:04:05Z"}, path: "export meta", want: map[string]any{"dryRun": true, "changesAfter": "2026-01-02T03:04:05Z"}},
		{name: "export static", args: []string{"export", "static", "--base-path", "/gallery/", "--file", "site.zip", "--keep"}, path: "export static", want: map[string]any{"basePath": "/gallery/", "file": "site.zip", "keep": true}},
		{name: "fetch", args: []string{"fetch", "--url", "https://gallery", "--download-all", "--force-download", "--delete", "--watch"}, path: "fetch", want: map[string]any{"serverUrl": "https://gallery", "downloadAll": true, "forceDownload": true, "delete": true, "watch": true}},
		{name: "cast", args: []string{"cast", "--url", "https://gallery", "--shuffle", "--reverse", "--no-proxy", "--max-preview-size", "1280"}, path: "cast", want: map[string]any{"serverUrl": "https://gallery", "random": true, "reverse": true, "proxy": false, "maxPreviewSize": float64(1280)}},
		{name: "interactive", args: []string{"interactive", "--config", "gallery.yml"}, path: "interactive", want: map[string]any{"config": "gallery.yml"}},
		{name: "compiled plugin", args: []string{"plugin", "create", "--name", "vision", "--sourceType", "go-compiled", "--modules", "extractor", "--environment", "browser"}, path: "plugin create", want: map[string]any{"name": "vision", "sourceType": "go-compiled", "modules": []any{"extractor"}, "environment": []any{"browser"}}},
		{name: "service plugin", args: []string{"plugin", "create", "--name", "vision", "--sourceType", "go-service"}, path: "plugin create", want: map[string]any{"name": "vision", "sourceType": "go-service"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			invocation, err := parseCLI(test.args)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(invocation.path, " "); got != test.path {
				t.Fatalf("path=%q want=%q", got, test.path)
			}
			for key, want := range test.want {
				if got := invocation.values[key]; !reflect.DeepEqual(got, want) {
					t.Errorf("%s=%#v want=%#v", key, got, want)
				}
			}
		})
	}
}

func TestInteractiveRequiresTTYAndMapsProductionCommands(t *testing.T) {
	runtime := testCLIRuntime(t)
	err := runCLI(context.Background(), []string{"interactive"}, runtime)
	if err == nil || !strings.Contains(err.Error(), "needs a TTY") || !strings.Contains(err.Error(), "--help") {
		t.Fatalf("error=%v", err)
	}
	wants := map[string]string{
		"1": "run init", "2": "run import", "3": "server", "4": "export static",
		"5": "config", "6": "extract --concurrent 1 --skip 0 --limit 0 --print-entry",
		"7": "database create", "8": "plugin list",
	}
	for choice, want := range wants {
		args, ok := interactiveCommand(choice)
		if !ok || strings.Join(args, " ") != want {
			t.Errorf("choice %s=%v,%v", choice, args, ok)
		}
	}
}

func TestInteractiveScriptExecutesNativeActionsAndReturnsToMenu(t *testing.T) {
	runtime := testCLIRuntime(t)
	packageDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	projectRoot := filepath.Clean(filepath.Join(packageDir, "..", "..", ".."))
	template, err := os.ReadFile(filepath.Join(projectRoot, "reveries.config-example.yml"))
	if err != nil {
		t.Fatal(err)
	}
	nativeTemplate := strings.Replace(string(template), "#extractor:", "extractor:", 1)
	nativeTemplate = strings.Replace(nativeTemplate, "  #apiServer:", "  apiServer:", 1)
	nativeTemplate = strings.Replace(nativeTemplate,
		"    #url: 'http://127.0.0.1:3001'", "    url: ''", 1)
	if err := os.WriteFile(filepath.Join(runtime.workingDir,
		"reveries.config-example.yml"), []byte(nativeTemplate), 0o644); err != nil {
		t.Fatal(err)
	}
	runtime.galleryDir = runtime.workingDir
	runtime.interactive = true
	runtime.env["HOME"] = runtime.homeDir
	runtime.env["REVERIES_BASE_DIR"] = runtime.homeDir
	runtime.env["REVERIES_CONFIG_DIR"] = runtime.workingDir
	runtime.env["REVERIES_CACHE_DIR"] = filepath.Join(runtime.workingDir, "cache")
	sourceDir := filepath.Join(runtime.workingDir, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	webappDir := filepath.Join(runtime.workingDir, "webapp")
	if err := os.Mkdir(webappDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webappDir, "index.html"), []byte(`<base href="./"><script>window.__homeGallery={}</script>`), 0o644); err != nil {
		t.Fatal(err)
	}
	runtime.env["REVERIES_WEBAPP_DIR"] = webappDir
	serverCalled := false
	runtime.serve = func(serverLaunch) error {
		serverCalled = true
		return nil
	}
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	runtime.in = strings.NewReader(strings.Join([]string{
		"1", sourceDir,
		"2",
		"5",
		"6",
		"7",
		"4",
		"3",
		"q",
	}, "\n") + "\n")
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{"interactive", "--config", configFile}, runtime); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"initialized configuration", "imported 0 files", "expanded configuration",
		"extracted 0 entries", "database unchanged with 0 entries", "exported 0 entries",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("output omits %q:\n%s", want, output.String())
		}
	}
	if !serverCalled {
		t.Fatal("server selection did not dispatch the native server action")
	}
	if count := strings.Count(output.String(), "1 init"); count != 8 {
		t.Fatalf("menu rendered %d times, want once per action plus quit", count)
	}
	if _, err := os.Stat(filepath.Join(runtime.workingDir, "reveries-export", "index.html")); err != nil {
		t.Fatalf("static export was not published: %v", err)
	}
}

func TestInteractiveBlankInitCancelsWithoutWriting(t *testing.T) {
	runtime := testCLIRuntime(t)
	runtime.interactive = true
	runtime.in = strings.NewReader("1\n\nq\n")
	var output bytes.Buffer
	runtime.out = &output
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := runCLI(context.Background(), []string{"interactive", "--config", configFile}, runtime); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(configFile); !os.IsNotExist(err) {
		t.Fatalf("cancelled init wrote config: %v", err)
	}
}

func TestCLIPluginCreateMapsLegacyFlagToCompiledGo(t *testing.T) {
	runtime := testCLIRuntime(t)
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{
		"plugin", "create", "--name", "vision", "--dir", runtime.workingDir,
		"--sourceType", "typescript", "--environment", "browser",
	}, runtime); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "compiled Go plugin scaffold") ||
		!strings.Contains(output.String(), "backend JavaScript is not loaded") {
		t.Fatalf("output=%q", output.String())
	}
	if _, err := os.Stat(filepath.Join(runtime.workingDir, "vision", "register.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(runtime.workingDir, "vision", "browser", "plugin.ts")); err != nil {
		t.Fatal(err)
	}
}

func TestStdinInteractiveRejectsDevNull(t *testing.T) {
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	original := os.Stdin
	os.Stdin = input
	t.Cleanup(func() { os.Stdin = original })
	if stdinInteractive() {
		t.Fatal("/dev/null reported as an interactive terminal")
	}
}

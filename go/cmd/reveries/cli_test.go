package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/plugins"
)

func TestCLIHelpListsEveryCommand(t *testing.T) {
	runtime := testCLIRuntime(t)
	var output bytes.Buffer
	runtime.out = &output

	if err := runCLI(context.Background(), []string{"--help"}, runtime); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"server", "serve", "storage", "export", "run", "plugin"} {
		if !strings.Contains(output.String(), command) {
			t.Errorf("help omits %s", command)
		}
	}

	var defaultOutput bytes.Buffer
	runtime.out = &defaultOutput
	if err := runCLI(context.Background(), nil, runtime); err != nil {
		t.Fatal(err)
	}
	if defaultOutput.String() != output.String() {
		t.Errorf("no-arg output = %q, want %q", defaultOutput.String(), output.String())
	}
}

func TestCLIFullVersionReportsAllBuildMetadata(t *testing.T) {
	runtime := testCLIRuntime(t)
	runtime.build = buildMetadata{
		Version: "1.20.0", Commit: "abc123", Created: "2026-01-01T00:00:00Z", CreatedBy: "go1.27.5",
	}
	var output bytes.Buffer
	runtime.out = &output
	if err := runCLI(context.Background(), []string{"--full-version"}, runtime); err != nil {
		t.Fatal(err)
	}
	want := "Build version: 1.20.0 (commit abc123) created by go1.27.5 at 2026-01-01T00:00:00Z\n"
	if output.String() != want {
		t.Fatalf("full version = %q, want %q", output.String(), want)
	}
}

func TestCLIBuildDateWithoutAStampIsUnknown(t *testing.T) {
	// A test binary carries no build date.
	if created := currentBuildMetadata().Created; created != "unknown" {
		t.Fatalf("created = %q", created)
	}
}

func TestCLIRunInitWritesSourcesAndRefusesOverwrite(t *testing.T) {
	runtime := testCLIRuntime(t)
	template := filepath.Join(runtime.workingDir, "reveries.config-example.yml")
	if err := os.WriteFile(template, []byte("#sources:\n#  - dir: ~/Pictures\nserver:\n  port: 49179\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := runCLI(context.Background(), []string{"run", "init", "--config", configFile, "--source", "/photos", "--source", "/videos"}, runtime); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "dir: '/photos'") || !strings.Contains(string(data), "dir: '/videos'") {
		t.Fatalf("config = %s", data)
	}
	if err := runCLI(context.Background(), []string{"run", "init", "--config", configFile, "--source", "/other"}, runtime); err == nil {
		t.Fatal("overwrite succeeded without --force")
	}
}

func TestCLIRunInitForceAtomicallyReplacesConfig(t *testing.T) {
	runtime := testCLIRuntime(t)
	template := filepath.Join(runtime.workingDir, "reveries.config-example.yml")
	if err := os.WriteFile(template, []byte("sources:\n  - dir: /old\nserver:\n  port: 49179\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := os.WriteFile(configFile, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{"run", "init", "--config", configFile, "--source", "/new", "--force"}, runtime); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configFile)
	if err != nil || !strings.Contains(string(data), "dir: '/new'") {
		t.Fatalf("replaced config = %s, err = %v", data, err)
	}
}

func TestCLIServerPrecedenceFlagBeforeEnvBeforeFileBeforeDefault(t *testing.T) {
	writeConfig := func(t *testing.T, body string) string {
		t.Helper()
		file := filepath.Join(t.TempDir(), "reveries.config.yml")
		base := "database: {file: /db.db}\nevents: {file: /events.db}\nstorage: {dir: /storage}\n"
		if err := os.WriteFile(file, []byte(base+body), 0o644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	launch := func(t *testing.T, args []string, env map[string]string) serverLaunch {
		t.Helper()
		runtime := testCLIRuntime(t)
		maps.Copy(runtime.env, env)
		var got serverLaunch
		runtime.serve = func(l serverLaunch) error { got = l; return nil }
		if err := runCLI(context.Background(), args, runtime); err != nil {
			t.Fatal(err)
		}
		return got
	}

	// Default when neither flag, env nor file sets host/port.
	cfg := writeConfig(t, "")
	got := launch(t, []string{"server", "--config", cfg}, nil)
	if got.Config.Server.Host != "0.0.0.0" || *got.Config.Server.Port != 3000 {
		t.Fatalf("default = %s:%.0f", got.Config.Server.Host, *got.Config.Server.Port)
	}

	// File overrides default.
	cfg = writeConfig(t, "server: {host: 10.0.0.2, port: 41111}\n")
	got = launch(t, []string{"serve", "--config", cfg}, nil)
	if got.Config.Server.Host != "10.0.0.2" || *got.Config.Server.Port != 41111 {
		t.Fatalf("file = %s:%.0f", got.Config.Server.Host, *got.Config.Server.Port)
	}

	// Env overrides file.
	got = launch(t, []string{"server", "--config", cfg}, map[string]string{
		"REVERIES_HOST": "127.0.0.2",
		"REVERIES_PORT": "42222",
	})
	if got.Config.Server.Host != "127.0.0.2" || *got.Config.Server.Port != 42222 {
		t.Fatalf("env = %s:%.0f", got.Config.Server.Host, *got.Config.Server.Port)
	}

	// Flag overrides env and file.
	got = launch(t, []string{"run", "server", "--config", cfg, "--host", "127.0.0.1", "--port", "43333", "--prefix", "/photos"}, map[string]string{
		"REVERIES_HOST": "127.0.0.2",
		"REVERIES_PORT": "42222",
	})
	if got.Config.Server.Host != "127.0.0.1" || *got.Config.Server.Port != 43333 || got.Config.Server.Prefix != "/photos" {
		t.Fatalf("flag = %s:%.0f prefix=%q", got.Config.Server.Host, *got.Config.Server.Port, got.Config.Server.Prefix)
	}
}

func TestCLIServerFlagsOverrideConfiguredSourceLifecycle(t *testing.T) {
	tests := []struct {
		name      string
		configOff bool
		args      []string
		want      bool
	}{
		{name: "config false stays false", configOff: true, want: false},
		{name: "config true stays true", configOff: false, want: true},
		{name: "no flags turn true off", configOff: false, args: []string{"--no-import-sources", "--no-watch-sources"}, want: false},
		{name: "positive flags turn false on", configOff: true, args: []string{"--import-sources", "--watch-sources"}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := testCLIRuntime(t)
			configFile := filepath.Join(t.TempDir(), "reveries.config.yml")
			setting := "true"
			if tt.configOff {
				setting = "false"
			}
			body := "database: {file: /db.db}\nevents: {file: /events.db}\nstorage: {dir: /storage}\nserver: {importSources: " + setting + ", watchSources: " + setting + "}\n"
			if err := os.WriteFile(configFile, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			var launch serverLaunch
			runtime.serve = func(l serverLaunch) error { launch = l; return nil }
			args := append([]string{"server", "--config", configFile}, tt.args...)
			if err := runCLI(context.Background(), args, runtime); err != nil {
				t.Fatal(err)
			}
			if launch.Sources.Import != tt.want || launch.Sources.Watch != tt.want {
				t.Fatalf("sources = %+v, want both %v", launch.Sources, tt.want)
			}
		})
	}
}

func TestCLICancelledBatchReturnsSignalExitCode(t *testing.T) {
	runtime := testCLIRuntime(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := runCLI(ctx, []string{"run", "import", "--config", "missing.yml"}, runtime)
	var exitErr *cliExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 130 {
		t.Fatalf("cancel error = %v", err)
	}
}

func TestCLIRejectsUnknownAndInvalidFlags(t *testing.T) {
	runtime := testCLIRuntime(t)
	for _, args := range [][]string{
		{"unknown"},
		{"server", "--port", "not-a-number"},
		{"server", "--unknown-flag"},
		{"run", "nope"},
	} {
		if err := runCLI(context.Background(), args, runtime); err == nil {
			t.Errorf("%v succeeded", args)
		}
	}
}

func TestServerLoggingOptionsChangeRealLogSinks(t *testing.T) {
	var console bytes.Buffer
	gallery := newGallery(t, "")
	configureServerLogger(gallery, []loggerConfig{
		{Type: "console", Level: "info", Format: "json"},
	}, &console)
	gallery.logf("serving on %s", "127.0.0.1")
	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(console.Bytes()), &line); err != nil {
		t.Fatalf("console log %q: %v", console.Bytes(), err)
	}
	if line["level"] != "info" || !strings.Contains(line["message"].(string), "serving on 127.0.0.1") {
		t.Fatalf("console log = %v", line)
	}
}

func TestWarnConsoleStillShowsFailures(t *testing.T) {
	var console bytes.Buffer
	gallery := newGallery(t, "")
	configureServerLogger(gallery, []loggerConfig{{Type: "console", Level: "warn"}}, &console)
	gallery.logf("quiet info")
	gallery.errorLogger.Print("broken request")
	if strings.Contains(console.String(), "quiet info") || !strings.Contains(console.String(), "broken request") {
		t.Fatalf("console = %q", console.String())
	}
}

func TestJSONFailureLinesCarryTheErrorLevel(t *testing.T) {
	var console bytes.Buffer
	gallery := newGallery(t, "")
	configureServerLogger(gallery, []loggerConfig{{Type: "console", Level: "error", Format: "json"}}, &console)
	gallery.errorLogger.Print("boom")
	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(console.Bytes()), &line); err != nil {
		t.Fatalf("json line %q: %v", console.Bytes(), err)
	}
	if line["level"] != "error" || line["message"] != "[reveries] boom" {
		t.Fatalf("line = %v", line)
	}
}

func TestSetInitialSourcesRequiresTheSourceMarker(t *testing.T) {
	if _, err := setInitialSources("server:\n  port: 49179\n", []string{"/photos"}); err == nil {
		t.Fatal("missing marker was accepted")
	}
}

func testCLIRuntime(t *testing.T) cliRuntime {
	t.Helper()
	dir := t.TempDir()
	return cliRuntime{
		out:        &bytes.Buffer{},
		err:        &bytes.Buffer{},
		env:        map[string]string{"HOME": dir},
		workingDir: dir,
		homeDir:    dir,
		galleryDir: dir,
		build:      buildMetadata{Version: "1.20.0", Commit: "test", Created: "2026-01-01T00:00:00Z", CreatedBy: "go"},
		plugins:    plugins.NewExtensionRegistry(),
		serve:      func(serverLaunch) error { return nil },
	}
}

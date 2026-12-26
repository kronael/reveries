package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
	for _, command := range []string{
		"index", "extract", "database", "server", "storage", "export",
		"run", "plugin",
	} {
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

func TestCLIParsesAliasesAndOptions(t *testing.T) {
	invocation, err := parseCLI([]string{
		"serve", "-c", "gallery.yml", "--port", "4567", "--no-open-browser",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(invocation.path, " "); got != "server" {
		t.Fatalf("path = %q", got)
	}
	if invocation.values["config"] != "gallery.yml" {
		t.Errorf("config = %v", invocation.values["config"])
	}
	if invocation.values["port"] != float64(4567) {
		t.Errorf("port = %v", invocation.values["port"])
	}
	if invocation.values["openBrowser"] != false {
		t.Errorf("openBrowser = %v", invocation.values["openBrowser"])
	}
}

func TestCLIParsesGlobalOptionBeforeCommand(t *testing.T) {
	invocation, err := parseCLI([]string{
		"--log-level", "debug", "server", "--config", "gallery.yml",
	})
	if err != nil {
		t.Fatal(err)
	}
	if invocation.values["logLevel"] != "debug" {
		t.Fatalf("log level = %v", invocation.values["logLevel"])
	}
}

func TestCLIRejectsInvalidNumbersAndChoices(t *testing.T) {
	for _, args := range [][]string{
		{"server", "--port", "not-a-port"},
		{"server", "--port", "NaN"},
		{"server", "--port", "Inf"},
		{"--log-level", "verbose", "server"},
	} {
		if _, err := parseCLI(args); err == nil {
			t.Errorf("%v succeeded", args)
		}
	}
}

func TestCLIEnvironmentUsesTypedValuesAndArgumentsWin(t *testing.T) {
	invocation, err := parseCLIEnv([]string{
		"index", "create", "--exclude", "arg.tmp",
	}, map[string]string{
		"REVERIES_LOG_JSON_FORMAT": "true",
		"REVERIES_EXCLUDE":         "one.tmp,two.tmp",
		"REVERIES_CHECKSUM":        "false",
	})
	if err != nil {
		t.Fatal(err)
	}
	if invocation.values["logJsonFormat"] != true || invocation.values["checksum"] != false {
		t.Fatalf("values = %+v", invocation.values)
	}
	if got := stringValues(invocation.values["exclude"]); !reflect.DeepEqual(
		got, []string{"one.tmp", "two.tmp", "arg.tmp"},
	) {
		t.Fatalf("exclude = %v", got)
	}
}

func TestCLIFullVersionReportsAllBuildMetadata(t *testing.T) {
	runtime := testCLIRuntime(t)
	var output bytes.Buffer
	runtime.out = &output
	runtime.build = buildMetadata{
		Version: "1.20.0", Commit: "abc123", CreatedBy: "go1.27.2", Created: "2026-10-11T00:00:00Z",
	}
	if err := runCLI(context.Background(), []string{"--full-version"}, runtime); err != nil {
		t.Fatal(err)
	}
	want := "Build version: 1.20.0 (commit abc123) created by go1.27.2 at 2026-10-11T00:00:00Z\n"
	if output.String() != want {
		t.Fatalf("full version = %q", output.String())
	}
}

func TestCLIRunInitWritesSourcesAndRefusesOverwrite(t *testing.T) {
	runtime := testCLIRuntime(t)
	template := "baseDir: '~'\nsources:\n  - dir: '~/Pictures'\nstorage:\n  dir: cache\n"
	if err := os.WriteFile(
		filepath.Join(runtime.galleryDir, "reveries.config-example.yml"),
		[]byte(template),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(t.TempDir(), "gallery.yml")
	args := []string{
		"run", "init", "--config", configFile,
		"--source", "/photos/one", "--source", "/photos/user's",
	}
	if err := runCLI(context.Background(), args, runtime); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "sources:\n  - dir: '/photos/one'\n  - dir: '/photos/user''s'"
	if !strings.Contains(string(data), want) {
		t.Fatalf("configuration =\n%s", data)
	}
	if err := runCLI(context.Background(), args, runtime); err == nil ||
		!strings.Contains(err.Error(), "--force") {
		t.Fatalf("overwrite error = %v", err)
	}
}

func TestCLIRunInitForceAtomicallyReplacesConfig(t *testing.T) {
	runtime := testCLIRuntime(t)
	template := "sources:\n  - dir: old\ndatabase:\n  file: database.db\n"
	if err := os.WriteFile(
		filepath.Join(runtime.galleryDir, "reveries.config-example.yml"),
		[]byte(template),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(t.TempDir(), "gallery.yml")
	if err := os.WriteFile(configFile, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{
		"run", "init", "-c", configFile, "-s", "/new", "--force",
	}, runtime); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "old") || !strings.Contains(string(data), "/new") {
		t.Fatalf("configuration = %q", data)
	}
}

func TestCLIServerAliasesUseNamedAndDiscoveredConfig(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := os.WriteFile(configFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var served []serverLaunch
	runtime.serve = func(launch serverLaunch) error {
		served = append(served, launch)
		return nil
	}
	for _, args := range [][]string{
		{"server", "-c", configFile},
		{"serve", "-c", configFile},
		{"run", "server", "-c", configFile},
		{"server"},
	} {
		if err := runCLI(context.Background(), args, runtime); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if len(served) != 4 || served[3].ConfigFile != configFile {
		t.Fatalf("served = %v", served)
	}
	for index, launch := range served {
		if !launch.Sources.Import || !launch.Sources.Watch {
			t.Fatalf("server alias %d source lifecycle = %+v", index, launch.Sources)
		}
	}
}

func TestCLIServerOptionsReachPreparedLaunch(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := os.WriteFile(configFile, []byte("server: {host: 0.0.0.0, port: 3000}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(t.TempDir(), "gallery.log")
	var launch serverLaunch
	runtime.serve = func(value serverLaunch) error {
		launch = value
		return nil
	}
	err := runCLI(context.Background(), []string{
		"--log-level", "silent", "--log-file", logFile,
		"server", "--config", configFile, "--host", "127.0.0.1",
		"--port", "4321", "--prefix", "/gallery", "--no-open-browser",
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if launch.Config == nil || launch.Config.Server.Host != "127.0.0.1" ||
		launch.Config.Server.Port == nil || *launch.Config.Server.Port != 4321 ||
		launch.Config.Server.Prefix != "/gallery" ||
		launch.Config.Server.OpenBrowser == nil || *launch.Config.Server.OpenBrowser {
		t.Fatalf("prepared server = %+v", launch.Config)
	}
	if len(launch.Config.Logger) != 2 || launch.Config.Logger[0].Level != "silent" ||
		launch.Config.Logger[1].File != logFile {
		t.Fatalf("prepared logger = %+v", launch.Config.Logger)
	}
}

func TestCLIServerPrintsConfiguredPortWithoutStarting(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := os.WriteFile(configFile, []byte("server: {port: 4321}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	runtime.out = &out
	runtime.serve = func(serverLaunch) error {
		t.Fatal("server started")
		return nil
	}
	if err := runCLI(context.Background(), []string{"serve", "--print-port"}, runtime); err != nil {
		t.Fatal(err)
	}
	if out.String() != "4321\n" {
		t.Fatalf("port = %q, want 4321", out.String())
	}
}

func TestCLIServeAcceptsAnOfflineSourceWithOnlyAnIndex(t *testing.T) {
	runtime := testCLIRuntime(t)
	index := filepath.Join(runtime.workingDir, "photos.idx")
	if err := os.WriteFile(index, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	configFile := writeConfig(t, "sources: [{offline: true, index: "+index+"}]\n")
	started := false
	runtime.serve = func(serverLaunch) error {
		started = true
		_, err := readGalleryConfig(configFile, nil)
		return err
	}
	if err := runCLI(context.Background(), []string{"serve", "--config", configFile}, runtime); err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Fatal("server did not start")
	}
}

func TestCLIServerFlagsOverrideConfiguredSourceLifecycle(t *testing.T) {
	tests := []struct {
		name   string
		server string
		args   []string
		want   bool
	}{
		{"configured false holds", "{importSources: false, watchSources: false}", nil, false},
		{
			"flags override configured false", "{importSources: false, watchSources: false}",
			[]string{"--import-sources", "--watch-sources"}, true,
		},
		{"unset defaults to true", "{}", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := testCLIRuntime(t)
			configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
			config := "server: " + tt.server + "\nextractor: {apiServer: {url: ''}}\n"
			if err := os.WriteFile(configFile, []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
			var launch serverLaunch
			runtime.serve = func(value serverLaunch) error {
				launch = value
				return nil
			}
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
	err := runCLI(ctx, []string{"index", "update", "--index", "missing.idx"}, runtime)
	var exitErr *cliExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 130 {
		t.Fatalf("cancel error = %v", err)
	}
}

func TestServerLoggingOptionsChangeRealLogSinks(t *testing.T) {
	var console bytes.Buffer
	logFile := filepath.Join(t.TempDir(), "logs", "reveries.ndjson")
	gallery := newGallery(t, "")
	closer, err := configureServerLogger(gallery, []loggerConfig{
		{Type: "console", Level: "info", Format: "json"},
		{Type: "file", Level: "debug", File: logFile},
	}, &console)
	if err != nil {
		t.Fatal(err)
	}
	gallery.logf("serving on %s", "127.0.0.1")
	if closer == nil {
		t.Fatal("file logger did not return a closer")
	}
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"console": console.Bytes(),
		"file":    mustReadFile(t, logFile),
	} {
		var line map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(data), &line); err != nil {
			t.Fatalf("%s log %q: %v", name, data, err)
		}
		if line["level"] != "info" || !strings.Contains(line["message"].(string), "serving on 127.0.0.1") {
			t.Fatalf("%s log = %v", name, line)
		}
	}

	console.Reset()
	if _, err := configureServerLogger(gallery, []loggerConfig{{Type: "console", Level: "silent"}}, &console); err != nil {
		t.Fatal(err)
	}
	gallery.logf("hidden")
	gallery.errorf("hidden")
	if console.Len() != 0 {
		t.Fatalf("silent log = %q", console.String())
	}
}

func mustReadFile(t *testing.T, filename string) []byte {
	t.Helper()
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCLIRejectsUnknownAndMissingValues(t *testing.T) {
	for _, args := range [][]string{
		{"missing"},
		{"server", "--missing"},
		{"server", "--config"},
		{"run", "init", "--source"},
	} {
		if _, err := parseCLI(args); err == nil {
			t.Errorf("%v succeeded", args)
		}
	}
}

func testCLIRuntime(t *testing.T) cliRuntime {
	t.Helper()
	workingDir := t.TempDir()
	galleryDir := t.TempDir()
	return cliRuntime{
		out:        &bytes.Buffer{},
		err:        &bytes.Buffer{},
		env:        map[string]string{"HOME": t.TempDir()},
		workingDir: workingDir,
		homeDir:    t.TempDir(),
		galleryDir: galleryDir,
		build:      buildMetadata{Version: "test", Commit: "test", Created: "test", CreatedBy: "test"},
		plugins:    plugins.NewExtensionRegistry(),
		serve: func(serverLaunch) error {
			t.Fatal("unexpected server start")
			return nil
		},
	}
}

func TestCLIServerUserAndRuleFlagsReachThePreparedLaunch(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := os.WriteFile(configFile, []byte("extractor: {apiServer: {url: ''}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var launch serverLaunch
	runtime.serve = func(value serverLaunch) error {
		launch = value
		return nil
	}
	err := runCLI(context.Background(), []string{
		"server", "--config", configFile,
		"--user", "owner:secret", "--ip-whitelist-rule", "allow:localhost",
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	auth := launch.Config.Server.Auth
	if auth == nil || len(auth.Users) != 1 || auth.Users[0].Username != "owner" ||
		auth.Users[0].Password != "secret" || len(auth.Rules) != 1 ||
		auth.Rules[0].Type != "allow" || auth.Rules[0].Value != "localhost" {
		t.Fatalf("prepared auth = %+v", auth)
	}
}

// A console logger at warn or error receives failures and no info lines.
func TestWarnConsoleStillShowsFailures(t *testing.T) {
	gallery := stateTestGallery(t, nil)
	var console bytes.Buffer
	if _, err := configureServerLogger(
		gallery, []loggerConfig{{Type: "console", Level: "warn"}}, &console,
	); err != nil {
		t.Fatal(err)
	}
	gallery.logf("serving %d entries", 1)
	if err := os.Remove(gallery.DatabaseFile); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := gallery.watch(ctx)
	cancel()
	<-done
	if !strings.Contains(console.String(), "Database reload failed") {
		t.Fatalf("warn-level console log = %q", console.String())
	}
	if strings.Contains(console.String(), "serving") {
		t.Fatalf("warn-level console log has an info line: %q", console.String())
	}
}

func TestJSONFailureLinesCarryTheErrorLevel(t *testing.T) {
	gallery := newGallery(t, "")
	var console bytes.Buffer
	if _, err := configureServerLogger(
		gallery, []loggerConfig{{Type: "console", Level: "info", Format: "json"}}, &console,
	); err != nil {
		t.Fatal(err)
	}
	gallery.errorf("Failed to serve: %s", "boom")
	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(console.Bytes()), &line); err != nil {
		t.Fatalf("log %q: %v", console.Bytes(), err)
	}
	if line["level"] != "error" || !strings.Contains(line["message"].(string), "Failed to serve: boom") {
		t.Fatalf("log = %v", line)
	}
}

// The environment fills only options the command line left unset.
func TestGlobalOptionBeforeTheCommandBeatsItsEnvironment(t *testing.T) {
	invocation, err := parseCLIEnv(
		[]string{"--log-file", "cli.log", "--log-level", "debug", "server"},
		map[string]string{"REVERIES_LOG_FILE": "env.log", "REVERIES_LOG_LEVEL": "info"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := invocation.values["logFile"]; got != "cli.log" {
		t.Errorf("logFile = %v, want cli.log", got)
	}
	if got := invocation.values["logLevel"]; got != "debug" {
		t.Errorf("logLevel = %v, want debug", got)
	}
}

func TestSubcommandHelpListsItsOptions(t *testing.T) {
	var out bytes.Buffer
	if err := writeCLIHelp(&out, []string{"server"}); err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{
		"--port, -p", "--watch-sources", "--config, -c", "Listening TCP port",
	} {
		if !strings.Contains(out.String(), option) {
			t.Errorf("server help does not list %s:\n%s", option, out.String())
		}
	}
}

func TestSubcommandHelpListsNestedOptionsAndSubcommands(t *testing.T) {
	var out bytes.Buffer
	if err := writeCLIHelp(&out, []string{"index", "journal", "apply"}); err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{"--keep", "--index", "--journal"} {
		if !strings.Contains(out.String(), option) {
			t.Errorf("apply help does not list %s:\n%s", option, out.String())
		}
	}
	out.Reset()
	if err := writeCLIHelp(&out, []string{"storage"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "purge") {
		t.Errorf("storage help does not list its subcommand:\n%s", out.String())
	}
}

func TestCommandWithoutSubcommandListsTheSubcommands(t *testing.T) {
	for command, subcommands := range map[string][]string{
		"storage": {"purge"},
		"run":     {"init", "server", "import"},
	} {
		err := runCLI(context.Background(), []string{command}, testCLIRuntime(t))
		if err == nil {
			t.Fatalf("%s without a subcommand succeeded", command)
		}
		for _, subcommand := range subcommands {
			if !strings.Contains(err.Error(), subcommand) {
				t.Errorf("%s error does not list %s: %v", command, subcommand, err)
			}
		}
	}
}

func TestCLIRemoteConsoleTokenFlagReachesTheServerConfig(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	if err := os.WriteFile(configFile, []byte("server: {port: 3000}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var launch serverLaunch
	runtime.serve = func(value serverLaunch) error {
		launch = value
		return nil
	}
	err := runCLI(context.Background(), []string{
		"server", "--config", configFile, "--remote-console-token", "t",
	}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	if launch.Config == nil || launch.Config.Server.RemoteConsoleToken != "t" {
		t.Fatalf("prepared server = %+v", launch.Config)
	}
}

func TestSetInitialSourcesRequiresTheSourceMarker(t *testing.T) {
	_, err := setInitialSources("baseDir: '~'\n", []string{"/photos"})
	if err == nil || err.Error() != "source marker is absent from configuration template" {
		t.Fatalf("error = %v", err)
	}
}

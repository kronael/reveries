package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIRefusesAMissingOrUnreadableNamedConfiguration(t *testing.T) {
	// Another file waits in the working directory: the named one is never
	// replaced by it.
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), "sources: []\n")
	directory := filepath.Join(runtime.workingDir, "directory.yml")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	unreadable := filepath.Join(runtime.workingDir, "unreadable.yml")
	if err := os.WriteFile(unreadable, []byte("sources: []\n"), 0); err != nil {
		t.Fatal(err)
	}
	runtime.serve = func(serverLaunch) error { t.Error("the server started"); return nil }
	missing := filepath.Join(runtime.workingDir, "missing.yml")
	for _, file := range []string{missing, directory, unreadable} {
		for _, args := range [][]string{{"serve", "--config", file}, {"serve"}} {
			runtime.env["REVERIES_CONFIG"] = file
			err := runCLI(context.Background(), args, runtime)
			if err == nil || !strings.Contains(err.Error(), "cannot read configuration "+file) {
				t.Errorf("%v: %v", args, err)
			}
		}
	}
}

func TestCLIServeWithoutAConfigurationSaysSo(t *testing.T) {
	err := runCLI(context.Background(), []string{"serve"}, testCLIRuntime(t))
	if err == nil || !strings.Contains(err.Error(), "No configuration could be found") {
		t.Fatalf("error = %v", err)
	}
}

func TestCLISearchesTheConfigurationDirectoryFirst(t *testing.T) {
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), "server: {port: 1}\n")
	configDir := filepath.Join(runtime.workingDir, "config")
	writeContractFile(t, filepath.Join(configDir, "reveries.config.yml"), "server: {port: 2}\n")
	runtime.env["REVERIES_CONFIG_DIR"] = configDir
	var port float64
	runtime.serve = func(launch serverLaunch) error {
		port = *launch.Config.Server.Port
		return nil
	}
	if err := runCLI(context.Background(), []string{"serve"}, runtime); err != nil || port != 2 {
		t.Fatalf("port = %v, error = %v", port, err)
	}
}

func TestCLIRunInitWritesTheFileOfREVERIESCONFIG(t *testing.T) {
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config-example.yml"), "sources:\n")
	named := filepath.Join(runtime.workingDir, "named.yml")
	runtime.env["REVERIES_CONFIG"] = named
	if err := runCLI(context.Background(), []string{"run", "init", "--source", "/photos"}, runtime); err != nil {
		t.Fatal(err)
	}
	if data := mustReadFile(t, named); !strings.Contains(string(data), "/photos") {
		t.Fatalf("config = %s", data)
	}
}

func TestCLIRefusesAValueOfTheWrongType(t *testing.T) {
	tests := map[string]string{
		"server":               "server:\n  - auth: {usersFile: ./users.yml}\n",
		"storage":              "storage: text\n",
		"database":             "database: []\n",
		"events":               "events: 5\n",
		"extractor":            "extractor: true\n",
		"extractor.stream":     "extractor: {stream: text}\n",
		"extractor.geoReverse": "extractor: {geoReverse: []}\n",
		"extractor.apiServer":  "extractor: {apiServer: text}\n",
		"pluginManager":        "pluginManager: text\n",
		"baseDir":              "baseDir: 5\n",
		"configDir":            "configDir: [a]\n",
		"cacheDir":             "cacheDir: false\n",
	}
	for key, body := range tests {
		t.Run(key, func(t *testing.T) {
			runtime := testCLIRuntime(t)
			writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), body)
			runtime.serve = func(serverLaunch) error { t.Error("the server started"); return nil }
			err := runCLI(context.Background(), []string{"serve"}, runtime)
			path := "at '/" + strings.ReplaceAll(key, ".", "/") + "': got "
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestCLIReadsAJSONFileAsJSON(t *testing.T) {
	runtime := testCLIRuntime(t)
	file := filepath.Join(runtime.workingDir, "reveries.config.json")
	var title string
	runtime.serve = func(launch serverLaunch) error {
		title = launch.Config.Webapp.Title
		return nil
	}
	writeContractFile(t, file, `{"webapp":{"title":"a\/b \ud83d\ude00"}}`)
	if err := runCLI(context.Background(), []string{"serve"}, runtime); err != nil || title != "a/b 😀" {
		t.Fatalf("title = %q, error = %v", title, err)
	}
	for _, body := range []string{
		`{"sources":[],}`, "sources: []\n", `{} x`,
		`{"sources":[],"sources":[]}`, `{"sources":[{"dir":".","dir":"."}]}`,
	} {
		writeContractFile(t, file, body)
		if err := runCLI(context.Background(), []string{"serve"}, runtime); err == nil {
			t.Errorf("%q was accepted", body)
		}
	}
}

func TestCLIParseErrorDoesNotPrintAPassword(t *testing.T) {
	for password, advice := range map[string]string{
		" *s3cret": "in quotes", " !!int s3cret": "in quotes", "s3cret": "a space after",
	} {
		runtime := testCLIRuntime(t)
		writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"),
			"server:\n  auth:\n    google: {clientId: a, clientSecret:"+password+"}\n")
		err := runCLI(context.Background(), []string{"serve"}, runtime)
		if err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), advice) {
			t.Errorf("%q: error = %v", password, err)
		}
	}
}

func TestCLIResolvesPathsBesideTheConfigurationFile(t *testing.T) {
	runtime := testCLIRuntime(t)
	directory := t.TempDir()
	file := filepath.Join(directory, "reveries.config.yml")
	writeContractFile(t, file, "sources:\n  - dir: .\n    excludeFromFile: ./private.txt\n"+
		"cacheDir: .\ndatabase: {file: ./database.db}\n")
	var config *galleryConfig
	runtime.serve = func(launch serverLaunch) error { config = launch.Config; return nil }
	if err := runCLI(context.Background(), []string{"serve", "--config", file}, runtime); err != nil {
		t.Fatal(err)
	}
	for got, want := range map[string]string{
		config.Sources[0].Dir:             directory,
		config.Sources[0].ExcludeFromFile: filepath.Join(directory, "private.txt"),
		config.Storage.Dir:                filepath.Join(directory, "storage"),
		config.Database.File:              filepath.Join(directory, "database.db"),
	} {
		if got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
	}
}

func TestCLIRefusesAnUnknownPlaceholder(t *testing.T) {
	tests := map[string]string{
		"storage.dir":                   "storage: {dir: '{HOME}/storage'}\n",
		"database.file":                 "configDir: '{cacheDir}/config'\n",
		"events.file":                   "events: {file: '{ configDir}/events.db'}\n",
		"extractor.geoReverse.geonames": "extractor: {geoReverse: {geonames: '{nope}'}}\n",
		"server.auth.usersFile":         "server: {auth: {usersFile: '{storage.dir}/users.yml'}}\n",
		"sources[0].index":              "sources: [{dir: ., index: '{HOME}/photos.idx'}]\n",
		"sources[0].excludeFromFile":    "sources: [{dir: ., excludeFromFile: '{dir}/private'}]\n",
	}
	for key, body := range tests {
		t.Run(key, func(t *testing.T) {
			runtime := testCLIRuntime(t)
			writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), body)
			err := runCLI(context.Background(), []string{"serve"}, runtime)
			if err == nil || !strings.HasPrefix(err.Error(), key+" ") ||
				!strings.Contains(err.Error(), "a path may not contain {") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestCLIKeepsBracesInAPhotoFolderName(t *testing.T) {
	runtime := testCLIRuntime(t)
	photos := filepath.Join(runtime.workingDir, "{2019}")
	writeContractFile(t, filepath.Join(photos, "note.txt"), "")
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"),
		"sources: ['"+photos+"']\n")
	var index string
	runtime.serve = func(launch serverLaunch) error { index = launch.Config.Sources[0].Index; return nil }
	err := runCLI(context.Background(), []string{"serve"}, runtime)
	if err != nil || filepath.Base(index) != "{2019}.idx" {
		t.Fatalf("index = %q, error = %v", index, err)
	}
}

func TestCLIVariablesComeBeforeTheFile(t *testing.T) {
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"),
		"configDir: /from/file\ncacheDir: /from/file\n")
	runtime.env["REVERIES_CONFIG_DIR"] = "/from/env"
	runtime.env["REVERIES_CACHE_DIR"] = "/from/env"
	var config *galleryConfig
	runtime.serve = func(launch serverLaunch) error { config = launch.Config; return nil }
	if err := runCLI(context.Background(), []string{"serve"}, runtime); err != nil {
		t.Fatal(err)
	}
	if config.Database.File != "/from/env/database.db" || config.Storage.Dir != "/from/env/storage" {
		t.Fatalf("database = %s, storage = %s", config.Database.File, config.Storage.Dir)
	}
}

func TestCLIRefusesAnExtraArgument(t *testing.T) {
	for _, args := range [][]string{
		{"serve", "x"}, {"serve", "--import-sources", "false"}, {"run", "server", "--", "--host"},
		{"run", "import", "x"}, {"run", "init", "--source", "/photos", "/more"},
		{"storage", "purge", "x", "--dry-run"}, {"export", "meta", "-", "--dry-run"},
		{"plugin", "list", "x"},
	} {
		err := runCLI(context.Background(), args, testCLIRuntime(t))
		if err == nil || !strings.HasPrefix(err.Error(), "unexpected argument ") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestCLIRefusesAVariableThatNothingReads(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"REVERIES_USER", []string{"serve"}},
		{"REVERIES_IP_WHITELIST_RULE", []string{"run", "server"}},
		{"REVERIES_DRY_RUN", []string{"storage", "purge"}},
		{"REVERIES_DRY_RUN", []string{"export", "meta"}},
		{"REVERIES_STORAGE", []string{"run", "import"}},
		{"REVERIES_DATABASE", []string{"serve"}},
		{"REVERIES_EVENTS", []string{"serve"}},
		{"REVERIES_PREFIX", []string{"serve"}},
		{"REVERIES_IMPORT_SOURCES", []string{"serve"}},
		{"REVERIES_WATCH_SOURCES", []string{"serve"}},
		{"REVERIES_API_SERVER", []string{"serve"}},
		{"REVERIES_LOG_LEVEL", []string{"serve"}},
		{"REVERIES_AUTO_CONFIG", []string{"plugin", "list"}},
		{"REVERIES_SOURCE", []string{"run", "init"}},
		{"REVERIES_SKIP", []string{"run", "import"}},
		{"REVERIES_BASE_DIR", []string{"serve"}},
		{"REVERIES_CONFIG_PREFIX", []string{"serve"}},
		{"REVERIES_MISSPELLED", []string{"serve"}},
	}
	for _, test := range tests {
		runtime := testCLIRuntime(t)
		writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), "sources: []\n")
		runtime.env[test.name] = "1"
		err := runCLI(context.Background(), test.args, runtime)
		if err == nil || !strings.Contains(err.Error(), test.name+" is not read") ||
			!strings.Contains(err.Error(), "configuration file") {
			t.Errorf("%s %v: %v", test.name, test.args, err)
		}
	}
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), "sources: []\n")
	for _, name := range []string{"REVERIES_DATA", "REVERIES_IMAGE", "REVERIES_UID", "REVERIES_TOKEN"} {
		runtime.env[name] = "1"
	}
	runtime.serve = func(serverLaunch) error { return nil }
	if err := runCLI(context.Background(), []string{"serve"}, runtime); err != nil {
		t.Errorf("a variable of another program: %v", err)
	}
}

func TestCLIRefusesAnUnclearFile(t *testing.T) {
	tests := map[string]string{
		"sources: /photos\n":                    "at '/sources': got string, want array",
		"sources: {dir: /photos}\n":             "at '/sources': got object, want array",
		"server: {auth: }\n":                    "server.auth is empty",
		"server: {auth: {}}\n":                  "server.auth is empty",
		"server:\n  auth: null\n":               "server.auth is empty",
		"sources: []\n---\nserver: {}\n":        "second document",
		"sources: []\n---\n":                    "second document",
		"sources: []\n---\n: [\n":               "parse configuration",
		"sources: []\n---\npassword: *s3cret\n": "in quotes",
	}
	for body, want := range tests {
		runtime := testCLIRuntime(t)
		writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), body)
		runtime.serve = func(serverLaunch) error { t.Errorf("%q: the server started", body); return nil }
		err := runCLI(context.Background(), []string{"serve"}, runtime)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%q: %v", body, err)
		}
	}
}

func TestCLIRefusesAPortOrPrefixFromAFlagOrVariable(t *testing.T) {
	tests := []struct {
		args []string
		port string
		want string
	}{
		{args: []string{"--port", "99999"}, want: `--port "99999" is not a port`},
		{args: []string{"--port=-1"}, want: `--port "-1" is not a port`},
		{args: []string{"--port", "0x1388"}, want: `--port "0x1388" is not a port`},
		{args: []string{"--port", ""}, want: `--port "" is not a port`},
		{port: "65536", want: `REVERIES_PORT "65536" is not a port`},
		{args: []string{"--prefix", "/a/../b"}, want: "--prefix"},
	}
	for _, test := range tests {
		runtime := testCLIRuntime(t)
		writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), "sources: []\n")
		runtime.env["REVERIES_PORT"] = test.port
		err := runCLI(context.Background(), append([]string{"serve"}, test.args...), runtime)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%v %q: %v", test.args, test.port, err)
		}
	}
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), "sources: []\n")
	var port float64
	runtime.serve = func(launch serverLaunch) error { port = *launch.Config.Server.Port; return nil }
	if err := runCLI(context.Background(), []string{"serve", "--port", "010"}, runtime); err != nil || port != 10 {
		t.Fatalf("port = %v, error = %v", port, err)
	}
}

func TestCLIRefusesTwoSourcesWithAnEmptyIndex(t *testing.T) {
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"),
		"sources:\n  - {dir: ., index: ''}\n  - {dir: ., index: ''}\n")
	err := runCLI(context.Background(), []string{"serve"}, runtime)
	if err == nil || !strings.Contains(err.Error(), "sources[1].index") {
		t.Fatalf("error = %v", err)
	}
}

func TestCLINamesImportForAnOldCommand(t *testing.T) {
	for _, args := range [][]string{{"index"}, {"extract"}, {"database", "remove"}} {
		err := runCLI(context.Background(), args, testCLIRuntime(t))
		if err == nil || !strings.Contains(err.Error(), "reveries run import") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// The example file leaves sources empty, and a commented block leaves a section.
func TestCLIStartsWithEmptySections(t *testing.T) {
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"),
		"sources:\nserver:\nextractor: {apiServer: }\npluginManager: {plugins: }\nlogger:\n")
	if err := runCLI(context.Background(), []string{"serve"}, runtime); err != nil {
		t.Fatal(err)
	}
}

func TestCLIConfigFlagComesBeforeTheVariable(t *testing.T) {
	runtime := testCLIRuntime(t)
	flagged := filepath.Join(runtime.workingDir, "flagged.yml")
	named := filepath.Join(runtime.workingDir, "named.yml")
	writeContractFile(t, flagged, "server: {port: 1}\n")
	writeContractFile(t, named, "server: {port: 2}\n")
	runtime.env["REVERIES_CONFIG"] = named
	var port float64
	runtime.serve = func(launch serverLaunch) error { port = *launch.Config.Server.Port; return nil }
	if err := runCLI(context.Background(), []string{"serve", "--config", flagged}, runtime); err != nil || port != 1 {
		t.Fatalf("port = %v, error = %v", port, err)
	}
}

func TestCLIDefaultsAreDownloadsAndAConsoleLog(t *testing.T) {
	runtime := testCLIRuntime(t)
	writeContractFile(t, filepath.Join(runtime.workingDir, "reveries.config.yml"), "sources: [.]\n")
	var config *galleryConfig
	runtime.serve = func(launch serverLaunch) error { config = launch.Config; return nil }
	if err := runCLI(context.Background(), []string{"serve"}, runtime); err != nil {
		t.Fatal(err)
	}
	if !config.Sources[0].Downloadable {
		t.Error("a source without downloadable serves no originals")
	}
	var console bytes.Buffer
	gallery := newGallery(t, "")
	configureServerLogger(gallery, config.Logger, &console)
	gallery.logf("started")
	if !strings.Contains(console.String(), "started") {
		t.Errorf("console log = %q", console.String())
	}
}

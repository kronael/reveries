package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEnvNameUpperCasesAndSeparates(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{key: "baseDir", want: "REVERIES_BASE_DIR"},
		{key: "configDir", want: "REVERIES_CONFIG_DIR"},
		{key: "configPrefix", want: "REVERIES_CONFIG_PREFIX"},
		{key: "cacheDir", want: "REVERIES_CACHE_DIR"},
		{key: "plain", want: "REVERIES_PLAIN"},
		{key: "camelCaseWithManyWords", want: "REVERIES_CAMEL_CASE_WITH_MANY_WORDS"},
		{key: "aB", want: "REVERIES_A_B"},
		// Every character that is not a letter or underscore becomes one.
		{key: "a2b", want: "REVERIES_A_B"},
		{key: "dashed-key", want: "REVERIES_DASHED_KEY"},
		{key: "dotted.key", want: "REVERIES_DOTTED_KEY"},
		{key: "with space", want: "REVERIES_WITH_SPACE"},
		{key: "", want: "REVERIES_"},
		// An upper case key gains an underscore before every letter.
		{key: "ALLCAPS", want: "REVERIES__A_L_L_C_A_P_S"},
	}

	for _, test := range tests {
		if got := EnvName(test.key); got != test.want {
			t.Errorf("EnvName(%q) = %q, want %q", test.key, got, test.want)
		}
	}
}

func TestResolveEnvReportsOnlyNonEmptyVariables(t *testing.T) {
	env := map[string]string{
		"REVERIES_BASE_DIR":      "/srv",
		"REVERIES_CONFIG_PREFIX": "",
	}

	name, found := ResolveEnv(env, "baseDir")
	if !found || name != "REVERIES_BASE_DIR" {
		t.Errorf("baseDir = %q/%v", name, found)
	}
	if _, found := ResolveEnv(env, "configPrefix"); found {
		t.Error("an empty variable was reported as set")
	}
	if _, found := ResolveEnv(env, "missing"); found {
		t.Error("an absent variable was reported as set")
	}
}

func TestEnvDefaultTreatsAnEmptyVariableAsUnset(t *testing.T) {
	env := map[string]string{"REVERIES_PLAIN": ""}
	if got := EnvDefault(env, "plain", "fallback"); got != "fallback" {
		t.Errorf("EnvDefault = %q, want the default", got)
	}
	env["REVERIES_PLAIN"] = "set"
	if got := EnvDefault(env, "plain", "fallback"); got != "set" {
		t.Errorf("EnvDefault = %q, want the variable", got)
	}
}

func TestResolveAllExpandsConfigurationValues(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester", "REVERIES_CACHE_DIR": "/var/cache"}

	tests := []struct {
		label  string
		object map[string]any
		keys   []string
		config map[string]any
		want   map[string]any
	}{
		{
			label:  "a home reference",
			object: map[string]any{"dir": "~/photos"},
			keys:   []string{"dir"},
			want:   map[string]any{"dir": "/home/tester/photos"},
		},
		{
			label:  "a relative path keeps its separator",
			object: map[string]any{"dir": "./photos"},
			keys:   []string{"dir"},
			want:   map[string]any{"dir": "/base/photos"},
		},
		{
			label:  "a bare dot resolves to the base directory",
			object: map[string]any{"dir": "."},
			keys:   []string{"dir"},
			want:   map[string]any{"dir": "/base"},
		},
		{
			label:  "a variable reference",
			object: map[string]any{"baseDir": "/root", "configDir": "{baseDir}/.config"},
			keys:   []string{"configDir"},
			want:   map[string]any{"baseDir": "/root", "configDir": "/root/.config"},
		},
		{
			label:  "an unknown variable renders undefined",
			object: map[string]any{"dir": "{missing}/x"},
			keys:   []string{"dir"},
			want:   map[string]any{"dir": "undefined/x"},
		},
		{
			label:  "a basename function",
			object: map[string]any{"dir": "/photos/holiday", "index": "{basename(dir)}.idx"},
			keys:   []string{"index"},
			want:   map[string]any{"dir": "/photos/holiday", "index": "holiday.idx"},
		},
		{
			label:  "an unknown function renders nothing",
			object: map[string]any{"dir": "/photos/holiday", "index": "{dirname(dir)}.idx"},
			keys:   []string{"index"},
			want:   map[string]any{"dir": "/photos/holiday", "index": ".idx"},
		},
		{
			// dataDir has no environment override, unlike cacheDir.
			label:  "a value from the outer config",
			object: map[string]any{"file": "{dataDir}/db"},
			keys:   []string{"file"},
			config: map[string]any{"dataDir": "/from-config"},
			want:   map[string]any{"file": "/from-config/db"},
		},
		{
			label:  "an environment variable wins over the outer config",
			object: map[string]any{"file": "{cacheDir}/db"},
			keys:   []string{"file"},
			config: map[string]any{"cacheDir": "/from-config"},
			want:   map[string]any{"file": "/var/cache/db"},
		},
		{
			label:  "a non string value is left alone",
			object: map[string]any{"count": float64(5)},
			keys:   []string{"count"},
			want:   map[string]any{"count": float64(5)},
		},
		{
			label:  "a missing key is ignored",
			object: map[string]any{},
			keys:   []string{"missing"},
			want:   map[string]any{},
		},
	}

	for _, test := range tests {
		config := test.config
		if config == nil {
			config = map[string]any{}
		}
		ResolveAll(test.object, test.keys, config, "/base", env)
		if !reflect.DeepEqual(test.object, test.want) {
			t.Errorf("%s: object = %v, want %v", test.label, test.object, test.want)
		}
	}
}

func TestResolveAllPrefersTheEnvironment(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester", "REVERIES_CACHE_DIR": "/var/cache"}
	object := map[string]any{"cacheDir": "/ignored"}

	ResolveAll(object, []string{"cacheDir"}, map[string]any{}, "/base", env)

	// The environment wins, so the configured value is left untouched.
	if object["cacheDir"] != "/ignored" {
		t.Errorf("cacheDir = %v, want the configured value untouched", object["cacheDir"])
	}
}

func TestResolveConfigExpandsSourcesAndPaths(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester"}
	config := map[string]any{
		"baseDir":      "~",
		"configDir":    "{baseDir}/.config/reveries",
		"configPrefix": "",
		"cacheDir":     "{baseDir}/.cache/reveries",
		"sources": []any{
			map[string]any{
				"dir":   "~/Pictures",
				"index": "{configDir}/{configPrefix}{basename(dir)}.idx",
			},
		},
		"storage":  map[string]any{"dir": "{cacheDir}/storage"},
		"database": map[string]any{"file": "{configDir}/{configPrefix}database.db"},
	}

	ResolveConfig(config, "/srv/gallery", env)

	if config["baseDir"] != "/home/tester" {
		t.Errorf("baseDir = %v", config["baseDir"])
	}
	if config["configDir"] != "/home/tester/.config/reveries" {
		t.Errorf("configDir = %v", config["configDir"])
	}

	source := config["sources"].([]any)[0].(map[string]any)
	if source["dir"] != "/home/tester/Pictures" {
		t.Errorf("source dir = %v", source["dir"])
	}
	if source["index"] != "/home/tester/.config/reveries/Pictures.idx" {
		t.Errorf("source index = %v", source["index"])
	}

	storage := config["storage"].(map[string]any)
	if storage["dir"] != "/home/tester/.cache/reveries/storage" {
		t.Errorf("storage dir = %v", storage["dir"])
	}
}

func TestResolveConfigToleratesMissingSections(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester"}
	config := map[string]any{"baseDir": "~"}

	ResolveConfig(config, "/base", env)

	if config["baseDir"] != "/home/tester" {
		t.Errorf("baseDir = %v", config["baseDir"])
	}
	if len(config) != 1 {
		t.Errorf("config gained keys: %v", config)
	}
}

// stubPaths answers from a fixed table instead of the filesystem.
type stubPaths struct {
	dirs  map[string]bool
	files map[string]bool
}

func (paths stubPaths) Stat(path string) (bool, bool, bool) {
	if paths.dirs[path] {
		return true, true, false
	}
	if paths.files[path] {
		return true, false, true
	}
	return false, false, false
}

type warnLog struct {
	messages []string
}

func (log *warnLog) Warn(message string) {
	log.messages = append(log.messages, message)
}

func TestValidateConfigChecksEverySource(t *testing.T) {
	paths := stubPaths{
		dirs:  map[string]bool{"/photos": true, "/other": true},
		files: map[string]bool{"/photos.idx": true, "/other.idx": true},
	}
	source := func(dir, index string) map[string]any {
		return map[string]any{"dir": dir, "index": index}
	}

	tests := []struct {
		label   string
		sources []any
		want    string
	}{
		{
			label:   "a valid online source",
			sources: []any{source("/photos", "/photos.idx")},
		},
		{
			label:   "a missing directory",
			sources: []any{source("/missing", "/photos.idx")},
			want: "Source directory '/missing' does not exists and is required " +
				"for an online source.",
		},
		{
			label:   "a directory that is a file",
			sources: []any{source("/photos.idx", "/photos.idx")},
			want:    "Source directory '/photos.idx' is not a directory",
		},
		{
			label: "duplicate index files",
			sources: []any{
				source("/photos", "/photos.idx"),
				source("/other", "/photos.idx"),
			},
			want: "Source index files are not unique",
		},
		{
			label: "distinct index files",
			sources: []any{
				source("/photos", "/photos.idx"),
				source("/other", "/other.idx"),
			},
		},
	}

	for _, test := range tests {
		config := map[string]any{"sources": test.sources}
		err := ValidateConfig(config, paths, nil)
		if test.want == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", test.label, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: no error, want %q", test.label, test.want)
			continue
		}
		if err.Error() != test.want {
			t.Errorf("%s: error = %q, want %q", test.label, err.Error(), test.want)
		}
	}
}

func TestValidateConfigWarnsOnAnEmptySourceList(t *testing.T) {
	log := &warnLog{}
	for _, config := range []map[string]any{{}, {"sources": []any{}}} {
		if err := ValidateConfig(config, stubPaths{}, log); err != nil {
			t.Errorf("unexpected error %v", err)
		}
	}
	if len(log.messages) != 2 || log.messages[0] != "Sources list is empty" {
		t.Errorf("messages = %v", log.messages)
	}
}

func TestMissingPathsTreatsNullAsPresent(t *testing.T) {
	tests := []struct {
		config map[string]any
		paths  []string
		want   []string
	}{
		{config: map[string]any{}, paths: []string{"a"}, want: []string{"a"}},
		{config: map[string]any{"a": float64(1)}, paths: []string{"a"}, want: []string{}},
		{
			config: map[string]any{"a": map[string]any{"b": float64(1)}},
			paths:  []string{"a.b"},
			want:   []string{},
		},
		{
			config: map[string]any{"a": map[string]any{}},
			paths:  []string{"a.b"},
			want:   []string{"a.b"},
		},
		{
			config: map[string]any{"a": map[string]any{"b": float64(1)}},
			paths:  []string{"a.b", "a.c", "d"},
			want:   []string{"a.c", "d"},
		},
		// A property set to null is present, unlike an absent one.
		{config: map[string]any{"a": nil}, paths: []string{"a"}, want: []string{}},
		{config: map[string]any{"a": float64(0)}, paths: []string{"a"}, want: []string{}},
		{config: map[string]any{"a": ""}, paths: []string{"a"}, want: []string{}},
		{config: map[string]any{"a": false}, paths: []string{"a"}, want: []string{}},
	}

	for _, test := range tests {
		got := MissingPaths(test.config, test.paths)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("MissingPaths(%v, %v) = %v, want %v",
				test.config, test.paths, got, test.want)
		}
	}
}

func TestValidatePathsNamesEveryMissingPath(t *testing.T) {
	config := map[string]any{"a": map[string]any{"b": float64(1)}}

	if err := ValidatePaths(config, []string{"a.b"}); err != nil {
		t.Errorf("unexpected error %v", err)
	}

	err := ValidatePaths(config, []string{"a.c", "d"})
	if err == nil || err.Error() != "Missing config paths a.c, d" {
		t.Errorf("error = %v", err)
	}
}

func TestMapConfigExpandsTheShorthandForms(t *testing.T) {
	config := map[string]any{
		"server": map[string]any{
			"auth": map[string]any{
				"users": []any{
					map[string]any{"alice": "secret"},
					map[string]any{"username": "bob", "password": "b"},
				},
				"rules": []any{map[string]any{"allow": "127/8"}},
			},
		},
	}

	MapConfig(config, []Mapping{
		{Path: "server.auth.users", Mapper: KeyValueToProps("username", "password")},
		{Path: "server.auth.rules", Mapper: KeyValueToProps("type", "value")},
	})

	auth := config["server"].(map[string]any)["auth"].(map[string]any)
	users := auth["users"].([]any)
	first := users[0].(map[string]any)
	if first["username"] != "alice" || first["password"] != "secret" {
		t.Errorf("first user = %v", first)
	}
	// An already expanded entry has two properties and is left alone.
	second := users[1].(map[string]any)
	if second["username"] != "bob" || second["password"] != "b" {
		t.Errorf("second user = %v", second)
	}
	rule := auth["rules"].([]any)[0].(map[string]any)
	if rule["type"] != "allow" || rule["value"] != "127/8" {
		t.Errorf("rule = %v", rule)
	}
}

func TestMapConfigIgnoresAbsentPaths(t *testing.T) {
	config := map[string]any{"server": map[string]any{}}
	MapConfig(config, []Mapping{
		{Path: "server.auth.users", Mapper: KeyValueToProps("username", "password")},
	})

	server := config["server"].(map[string]any)
	if len(server) != 0 {
		t.Errorf("server gained keys: %v", server)
	}
}

func TestExpandConfigDefaultsFillsEverySection(t *testing.T) {
	config := ExpandConfigDefaults(map[string]any{}, map[string]string{})

	if config["baseDir"] != "~" {
		t.Errorf("baseDir = %v", config["baseDir"])
	}
	if config["configDir"] != "{baseDir}/.config/reveries" {
		t.Errorf("configDir = %v", config["configDir"])
	}
	if sources, ok := config["sources"].([]any); !ok || len(sources) != 0 {
		t.Errorf("sources = %v, want an empty list", config["sources"])
	}

	extractor := config["extractor"].(map[string]any)
	apiServer := extractor["apiServer"].(map[string]any)
	if apiServer["url"] != "http://127.0.0.1:3001" {
		t.Errorf("api server url = %v", apiServer["url"])
	}

	server := config["server"].(map[string]any)
	if server["port"] != float64(3000) || server["host"] != "0.0.0.0" {
		t.Errorf("server = %v", server)
	}

	plugins := config["pluginManager"].(map[string]any)
	if !reflect.DeepEqual(plugins["plugins"], []any{}) {
		t.Errorf("plugins = %v", plugins["plugins"])
	}

	logger := config["logger"].([]any)
	if len(logger) != 1 {
		t.Errorf("logger = %v", logger)
	}
}

func TestExpandConfigDefaultsKeepsConfiguredValues(t *testing.T) {
	config := ExpandConfigDefaults(map[string]any{
		"baseDir":  "/custom",
		"storage":  map[string]any{"dir": "/custom/storage"},
		"server":   map[string]any{"port": float64(8080)},
		"logger":   []any{map[string]any{"type": "console"}},
		"sources":  []any{"/photos"},
		"database": map[string]any{"file": "/custom.db"},
	}, map[string]string{})

	if config["baseDir"] != "/custom" {
		t.Errorf("baseDir = %v", config["baseDir"])
	}
	if config["storage"].(map[string]any)["dir"] != "/custom/storage" {
		t.Errorf("storage = %v", config["storage"])
	}
	server := config["server"].(map[string]any)
	if server["port"] != float64(8080) || server["host"] != "0.0.0.0" {
		t.Errorf("server = %v", server)
	}
	if len(config["logger"].([]any)) != 1 {
		t.Errorf("logger = %v", config["logger"])
	}

	// A source written as a bare string names its directory.
	source := config["sources"].([]any)[0].(map[string]any)
	if source["dir"] != "/photos" {
		t.Errorf("source dir = %v", source["dir"])
	}
	if source["excludeIfPresent"] != ".galleryignore" {
		t.Errorf("source defaults = %v", source)
	}
	if source["index"] != "{configDir}/{configPrefix}{basename(dir)}.idx" {
		t.Errorf("source index = %v", source["index"])
	}
}

func TestExpandConfigDefaultsReadsTheEnvironment(t *testing.T) {
	config := ExpandConfigDefaults(map[string]any{}, map[string]string{
		"REVERIES_BASE_DIR":      "/srv/gallery",
		"REVERIES_CONFIG_PREFIX": "work-",
	})

	if config["baseDir"] != "/srv/gallery" {
		t.Errorf("baseDir = %v", config["baseDir"])
	}
	if config["configPrefix"] != "work-" {
		t.Errorf("configPrefix = %v", config["configPrefix"])
	}
}

func TestExpandConfigDefaultsWrapsLoneListValues(t *testing.T) {
	config := ExpandConfigDefaults(map[string]any{
		"pluginManager": map[string]any{"plugins": "./custom"},
	}, map[string]string{})

	plugins := config["pluginManager"].(map[string]any)
	if !reflect.DeepEqual(plugins["plugins"], []any{"./custom"}) {
		t.Errorf("plugins = %v", plugins["plugins"])
	}
}

func TestGlobalOptionsDeclareEveryFlag(t *testing.T) {
	options := GlobalOptions()

	byName := map[string]Option{}
	for _, option := range options {
		byName[option.Name] = option
	}

	if len(options) != 3 {
		t.Errorf("options = %d, want three", len(options))
	}
	if !byName["full-version"].Boolean {
		t.Error("full-version is not a boolean flag")
	}
	if byName["log-level"].Aliases[0] != "l" || byName["log-level"].Type != "string" {
		t.Errorf("log-level = %+v", byName["log-level"])
	}
	if !reflect.DeepEqual(byName["log-level"].Choices, logLevels) {
		t.Errorf("console levels = %v", byName["log-level"].Choices)
	}
}

func commandByName(name string) (Command, bool) {
	for _, command := range AllCommands() {
		if len(command.Names) > 0 && command.Names[0] == name {
			return command, true
		}
	}
	return Command{}, false
}

func TestDatabaseMappingsCoverTheRequiredPaths(t *testing.T) {
	paths := map[string]bool{}
	databaseMappings, _ := CommandArgMappings("database")
	for _, mapping := range databaseMappings {
		paths[mapping.Path] = true
	}
	databaseRequired, _ := CommandRequiredPaths("database")
	for _, required := range databaseRequired {
		if !paths[required] {
			t.Errorf("required path %s has no argument mapping", required)
		}
	}
}

func TestMapArgsWritesSuppliedArgumentsOnly(t *testing.T) {
	mappings := []CommandArgMapping{
		{Arg: "storage", Path: "storage.dir"},
		{Arg: "database", Path: "database.file"},
	}

	config := map[string]any{"storage": map[string]any{"dir": "/configured"}}
	MapArgs(map[string]any{"database": "/db"}, config, mappings)

	// The configured storage survives because no storage argument was given.
	if config["storage"].(map[string]any)["dir"] != "/configured" {
		t.Errorf("storage = %v", config["storage"])
	}
	if config["database"].(map[string]any)["file"] != "/db" {
		t.Errorf("database = %v", config["database"])
	}

	MapArgs(map[string]any{"storage": "/from-args"}, config, mappings)
	if config["storage"].(map[string]any)["dir"] != "/from-args" {
		t.Errorf("storage = %v, want the argument to win", config["storage"])
	}
}

func TestMapArgsCreatesIntermediateObjects(t *testing.T) {
	config := map[string]any{}
	MapArgs(
		map[string]any{"database": "/db"},
		config,
		[]CommandArgMapping{{Arg: "database", Path: "a.b.c.file"}},
	)

	a := config["a"].(map[string]any)
	b := a["b"].(map[string]any)
	c := b["c"].(map[string]any)
	if c["file"] != "/db" {
		t.Errorf("nested value = %v", c["file"])
	}
}

func TestMapArgsWritesFalsyArguments(t *testing.T) {
	config := map[string]any{}
	MapArgs(
		map[string]any{"flag": false, "empty": ""},
		config,
		[]CommandArgMapping{
			{Arg: "flag", Path: "server.watchSources"},
			{Arg: "empty", Path: "server.prefix"},
		},
	)

	server := config["server"].(map[string]any)
	if server["watchSources"] != false || server["prefix"] != "" {
		t.Errorf("server = %v, want the falsy arguments written", server)
	}
}

func TestConfigLookupFilesFollowTheSearchOrder(t *testing.T) {
	lookup := ConfigLookup{
		ConfigFile: "/explicit.yml",
		ConfigDir:  "/configured",
		WorkingDir: "/work",
		GalleryDir: "/gallery",
		HomeDir:    "/home/tester",
	}

	files := ConfigLookupFiles(lookup)
	want := []string{
		"/explicit.yml",
		"/configured/reveries.config.yml",
		"/configured/reveries.config.json",
		"/work/reveries.config.yml",
		"/work/reveries.config.json",
		"/gallery/reveries.config.yml",
		"/gallery/reveries.config.json",
		"/home/tester/.config/reveries/reveries.config.yml",
		"/home/tester/.config/reveries/reveries.config.json",
		"/home/tester/.reveries.config.yml",
		"/home/tester/.reveries.config.json",
		"/etc/reveries.config.yml",
		"/etc/reveries.config.json",
	}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("candidates = %v, want %v", files, want)
	}
}

func TestConfigLookupSkipsUnsetSources(t *testing.T) {
	files := ConfigLookupFiles(ConfigLookup{
		WorkingDir: "/work",
		GalleryDir: "/gallery",
		HomeDir:    "/home/tester",
	})
	for _, file := range files {
		if file == "/explicit.yml" || file == "/configured/reveries.config.yml" {
			t.Errorf("unset source %s was searched", file)
		}
	}
}

func TestDefaultConfigDir(t *testing.T) {
	if got := DefaultConfigDir("/home/tester"); got != "/home/tester/.config/reveries" {
		t.Errorf("config dir = %q", got)
	}
}

func TestFindConfigReportsTheFirstExisting(t *testing.T) {
	lookup := ConfigLookup{
		WorkingDir: "/work", GalleryDir: "/gallery", HomeDir: "/home/tester",
	}

	present := map[string]bool{
		"/work/reveries.config.json":                        true,
		"/home/tester/.config/reveries/reveries.config.yml": true,
	}
	found, ok := FindConfig(lookup, func(file string) bool { return present[file] })
	if !ok || found != "/work/reveries.config.json" {
		t.Errorf("found = %q/%v, want the working directory file", found, ok)
	}

	if _, ok := FindConfig(lookup, func(string) bool { return false }); ok {
		t.Error("a configuration was reported without any file")
	}
}

func TestConfigFormatOfRecognisesExtensions(t *testing.T) {
	tests := []struct {
		file string
		want ConfigFormat
	}{
		{file: "reveries.config.yml", want: ConfigFormatYAML},
		{file: "reveries.config.yaml", want: ConfigFormatYAML},
		{file: "REVERIES.CONFIG.YML", want: ConfigFormatYAML},
		{file: "config.YaMl", want: ConfigFormatYAML},
		{file: ".yml", want: ConfigFormatYAML},
		{file: "reveries.config.json", want: ConfigFormatJSON},
		{file: "REVERIES.CONFIG.JSON", want: ConfigFormatJSON},
		{file: "reveries.config.txt", want: ConfigFormatUnknown},
		{file: "reveries.config", want: ConfigFormatUnknown},
		{file: "gallery.yml.txt", want: ConfigFormatUnknown},
	}

	for _, test := range tests {
		if got := ConfigFormatOf(test.file); got != test.want {
			t.Errorf("ConfigFormatOf(%q) = %v, want %v", test.file, got, test.want)
		}
	}
}

func TestReadConfigReportsBadFiles(t *testing.T) {
	dir := t.TempDir()
	env := map[string]string{"HOME": "/home/tester"}

	unknown := filepath.Join(dir, "reveries.config.txt")
	_, err := ReadConfig(unknown, env)
	want := "Unknown file extension of '" + unknown + "'. Expect a .yaml or .json file"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}

	missing := filepath.Join(dir, "absent.json")
	_, err = ReadConfig(missing, env)
	want = "Configuration file " + missing + " does not exist"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}

	yamlFile := filepath.Join(dir, "reveries.config.yml")
	if err := os.Mkdir(yamlFile, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadConfig(yamlFile, env); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("reading a directory returned %v", err)
	}
	if err := os.Remove(yamlFile); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(yamlFile, []byte("sources: []\n"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if _, err := ReadConfig(yamlFile, env); err != nil {
		t.Errorf("reading yaml returned %v", err)
	}
}

func TestReadDataExpandsAndResolves(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester"}
	config, err := ReadData(
		[]byte(`{"sources":[{"dir":"~/Pictures"}],"storage":{"dir":"./storage"}}`),
		ConfigFormatJSON,
		"/base",
		env,
	)
	if err != nil {
		t.Fatalf("ReadData returned %v", err)
	}

	source := config["sources"].([]any)[0].(map[string]any)
	if source["dir"] != "/home/tester/Pictures" {
		t.Errorf("source dir = %v", source["dir"])
	}
	if config["storage"].(map[string]any)["dir"] != "/base/storage" {
		t.Errorf("storage dir = %v", config["storage"])
	}
	// The defaults are filled in before the values are resolved.
	if config["server"].(map[string]any)["port"] != float64(3000) {
		t.Errorf("server port = %v", config["server"])
	}
}

func TestParseConfigFoldsMergeKeysIntoListEntries(t *testing.T) {
	config, err := ParseConfig(
		[]byte("defaults: &d\n  dir: /photos\nsources:\n  - <<: *d\n"),
		ConfigFormatYAML,
	)
	if err != nil {
		t.Fatalf("ParseConfig returned %v", err)
	}

	source := config["sources"].([]any)[0].(map[string]any)
	if source["dir"] != "/photos" {
		t.Errorf("source = %v, want the merged dir", source)
	}
	if _, kept := source["<<"]; kept {
		t.Errorf("source = %v, want no merge key", source)
	}
}

func TestParseConfigNormalisesYamlNumbers(t *testing.T) {
	config, err := ParseConfig([]byte("server:\n  port: 8080\n"), ConfigFormatYAML)
	if err != nil {
		t.Fatalf("ParseConfig returned %v", err)
	}

	// Numbers arrive as floats so both encodings expand identically.
	port := config["server"].(map[string]any)["port"]
	if _, ok := port.(float64); !ok {
		t.Errorf("port = %T, want a float", port)
	}
}

func TestParseConfigRejectsADocumentThatIsNotAnObject(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		format ConfigFormat
		kind   string
	}{
		{"empty yaml", "", ConfigFormatYAML, "empty"},
		{"comment yaml", "# nothing\n", ConfigFormatYAML, "empty"},
		{"null json", "null", ConfigFormatJSON, "empty"},
		{"list", "- a\n", ConfigFormatYAML, "a list"},
		{"string", "text\n", ConfigFormatYAML, "a string"},
		{"number", "42\n", ConfigFormatYAML, "a number"},
		{"boolean", "true\n", ConfigFormatYAML, "a boolean"},
		{"json list", "[]", ConfigFormatJSON, "a list"},
	}
	for _, test := range cases {
		_, err := ParseConfig([]byte(test.raw), test.format)
		var notObject *NotObjectError
		if !errors.As(err, &notObject) || notObject.Kind != test.kind {
			t.Errorf("%s: error = %v, want kind %q", test.name, err, test.kind)
			continue
		}
		want := "configuration is " + test.kind + ", not an object"
		if err.Error() != want {
			t.Errorf("%s: error = %q, want %q", test.name, err, want)
		}
	}
}

func TestParseConfigReadsBothEncodingsAlike(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester"}
	fromYaml, err := ReadData([]byte("sources:\n  - dir: ~/Pictures\n"), ConfigFormatYAML, "/base", env)
	if err != nil {
		t.Fatalf("yaml: %v", err)
	}
	fromJSON, err := ReadData([]byte(`{"sources":[{"dir":"~/Pictures"}]}`), ConfigFormatJSON, "/base", env)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	if !reflect.DeepEqual(fromYaml, fromJSON) {
		t.Error("the two encodings expand differently")
	}
}

func TestCommandArgMappingsDeclareTheirTransforms(t *testing.T) {
	server, _ := CommandArgMappings("server")
	byArg := map[string]CommandArgMapping{}
	for _, mapping := range server {
		byArg[mapping.Arg] = mapping
	}

	if !byArg["user"].Add || byArg["user"].Transform != ArgTransformUsers {
		t.Errorf("user mapping = %+v", byArg["user"])
	}
	if byArg["ipWhitelistRule"].Transform != ArgTransformRules {
		t.Errorf("rule mapping = %+v", byArg["ipWhitelistRule"])
	}
}

func TestCommandArgMappingsFeedTheArgumentWriter(t *testing.T) {
	mappings, _ := CommandArgMappings("server")
	config := map[string]any{}
	MapArgs(map[string]any{"storage": "/store", "host": "127.0.0.1"}, config, mappings)

	if config["storage"].(map[string]any)["dir"] != "/store" {
		t.Errorf("storage = %v", config["storage"])
	}
	if config["server"].(map[string]any)["host"] != "127.0.0.1" {
		t.Errorf("server = %v", config["server"])
	}
}

func TestExpandConfigDefaultsTurnsSourceImportAndWatchOn(t *testing.T) {
	server := ExpandConfigDefaults(map[string]any{}, map[string]string{})["server"].(map[string]any)
	if server["importSources"] != true || server["watchSources"] != true {
		t.Errorf("server = %v, want both true", server)
	}
	off := map[string]any{"server": map[string]any{
		"importSources": false, "watchSources": false,
	}}
	server = ExpandConfigDefaults(off, map[string]string{})["server"].(map[string]any)
	if server["importSources"] != false || server["watchSources"] != false {
		t.Errorf("server = %v, want both false", server)
	}
}

func TestMapArgsExpandsUserAndRuleArguments(t *testing.T) {
	mappings, _ := CommandArgMappings("server")
	config := map[string]any{}
	MapArgs(map[string]any{
		"user":            []any{"alice:secret", "nocolon", "bob:with:colons"},
		"ipWhitelistRule": []any{"allow:10.0.0.0/8", "norule"},
	}, config, mappings)

	auth := config["server"].(map[string]any)["auth"].(map[string]any)
	users := auth["users"].([]any)
	// The argument without a separator is dropped.
	if len(users) != 2 {
		t.Fatalf("users = %v", users)
	}
	first := users[0].(map[string]any)
	if first["username"] != "alice" || first["password"] != "secret" {
		t.Errorf("first user = %v", first)
	}
	// Only the first separator splits, so a password may contain colons.
	second := users[1].(map[string]any)
	if second["password"] != "with:colons" {
		t.Errorf("second password = %v", second["password"])
	}
	rules := auth["rules"].([]any)
	if len(rules) != 1 {
		t.Fatalf("rules = %v", rules)
	}
	rule := rules[0].(map[string]any)
	if rule["type"] != "allow" || rule["value"] != "10.0.0.0/8" {
		t.Errorf("rule = %v", rule)
	}
}

func TestGeoReverseDefaultsResolveOffline(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester"}
	geoReverse := func(data string) map[string]any {
		config, err := ReadData([]byte(data), ConfigFormatJSON, "/base", env)
		if err != nil {
			t.Fatal(err)
		}
		return config["extractor"].(map[string]any)["geoReverse"].(map[string]any)
	}
	defaults := geoReverse(`{}`)
	if defaults["geonames"] != "/home/tester/.config/reveries/geonames" {
		t.Errorf("defaults = %v", defaults)
	}
	if got := geoReverse(`{"extractor":{"geoReverse":{"geonames":"./geo"}}}`)["geonames"]; got != "/base/geo" {
		t.Errorf("relative geonames = %v", got)
	}
	if got := geoReverse(`{"extractor":{"geoReverse":{"geonames":""}}}`)["geonames"]; got != "" {
		t.Errorf("empty geonames = %v", got)
	}
}

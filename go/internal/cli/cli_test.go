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

func TestUseEnvDefaultsOverridesOnlySetVariables(t *testing.T) {
	env := map[string]string{
		"REVERIES_BASE_DIR":      "/srv/gallery",
		"REVERIES_CONFIG_PREFIX": "",
	}
	keys := []string{"baseDir", "configPrefix", "cacheDir"}
	config := map[string]string{
		"baseDir":      "~",
		"configPrefix": "fallback",
		"cacheDir":     "{baseDir}/.cache/reveries",
	}

	UseEnvDefaults(keys, config, env)

	want := map[string]string{
		"baseDir":      "/srv/gallery",
		"configPrefix": "fallback",
		"cacheDir":     "{baseDir}/.cache/reveries",
	}
	if !reflect.DeepEqual(config, want) {
		t.Errorf("config = %v, want %v", config, want)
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
		"logger":   []any{map[string]any{"file": "{configDir}/reveries.log"}},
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

	logger := config["logger"].([]any)[0].(map[string]any)
	if logger["file"] != "/home/tester/.config/reveries/reveries.log" {
		t.Errorf("logger file = %v", logger["file"])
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
	source := func(dir, index string, offline bool) map[string]any {
		return map[string]any{"dir": dir, "index": index, "offline": offline}
	}

	tests := []struct {
		label   string
		sources []any
		want    string
	}{
		{
			label:   "a valid online source",
			sources: []any{source("/photos", "/photos.idx", false)},
		},
		{
			label:   "a missing directory",
			sources: []any{source("/missing", "/photos.idx", false)},
			want: "Source directory '/missing' does not exists and is required " +
				"for an online source.",
		},
		{
			label:   "a directory that is a file",
			sources: []any{source("/photos.idx", "/photos.idx", false)},
			want:    "Source directory '/photos.idx' is not a directory",
		},
		{
			label:   "a valid offline source",
			sources: []any{source("/photos", "/photos.idx", true)},
		},
		{
			label:   "an offline source without an index",
			sources: []any{source("/photos", "/missing.idx", true)},
			want: "Index file /missing.idx of offline source directory '/photos' " +
				"does not exists. Offline sources require an index file and you " +
				"should process a source first before it can be marked offline",
		},
		{
			label:   "an offline index that is a directory",
			sources: []any{source("/photos", "/photos", true)},
			want:    "Index file /photos of offline source directory '/photos' is not a file",
		},
		{
			label: "duplicate index files",
			sources: []any{
				source("/photos", "/photos.idx", false),
				source("/other", "/photos.idx", false),
			},
			want: "Source index files are not unique",
		},
		{
			label: "distinct index files",
			sources: []any{
				source("/photos", "/photos.idx", false),
				source("/other", "/other.idx", false),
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
	image := extractor["image"].(map[string]any)
	if image["previewQuality"] != float64(80) {
		t.Errorf("preview quality = %v", image["previewQuality"])
	}
	apiServer := extractor["apiServer"].(map[string]any)
	if apiServer["url"] != "http://127.0.0.1:3001" {
		t.Errorf("api server url = %v", apiServer["url"])
	}

	server := config["server"].(map[string]any)
	if server["port"] != float64(3000) || server["basePath"] != "/" {
		t.Errorf("server = %v", server)
	}

	plugins := config["pluginManager"].(map[string]any)
	if !reflect.DeepEqual(plugins["dirs"], []any{"plugins"}) {
		t.Errorf("plugin dirs = %v", plugins["dirs"])
	}

	logger := config["logger"].([]any)
	if len(logger) != 2 {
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
	if source["offline"] != false || source["excludeIfPresent"] != ".galleryignore" {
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
		"pluginManager": map[string]any{"dirs": "plugins"},
	}, map[string]string{})

	plugins := config["pluginManager"].(map[string]any)
	if !reflect.DeepEqual(plugins["dirs"], []any{"plugins"}) {
		t.Errorf("dirs = %v", plugins["dirs"])
	}
	if !reflect.DeepEqual(plugins["plugins"], []any{}) {
		t.Errorf("plugins = %v", plugins["plugins"])
	}
}

func TestGlobalOptionsDeclareEveryFlag(t *testing.T) {
	options := GlobalOptions()

	byName := map[string]Option{}
	for _, option := range options {
		byName[option.Name] = option
	}

	if len(options) != 5 {
		t.Errorf("options = %d, want five", len(options))
	}
	if !byName["full-version"].Boolean {
		t.Error("full-version is not a boolean flag")
	}
	if byName["log-level"].Aliases[0] != "l" || byName["log-level"].Type != "string" {
		t.Errorf("log-level = %+v", byName["log-level"])
	}
	if byName["log-file-level"].Default != "debug" {
		t.Errorf("log-file-level default = %v", byName["log-file-level"].Default)
	}

	// A log file has no silent level, unlike the console.
	if !reflect.DeepEqual(byName["log-level"].Choices, logLevels) {
		t.Errorf("console levels = %v", byName["log-level"].Choices)
	}
	if !reflect.DeepEqual(byName["log-file-level"].Choices, fileLogLevels) {
		t.Errorf("file levels = %v", byName["log-file-level"].Choices)
	}
	for _, level := range fileLogLevels {
		if level == "silent" {
			t.Error("a log file should not accept the silent level")
		}
	}
}

func TestCLICommandsAreRegisteredInOrder(t *testing.T) {
	want := []string{
		"index", "extract", "database", "server", "storage", "export",
		"fetch", "cast", "interactive", "run", "plugin",
	}
	if len(CLICommands) != len(want) {
		t.Fatalf("commands = %d, want %d", len(CLICommands), len(want))
	}
	for index, names := range CLICommands {
		if names[0] != want[index] {
			t.Errorf("command %d = %v, want %s", index, names, want[index])
		}
	}

	// The interactive command also answers as the default command.
	if !reflect.DeepEqual(CLICommands[8], []string{"interactive", "$0"}) {
		t.Errorf("interactive command = %v", CLICommands[8])
	}
}

func TestDatabaseCommandDeclaresBothSubcommands(t *testing.T) {
	command := DatabaseCommand()

	if !reflect.DeepEqual(command.Names, []string{"database"}) {
		t.Errorf("names = %v", command.Names)
	}
	if len(command.Subcommands) != 2 {
		t.Fatalf("subcommands = %d, want two", len(command.Subcommands))
	}

	// The create subcommand also answers as the default.
	create := command.Subcommands[0]
	if !reflect.DeepEqual(create.Names, []string{"create", "$0"}) {
		t.Errorf("create names = %v", create.Names)
	}

	byName := map[string]Option{}
	for _, option := range create.Options {
		byName[option.Name] = option
	}
	if !byName["index"].Array || byName["index"].Aliases[0] != "i" {
		t.Errorf("index option = %+v", byName["index"])
	}
	if !byName["journal"].String {
		t.Errorf("journal option = %+v", byName["journal"])
	}

	remove := command.Subcommands[1]
	if !reflect.DeepEqual(remove.Names, []string{"remove"}) {
		t.Errorf("remove names = %v", remove.Names)
	}
	for _, option := range remove.Options {
		if option.Name != "keep" {
			continue
		}
		// A flag may declare several aliases at once.
		if !reflect.DeepEqual(option.Aliases, []string{"k", "inverse"}) {
			t.Errorf("keep aliases = %v", option.Aliases)
		}
	}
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

	if DatabaseFailureExitCode != 1 || DatabaseUnchangedCode != "ENOCHANGE" {
		t.Error("failure contract changed")
	}
}

func TestAllCommandsCoverEveryRegisteredCommand(t *testing.T) {
	commands := AllCommands()
	if len(commands) != len(CLICommands) {
		t.Fatalf("commands = %d, want %d", len(commands), len(CLICommands))
	}
	for index, command := range commands {
		if !reflect.DeepEqual(command.Names, CLICommands[index]) {
			t.Errorf("command %d = %v, want %v", index, command.Names, CLICommands[index])
		}
	}
}

func TestCommandByNameFindsDeclaredCommands(t *testing.T) {
	for _, names := range CLICommands {
		if _, ok := CommandByName(names[0]); !ok {
			t.Errorf("%s is not declared", names[0])
		}
	}
	if _, ok := CommandByName("missing"); ok {
		t.Error("an unknown command was reported as declared")
	}
}

func TestCommandsDeclareTheirSubcommands(t *testing.T) {
	tests := []struct {
		command     string
		subcommands [][]string
	}{
		{command: "index", subcommands: [][]string{
			{"$0", "create", "update"}, {"journal"}, {"stats"},
		}},
		{command: "database", subcommands: [][]string{{"create", "$0"}, {"remove"}}},
		{command: "storage", subcommands: [][]string{{"purge"}}},
		{command: "export", subcommands: [][]string{{"meta"}}},
		{command: "run", subcommands: [][]string{{"init"}, {"server"}, {"import"}}},
		{command: "plugin", subcommands: [][]string{{"create"}, {"list", "ls", "$0"}}},
		{command: "extract"},
		{command: "server"},
	}

	for _, test := range tests {
		command, ok := CommandByName(test.command)
		if !ok {
			t.Errorf("%s is not declared", test.command)
			continue
		}
		if len(command.Subcommands) != len(test.subcommands) {
			t.Errorf("%s has %d subcommands, want %d",
				test.command, len(command.Subcommands), len(test.subcommands))
			continue
		}
		for index, sub := range command.Subcommands {
			if !reflect.DeepEqual(sub.Names, test.subcommands[index]) {
				t.Errorf("%s subcommand %d = %v, want %v",
					test.command, index, sub.Names, test.subcommands[index])
			}
		}
	}
}

// An option may declare its aliases as a list even when there is only one,
// which the declaration keeps so it round trips exactly.
func TestOptionAliasListsRoundTrip(t *testing.T) {
	cast, _ := CommandByName("cast")
	for _, option := range cast.Options {
		if option.Name != "reverse" {
			continue
		}
		if !option.AliasList || !reflect.DeepEqual(option.Aliases, []string{"r"}) {
			t.Errorf("reverse aliases = %v list=%v", option.Aliases, option.AliasList)
		}
		return
	}
	t.Error("the cast command has no reverse option")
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

func TestMapArgsAppendsWithAnAddMapping(t *testing.T) {
	mappings := []CommandArgMapping{
		{Arg: "index", Path: "fileIndex.files", Add: true},
	}

	config := map[string]any{"fileIndex": map[string]any{"files": []any{"a"}}}
	MapArgs(map[string]any{"index": []any{"b", "c"}}, config, mappings)
	files := config["fileIndex"].(map[string]any)["files"].([]any)
	if !reflect.DeepEqual(files, []any{"a", "b", "c"}) {
		t.Errorf("files = %v", files)
	}

	// A value that is not a list is replaced by a fresh one.
	replaced := map[string]any{"fileIndex": map[string]any{"files": "a"}}
	MapArgs(map[string]any{"index": "b"}, replaced, mappings)
	got := replaced["fileIndex"].(map[string]any)["files"].([]any)
	if !reflect.DeepEqual(got, []any{"b"}) {
		t.Errorf("replaced files = %v", got)
	}

	empty := map[string]any{}
	MapArgs(map[string]any{"index": "b"}, empty, mappings)
	started := empty["fileIndex"].(map[string]any)["files"].([]any)
	if !reflect.DeepEqual(started, []any{"b"}) {
		t.Errorf("started files = %v", started)
	}
}

func TestMapArgsWritesFalsyArguments(t *testing.T) {
	config := map[string]any{}
	MapArgs(
		map[string]any{"flag": false, "empty": ""},
		config,
		[]CommandArgMapping{
			{Arg: "flag", Path: "server.openBrowser"},
			{Arg: "empty", Path: "server.basePath"},
		},
	)

	server := config["server"].(map[string]any)
	if server["openBrowser"] != false || server["basePath"] != "" {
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

	// The system directory is not searched on Windows.
	windows := ConfigLookupFiles(ConfigLookup{
		WorkingDir: `C:\work`, GalleryDir: `C:\gallery`, HomeDir: `C:\home`, Windows: true,
	})
	for _, file := range windows {
		if strings.HasPrefix(file, "/etc") {
			t.Errorf("the system directory was searched on windows: %s", file)
		}
	}
}

func TestDefaultDirectoriesFollowThePlatform(t *testing.T) {
	if got := DefaultConfigDir("/home/tester", false); got != "/home/tester/.config/reveries" {
		t.Errorf("config dir = %q", got)
	}
	if got := DefaultCacheDir("/home/tester", false); got != "/home/tester/.cache/reveries" {
		t.Errorf("cache dir = %q", got)
	}
	if got := DefaultConfigDir(`C:\home`, true); got != `C:\home/reveries/config` {
		t.Errorf("windows config dir = %q", got)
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

func TestCommandArgMappingsCoverEveryMappedCommand(t *testing.T) {
	want := []string{
		"database", "export", "extractor", "fetch", "plugin", "storage", "server",
	}
	mapped := MappedCommands()
	if len(mapped) != len(want) {
		t.Errorf("mapped commands = %v, want %v", mapped, want)
	}
	for _, command := range want {
		mappings, ok := CommandArgMappings(command)
		if !ok || len(mappings) == 0 {
			t.Errorf("%s has no argument table", command)
		}
	}
	if _, ok := CommandArgMappings("missing"); ok {
		t.Error("an unknown command reported a table")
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
	if byArg["remoteConsoleToken"].Path != "server.remoteConsoleToken" {
		t.Errorf("remote console path = %q", byArg["remoteConsoleToken"].Path)
	}

	exportMappings, _ := CommandArgMappings("export")
	for _, mapping := range exportMappings {
		if mapping.Arg != "edit" {
			continue
		}
		if mapping.Path != "export.disableEdit" || mapping.Transform != ArgTransformNegate {
			t.Errorf("edit mapping = %+v", mapping)
		}
		return
	}
	t.Error("the export table has no edit mapping")
}

func TestCommandArgMappingsFeedTheArgumentWriter(t *testing.T) {
	mappings, _ := CommandArgMappings("storage")
	config := map[string]any{}
	MapArgs(map[string]any{"storage": "/store", "dryRun": true}, config, mappings)

	if config["storage"].(map[string]any)["dir"] != "/store" {
		t.Errorf("storage = %v", config["storage"])
	}
	if config["storage"].(map[string]any)["dryRun"] != true {
		t.Errorf("dry run = %v", config["storage"])
	}
}

func TestSetDatabaseDefaultsCollectsSourceIndices(t *testing.T) {
	source := func(name string, offline bool) any {
		return map[string]any{"index": "/cfg/" + name + ".idx", "offline": offline}
	}

	config := map[string]any{
		"sources": []any{source("a", false), source("b", true)},
	}
	SetDatabaseDefaults(config, []any{"/base.js"}, "2026-01-02T03:04:05.000Z")

	fileIndex := config["fileIndex"].(map[string]any)
	// Without a journal an offline source is still read.
	if !reflect.DeepEqual(fileIndex["files"], []any{"/cfg/a.idx", "/cfg/b.idx"}) {
		t.Errorf("files = %v", fileIndex["files"])
	}

	database := config["database"].(map[string]any)
	if _, ok := database["supportedTypes"]; ok {
		t.Errorf("supported types = %v, want no default", database["supportedTypes"])
	}
	if database["updated"] != "2026-01-02T03:04:05.000Z" {
		t.Errorf("updated = %v", database["updated"])
	}

	plugins := config["pluginManager"].(map[string]any)["plugins"].([]any)
	if !reflect.DeepEqual(plugins, []any{"/base.js"}) {
		t.Errorf("plugins = %v", plugins)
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

// A journal describes a change to sources that are online.
func TestSetDatabaseDefaultsSkipsOfflineSourcesForAJournal(t *testing.T) {
	config := map[string]any{
		"sources": []any{
			map[string]any{"index": "/cfg/a.idx", "offline": false},
			map[string]any{"index": "/cfg/b.idx", "offline": true},
		},
		"fileIndex": map[string]any{"journal": "j1"},
	}
	SetDatabaseDefaults(config, nil, "now")

	fileIndex := config["fileIndex"].(map[string]any)
	if !reflect.DeepEqual(fileIndex["files"], []any{"/cfg/a.idx"}) {
		t.Errorf("files = %v", fileIndex["files"])
	}
	if fileIndex["journal"] != "j1" {
		t.Errorf("journal = %v", fileIndex["journal"])
	}
}

func TestSetDatabaseDefaultsKeepsConfiguredValues(t *testing.T) {
	config := map[string]any{
		"sources":       []any{map[string]any{"index": "/cfg/a.idx"}},
		"fileIndex":     map[string]any{"files": []any{"/custom.idx"}},
		"database":      map[string]any{"file": "/custom.db"},
		"pluginManager": map[string]any{"plugins": []any{"/custom.js"}, "dirs": []any{"plugins"}},
	}
	SetDatabaseDefaults(config, []any{"/base.js"}, "now")

	if !reflect.DeepEqual(config["fileIndex"].(map[string]any)["files"], []any{"/custom.idx"}) {
		t.Errorf("configured index list was replaced: %v", config["fileIndex"])
	}
	if config["database"].(map[string]any)["file"] != "/custom.db" {
		t.Errorf("database = %v", config["database"])
	}
	// The base plugins come first, then the configured ones.
	plugins := config["pluginManager"].(map[string]any)["plugins"].([]any)
	if !reflect.DeepEqual(plugins, []any{"/base.js", "/custom.js"}) {
		t.Errorf("plugins = %v", plugins)
	}
	if config["pluginManager"].(map[string]any)["dirs"] == nil {
		t.Error("the plugin dirs were dropped")
	}
}

func TestSetStorageDefaultsOnlyFillsAnEmptyList(t *testing.T) {
	config := map[string]any{
		"sources": []any{
			map[string]any{"index": "/cfg/a.idx"},
			map[string]any{"index": "/cfg/b.idx"},
		},
	}
	SetStorageDefaults(config)
	files := config["fileIndex"].(map[string]any)["files"].([]any)
	if !reflect.DeepEqual(files, []any{"/cfg/a.idx", "/cfg/b.idx"}) {
		t.Errorf("files = %v", files)
	}

	configured := map[string]any{
		"sources":   []any{map[string]any{"index": "/cfg/a.idx"}},
		"fileIndex": map[string]any{"files": []any{"/custom.idx"}},
	}
	SetStorageDefaults(configured)
	if !reflect.DeepEqual(
		configured["fileIndex"].(map[string]any)["files"], []any{"/custom.idx"},
	) {
		t.Errorf("configured list was replaced: %v", configured["fileIndex"])
	}

	// An empty list is still a list, so it is kept and the sources are not
	// read again.
	empty := map[string]any{
		"sources":   []any{map[string]any{"index": "/cfg/a.idx"}},
		"fileIndex": map[string]any{"files": []any{}},
	}
	SetStorageDefaults(empty)
	if !reflect.DeepEqual(empty["fileIndex"].(map[string]any)["files"], []any{}) {
		t.Errorf("empty list was replaced: %v", empty["fileIndex"])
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

func TestMapArgsClampsAndSplitsExtractorArguments(t *testing.T) {
	mappings, _ := CommandArgMappings("extractor")

	clamped := map[string]any{}
	MapArgs(map[string]any{
		"apiServerTimeout": float64(1000), "apiServerConcurrent": float64(0),
	}, clamped, mappings)
	apiServer := clamped["extractor"].(map[string]any)["apiServer"].(map[string]any)
	if apiServer["timeout"] != float64(300) {
		t.Errorf("timeout = %v, want 300", apiServer["timeout"])
	}
	if apiServer["concurrent"] != float64(1) {
		t.Errorf("concurrent = %v, want 1", apiServer["concurrent"])
	}

	split := map[string]any{}
	MapArgs(map[string]any{"useNative": []any{"a,b", "c"}}, split, mappings)
	native := split["extractor"].(map[string]any)["useNative"].([]any)
	if !reflect.DeepEqual(native, []any{"a", "b", "c"}) {
		t.Errorf("useNative = %v", native)
	}

	// An empty list leaves the configured value alone.
	configured := map[string]any{
		"extractor": map[string]any{"useNative": []any{"configured"}},
	}
	MapArgs(map[string]any{"useNative": []any{}}, configured, mappings)
	kept := configured["extractor"].(map[string]any)["useNative"].([]any)
	if !reflect.DeepEqual(kept, []any{"configured"}) {
		t.Errorf("useNative = %v, want the configured value", kept)
	}
}

func TestMapArgsNegatesTheEditFlagByTruthiness(t *testing.T) {
	mappings, _ := CommandArgMappings("export")
	tests := []struct {
		value any
		want  bool
	}{
		{value: true, want: false},
		{value: false, want: true},
		{value: "", want: true},
		{value: "yes", want: false},
		{value: float64(0), want: true},
		{value: nil, want: true},
	}

	for _, test := range tests {
		config := map[string]any{}
		MapArgs(map[string]any{"edit": test.value}, config, mappings)
		got := config["export"].(map[string]any)["disableEdit"]
		if got != test.want {
			t.Errorf("edit %v disabled = %v, want %v", test.value, got, test.want)
		}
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
	if defaults["url"] != "" || defaults["geonames"] != "/home/tester/.config/reveries/geonames" {
		t.Errorf("defaults = %v", defaults)
	}
	if got := geoReverse(`{"extractor":{"geoReverse":{"geonames":"./geo"}}}`)["geonames"]; got != "/base/geo" {
		t.Errorf("relative geonames = %v", got)
	}
	if got := geoReverse(`{"extractor":{"geoReverse":{"geonames":""}}}`)["geonames"]; got != "" {
		t.Errorf("empty geonames = %v", got)
	}
}

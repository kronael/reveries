package cli

import (
	"reflect"
	"testing"
)

func TestEnvNameUpperCasesAndSeparates(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{key: "baseDir", want: "GALLERY_BASE_DIR"},
		{key: "configDir", want: "GALLERY_CONFIG_DIR"},
		{key: "configPrefix", want: "GALLERY_CONFIG_PREFIX"},
		{key: "cacheDir", want: "GALLERY_CACHE_DIR"},
		{key: "plain", want: "GALLERY_PLAIN"},
		{key: "camelCaseWithManyWords", want: "GALLERY_CAMEL_CASE_WITH_MANY_WORDS"},
		{key: "aB", want: "GALLERY_A_B"},
		// Every character that is not a letter or underscore becomes one.
		{key: "a2b", want: "GALLERY_A_B"},
		{key: "dashed-key", want: "GALLERY_DASHED_KEY"},
		{key: "dotted.key", want: "GALLERY_DOTTED_KEY"},
		{key: "with space", want: "GALLERY_WITH_SPACE"},
		{key: "", want: "GALLERY_"},
		// An upper case key gains an underscore before every letter.
		{key: "ALLCAPS", want: "GALLERY__A_L_L_C_A_P_S"},
	}

	for _, test := range tests {
		if got := EnvName(test.key); got != test.want {
			t.Errorf("EnvName(%q) = %q, want %q", test.key, got, test.want)
		}
	}
}

func TestResolveEnvReportsOnlyNonEmptyVariables(t *testing.T) {
	env := map[string]string{
		"GALLERY_BASE_DIR":      "/srv",
		"GALLERY_CONFIG_PREFIX": "",
	}

	name, found := ResolveEnv(env, "baseDir")
	if !found || name != "GALLERY_BASE_DIR" {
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
		"GALLERY_BASE_DIR":      "/srv/gallery",
		"GALLERY_CONFIG_PREFIX": "",
	}
	keys := []string{"baseDir", "configPrefix", "cacheDir"}
	config := map[string]string{
		"baseDir":      "~",
		"configPrefix": "fallback",
		"cacheDir":     "{baseDir}/.cache",
	}

	UseEnvDefaults(keys, config, env)

	want := map[string]string{
		"baseDir":      "/srv/gallery",
		"configPrefix": "fallback",
		"cacheDir":     "{baseDir}/.cache",
	}
	if !reflect.DeepEqual(config, want) {
		t.Errorf("config = %v, want %v", config, want)
	}
}

func TestEnvDefaultTreatsAnEmptyVariableAsUnset(t *testing.T) {
	env := map[string]string{"GALLERY_PLAIN": ""}
	if got := EnvDefault(env, "plain", "fallback"); got != "fallback" {
		t.Errorf("EnvDefault = %q, want the default", got)
	}
	env["GALLERY_PLAIN"] = "set"
	if got := EnvDefault(env, "plain", "fallback"); got != "set" {
		t.Errorf("EnvDefault = %q, want the variable", got)
	}
}

func TestResolveAllExpandsConfigurationValues(t *testing.T) {
	env := map[string]string{"HOME": "/home/tester", "GALLERY_CACHE_DIR": "/var/cache"}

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
	env := map[string]string{"HOME": "/home/tester", "GALLERY_CACHE_DIR": "/var/cache"}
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
		"configDir":    "{baseDir}/.config/home-gallery",
		"configPrefix": "",
		"cacheDir":     "{baseDir}/.cache/home-gallery",
		"sources": []any{
			map[string]any{
				"dir":   "~/Pictures",
				"index": "{configDir}/{configPrefix}{basename(dir)}.idx",
			},
		},
		"storage":  map[string]any{"dir": "{cacheDir}/storage"},
		"database": map[string]any{"file": "{configDir}/{configPrefix}database.db"},
		"logger":   []any{map[string]any{"file": "{configDir}/gallery.log"}},
	}

	ResolveConfig(config, "/srv/gallery", env)

	if config["baseDir"] != "/home/tester" {
		t.Errorf("baseDir = %v", config["baseDir"])
	}
	if config["configDir"] != "/home/tester/.config/home-gallery" {
		t.Errorf("configDir = %v", config["configDir"])
	}

	source := config["sources"].([]any)[0].(map[string]any)
	if source["dir"] != "/home/tester/Pictures" {
		t.Errorf("source dir = %v", source["dir"])
	}
	if source["index"] != "/home/tester/.config/home-gallery/Pictures.idx" {
		t.Errorf("source index = %v", source["index"])
	}

	storage := config["storage"].(map[string]any)
	if storage["dir"] != "/home/tester/.cache/home-gallery/storage" {
		t.Errorf("storage dir = %v", storage["dir"])
	}

	logger := config["logger"].([]any)[0].(map[string]any)
	if logger["file"] != "/home/tester/.config/home-gallery/gallery.log" {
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

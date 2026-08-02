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

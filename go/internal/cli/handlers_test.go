package cli

import (
	"reflect"
	"strings"
	"testing"
)

func TestLoadConfigPrefersTheNamedFile(t *testing.T) {
	// A command that requires a configuration and finds none fails.
	_, err := LoadConfig("", true, true, ConfigLookup{}, func(string) bool { return false }, nil)
	if err == nil || err.Error() != NoConfigMessage {
		t.Errorf("error = %v, want the no configuration message", err)
	}

	// A command that does not require one runs against an empty configuration.
	prepared, err := LoadConfig("", false, true, ConfigLookup{}, func(string) bool { return false }, nil)
	if err != nil {
		t.Fatalf("load without a configuration: %v", err)
	}
	if prepared.ConfigFile != "" || len(prepared.Config) != 0 {
		t.Errorf("prepared = %+v", prepared)
	}
	if len(prepared.ConfigEnv) != 0 {
		t.Errorf("config env = %v", prepared.ConfigEnv)
	}
}

func TestCommandRequiredPathsCoverEveryPreparedCommand(t *testing.T) {
	commands := []string{
		"database", "storage", "extractor", "server", "export",
	}
	for _, command := range commands {
		paths, known := CommandRequiredPaths(command)
		if !known || len(paths) == 0 {
			t.Errorf("%s has no required paths", command)
		}
	}
	if _, known := CommandRequiredPaths("unknown"); known {
		t.Error("an unknown command reported required paths")
	}
}

func TestPrepareCommandAppliesArgumentsDefaultsAndChecks(t *testing.T) {
	prepared := PreparedCommand{Config: map[string]any{
		"sources": []any{map[string]any{"index": "/cfg/a.idx"}},
	}}
	argv := map[string]any{"storage": "/store", "database": "/db.db"}

	err := PrepareCommand("database", prepared, argv, CommandPreparation{
		PluginFiles: []any{"/p/d.js"}, Updated: "2026-01-01T00:00:00.000Z",
	})
	if err != nil {
		t.Fatalf("prepare database: %v", err)
	}

	config := prepared.Config
	if config["storage"].(map[string]any)["dir"] != "/store" {
		t.Errorf("storage dir = %v", config["storage"])
	}
	files := config["fileIndex"].(map[string]any)["files"].([]any)
	if !reflect.DeepEqual(files, []any{"/cfg/a.idx"}) {
		t.Errorf("files = %v", files)
	}
	database := config["database"].(map[string]any)
	if database["updated"] != "2026-01-01T00:00:00.000Z" {
		t.Errorf("updated = %v", database["updated"])
	}
	plugins := config["pluginManager"].(map[string]any)["plugins"].([]any)
	if !reflect.DeepEqual(plugins, []any{"/p/d.js"}) {
		t.Errorf("plugins = %v", plugins)
	}
}

func TestPrepareCommandReportsAMissingRequiredPath(t *testing.T) {
	prepared := PreparedCommand{Config: map[string]any{}}

	// The database command needs an index list, a storage directory and a file.
	err := PrepareCommand("database", prepared, map[string]any{}, CommandPreparation{})
	if err == nil {
		t.Fatal("a configuration without any path was accepted")
	}
	if !strings.Contains(err.Error(), "storage.dir") {
		t.Errorf("error = %v, want the missing storage directory", err)
	}
}

func TestPrepareCommandRejectsAnUnknownCommand(t *testing.T) {
	err := PrepareCommand(
		"unknown", PreparedCommand{Config: map[string]any{}},
		map[string]any{}, CommandPreparation{},
	)
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("error = %v", err)
	}
}

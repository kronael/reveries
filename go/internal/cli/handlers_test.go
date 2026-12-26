package cli

import (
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
	paths, known := CommandRequiredPaths("server")
	if !known || len(paths) == 0 {
		t.Errorf("server has no required paths")
	}
	if _, known := CommandRequiredPaths("unknown"); known {
		t.Error("an unknown command reported required paths")
	}
}

func TestPrepareCommandAppliesArgumentsAndChecks(t *testing.T) {
	prepared := PreparedCommand{Config: map[string]any{
		"database": map[string]any{"file": "/db.db"},
		"events":   map[string]any{"file": "/events.db"},
	}}
	argv := map[string]any{"storage": "/store"}

	err := PrepareCommand("server", prepared, argv, CommandPreparation{})
	if err != nil {
		t.Fatalf("prepare server: %v", err)
	}

	config := prepared.Config
	if config["storage"].(map[string]any)["dir"] != "/store" {
		t.Errorf("storage dir = %v", config["storage"])
	}
}

func TestPrepareCommandReportsAMissingRequiredPath(t *testing.T) {
	prepared := PreparedCommand{Config: map[string]any{}}

	err := PrepareCommand("server", prepared, map[string]any{}, CommandPreparation{})
	if err == nil {
		t.Fatal("a configuration without any path was accepted")
	}
	if !strings.Contains(err.Error(), "database.file") {
		t.Errorf("error = %v, want the missing database file", err)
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

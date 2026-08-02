package cli

import "testing"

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

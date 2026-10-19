package cli

import (
	"reflect"
	"testing"
)

func TestParseConfigExpandsYAMLMergeKeys(t *testing.T) {
	raw := []byte("defaults: &d\n  port: 4000\nserver:\n  <<: *d\n  basePath: /g\n")
	config, err := ParseConfig(raw, ConfigFormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := config["server"].(map[string]any)
	if server["port"] != float64(4000) {
		t.Fatalf("merge key not applied: server = %v", server)
	}
	if _, literal := server["<<"]; literal {
		t.Fatalf("merge key kept as a literal key: server = %v", server)
	}
}

func TestParseConfigMergesASequenceAndLetsExplicitKeysWin(t *testing.T) {
	raw := []byte(
		"a: &a {port: 1, host: a}\nb: &b {port: 2, basePath: /b}\n" +
			"server:\n  <<: [*a, *b]\n  host: own\n",
	)
	config, err := ParseConfig(raw, ConfigFormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := config["server"].(map[string]any)
	want := map[string]any{"port": float64(1), "host": "own", "basePath": "/b"}
	if !reflect.DeepEqual(server, want) {
		t.Fatalf("server = %v, want %v", server, want)
	}
}

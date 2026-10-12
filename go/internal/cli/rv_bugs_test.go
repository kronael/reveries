package cli

import (
	"testing"
)

// A YAML merge key expands the aliased mapping into its parent;
// decodeYAMLNode keeps "<<" as a literal key, which schema validation then
// rejects as an unknown property.
func TestParseConfigExpandsYAMLMergeKeys(t *testing.T) {
	t.Skip("RV146: decodeYAMLNode keeps << as a literal key")
	raw := []byte("defaults: &d\n  port: 4000\nserver:\n  <<: *d\n  basePath: /g\n")
	config, err := ParseConfig(raw, ConfigFormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := config["server"].(map[string]any)
	if server["port"] != float64(4000) {
		t.Fatalf("merge key not applied: server = %v", server)
	}
}

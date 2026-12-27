package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFindConfigFollowsMinimalSearchOrder(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	work := filepath.Join(root, "work")
	cfgDir := filepath.Join(root, "cfg")
	defaultFile := filepath.Join(home, ".config", "reveries", "reveries.config.yml")
	workFile := filepath.Join(work, "reveries.config.yml")
	cfgDirFile := filepath.Join(cfgDir, "reveries.config.yml")

	existing := map[string]bool{defaultFile: true}
	exists := func(p string) bool { return existing[p] }
	lookup := ConfigLookup{ConfigDir: cfgDir, WorkingDir: work, HomeDir: home}

	if got, ok := FindConfig(lookup, exists); !ok || got != defaultFile {
		t.Fatalf("default = %q %v", got, ok)
	}
	existing[workFile] = true
	if got, ok := FindConfig(lookup, exists); !ok || got != workFile {
		t.Fatalf("work = %q %v", got, ok)
	}
	existing[cfgDirFile] = true
	if got, ok := FindConfig(lookup, exists); !ok || got != cfgDirFile {
		t.Fatalf("configDir = %q %v", got, ok)
	}
}

func TestReadConfigLoadsLiveShapeAndMergeKeys(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, "reveries.config.yml")
	body := `
sources:
  - &defaults
    downloadable: false
    dir: ~/photos
    index: ./photos.idx
  - <<: *defaults
    index: ./copy.idx
storage:
  dir: '{cacheDir}/storage'
database:
  file: '{configDir}/database.db'
events:
  file: '{configDir}/events.db'
extractor:
  apiServer:
    url: http://127.0.0.1:49180/embeddings
pluginManager:
  plugins:
    - url: http://127.0.0.1:49180/vision
server:
  publicUrl: https://gallery.example.com
  auth:
    usersFile: ./users.yml
    trustedProxies: [127.0.0.1]
    rules:
      - deny: all
    google:
      clientId: g-id
      clientSecret: g-secret
    facebook:
      clientId: f-id
      clientSecret: f-secret
logger:
  - type: console
    level: info
    format: json
`
	if err := os.WriteFile(configFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"HOME":                filepath.Join(dir, "home"),
		"REVERIES_CONFIG_DIR": filepath.Join(dir, "cfg"),
		"REVERIES_CACHE_DIR":  filepath.Join(dir, "cache"),
	}
	config, err := ReadConfig(configFile, env)
	if err != nil {
		t.Fatal(err)
	}
	sources := config["sources"].([]any)
	source := sources[0].(map[string]any)
	if source["dir"] != filepath.Join(dir, "home", "photos") {
		t.Errorf("source.dir = %v", source["dir"])
	}
	if source["index"] != filepath.Join(dir, "photos.idx") {
		t.Errorf("source.index = %v", source["index"])
	}
	merged := sources[1].(map[string]any)
	if merged["downloadable"] != false || merged["dir"] != source["dir"] {
		t.Errorf("merge key source = %v", merged)
	}
	if config["storage"].(map[string]any)["dir"] != filepath.Join(dir, "cache", "storage") {
		t.Errorf("storage.dir = %v", config["storage"])
	}
	if config["database"].(map[string]any)["file"] != filepath.Join(dir, "cfg", "database.db") {
		t.Errorf("database.file = %v", config["database"])
	}
	if config["events"].(map[string]any)["file"] != filepath.Join(dir, "cfg", "events.db") {
		t.Errorf("events.file = %v", config["events"])
	}
	auth := config["server"].(map[string]any)["auth"].(map[string]any)
	if auth["usersFile"] != filepath.Join(dir, "users.yml") {
		t.Errorf("usersFile = %v", auth["usersFile"])
	}
	rules := auth["rules"].([]any)
	if !reflect.DeepEqual(rules, []any{map[string]any{"deny": "all"}}) {
		t.Errorf("rules = %#v", rules)
	}
}

func TestReadConfigReadsJSONAndRejectsUnknownExtension(t *testing.T) {
	dir := t.TempDir()
	jsonFile := filepath.Join(dir, "reveries.config.json")
	if err := os.WriteFile(jsonFile, []byte(`{"sources":[{"dir":"~/p"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := ReadConfig(jsonFile, map[string]string{"HOME": dir})
	if err != nil {
		t.Fatal(err)
	}
	if config["sources"].([]any)[0].(map[string]any)["index"] != filepath.Join(dir, ".config", "reveries", "p.idx") {
		t.Errorf("default index = %v", config["sources"])
	}
	badFile := filepath.Join(dir, "reveries.config.toml")
	if _, err := ReadConfig(badFile, nil); err == nil || !strings.Contains(err.Error(), "unsupported configuration format") {
		t.Fatalf("bad extension error = %v", err)
	}
}

func TestValidateConfigChecksSourceDirectories(t *testing.T) {
	dir := t.TempDir()
	err := ValidateConfig(map[string]any{"sources": []any{map[string]any{"dir": dir}}})
	if err != nil {
		t.Fatalf("existing dir failed: %v", err)
	}
	missing := filepath.Join(dir, "missing")
	err = ValidateConfig(map[string]any{"sources": []any{map[string]any{"dir": missing}}})
	if err != nil {
		t.Fatalf("a folder that is away failed: %v", err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err = ValidateConfig(map[string]any{"sources": []any{map[string]any{"dir": file}}})
	if err == nil || !strings.Contains(err.Error(), file) {
		t.Fatalf("a file as source = %v", err)
	}
}

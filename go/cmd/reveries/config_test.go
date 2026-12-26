package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/cli"
	"github.com/kronael/reveries/go/internal/plugins"
)

func loadGallery(configFile string) (*Gallery, error) {
	absoluteConfig, err := filepath.Abs(configFile)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	config, err := readGalleryConfig(absoluteConfig, environment())
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", absoluteConfig, err)
	}
	registry := plugins.NewExtensionRegistry()
	if _, err := loadConfiguredPluginServices(
		context.Background(), config, registry,
	); err != nil {
		return nil, err
	}
	return loadConfiguredGallery(absoluteConfig, config, registry)
}

func readGalleryConfig(file string, env map[string]string) (*galleryConfig, error) {
	raw, err := cli.ReadConfig(file, env)
	if err != nil {
		return nil, err
	}
	return decodeGalleryConfig(raw)
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "reveries.config.yml")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return file
}

func webappDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dir, "index.html"), []byte("<html></html>"), 0o600,
	); err != nil {
		t.Fatalf("write index: %v", err)
	}
	return dir
}

// A key the server does not know, inside a section it reads, fails the read
// and names the key.
func TestReadGalleryConfigRejectsWhatItCannotRun(t *testing.T) {
	cases := []struct {
		name   string
		config string
		want   []string
	}{
		{"database typo", "database: {filee: x}\n", []string{"database", "filee"}},
		{
			"user typo",
			"server: {auth: {users: [{username: a, pasword: b}]}}\n",
			[]string{"pasword"},
		},
		{
			"source typo",
			"sources: [{dir: p, downloadble: true}]\n",
			[]string{"sources", "downloadble"},
		},
		{"webapp typo", "webapp: {titel: x}\n", []string{"webapp", "titel"}},
		{
			"place without a name",
			"places: [{latitude: 50, longitude: 14}]\n",
			[]string{"/places/0", "name"},
		},
		{
			"place with an empty name",
			"places: [{name: '', latitude: 50, longitude: 14}]\n",
			[]string{"/places/0/name"},
		},
		{
			"a place no search can name",
			"places: [{name: \"Grandma's \\\"Blue\\\\ \\\" House\", latitude: 50, longitude: 14}]\n",
			[]string{"cannot be a tag name"},
		},
		{
			"place latitude",
			"places: [{name: Home, latitude: 91, longitude: 14}]\n",
			[]string{"/places/0/latitude"},
		},
		{
			"place longitude",
			"places: [{name: Home, latitude: 50, longitude: -181}]\n",
			[]string{"/places/0/longitude"},
		},
		{
			"place without coordinates",
			"places: [{name: Home}]\n",
			[]string{"/places/0", "latitude", "longitude"},
		},
		{
			"place radius",
			"places: [{name: Home, latitude: 50, longitude: 14, radius: 0}]\n",
			[]string{"/places/0/radius"},
		},
		{"browser plugins", "webapp: {pluginManager: {plugins: []}}\n", []string{"pluginManager"}},
		{
			"apiServer typo",
			"extractor: {apiServer: {ulr: x}}\n",
			[]string{"/extractor/apiServer", "ulr"},
		},
		{
			"plugin typo",
			"pluginManager: {plugins: [{uri: x}]}\n",
			[]string{"/pluginManager/plugins", "uri"},
		},
		{"plugin number", "pluginManager: {plugins: [7]}\n", []string{"plugin"}},
		{
			"rule type",
			"server: {auth: {rules: [{allow: 127/8}, {type: maybe, value: x}]}}\n",
			[]string{"/server/auth/rules/1/type"},
		},
		{
			"user without a name",
			"server: {auth: {users: [{username: '', password: b}]}}\n",
			[]string{"server.auth.users[0]", "needs a username"},
		},
		{
			"users and a users file",
			"server: {auth: {users: [{username: a, password: b}], usersFile: users.yml}}\n",
			[]string{"server.auth.users", "server.auth.usersFile", "both set"},
		},
		{
			"rules without users",
			"server: {auth: {rules: [{deny: all}]}}\n",
			[]string{"no users", "open to everyone", "server.auth.usersFile"},
		},
		{
			"empty users file name",
			"server: {auth: {usersFile: ''}}\n",
			[]string{"no users", "open to everyone", "server.auth.usersFile"},
		},
		{
			"trusted proxies without users",
			"server: {auth: {trustedProxies: [127.0.0.1]}}\n",
			[]string{"no users", "open to everyone", "server.auth.usersFile"},
		},
		{
			"empty user list",
			"server: {auth: {users: []}}\n",
			[]string{"no users", "open to everyone", "server.auth.usersFile"},
		},
		{
			"public without a filter or users",
			"server: {auth: {public: {}}}\n",
			[]string{"no users", "open to everyone", "server.auth.usersFile"},
		},
		{
			"rule value",
			"server: {auth: {users: [{username: a, password: b}], rules: [{type: allow, value: lan}]}}\n",
			[]string{"server.auth.rules[0].value", `"lan"`},
		},
		{"fractional port", "server: {port: 3000.5}\n", []string{"server.port"}},
		{"huge port", "server: {port: 70000}\n", []string{"server.port"}},
		{"null port", "server: {port: ~}\n", []string{"/server/port"}},
		{
			"unread section typo",
			"extractor: {geoReverse: {bogus: 1}}\n",
			[]string{"/extractor/geoReverse", "bogus"},
		},
		{
			"logger typo",
			"logger: [{type: console, level: info, extra: 1}]\n",
			[]string{"/logger/0", "extra"},
		},
		{
			"negative timeout",
			"extractor: {apiServer: {timeout: -1}}\n",
			[]string{"extractor.apiServer.timeout"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := readGalleryConfig(writeConfig(t, test.config), nil)
			if err == nil {
				t.Fatal("read succeeded, want an error")
			}
			for _, part := range test.want {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not contain %q", err, part)
				}
			}
		})
	}
}

func TestReadGalleryConfigAcceptsWhatItReads(t *testing.T) {
	cases := []struct {
		name   string
		config string
	}{
		{"empty prefix", "server: {prefix: ''}\n"},
		{"root prefix", "server: {prefix: /}\n"},
		{"nested prefix", "server: {prefix: /gallery}\n"},
		{"port zero", "server: {port: 0}\n"},
		{"every server key", `server:
  port: 8080
  host: 127.0.0.1
  publicUrl: https://example.test
  importSources: false
  watchSources: false
  auth:
    users: [{username: a, password: b}]
    rules: [{type: allow, value: all}]
`},
		{"user filters", `server:
  auth:
    users: [{username: a, password: b, filter: 'year > 2020'}]
    public: {filter: 'tag:x'}
`},
		{"public view without users", "server: {auth: {public: {filter: 'tag:x'}}}\n"},
		{"every webapp key", `webapp:
  title: T
`},
		{"every source key", `sources:
  - dir: p
    index: i
    excludeFromFile: e
    excludeIfPresent: .x
    maxFileSize: 20M
    excludes: [a]
    downloadable: true
  - plain
`},
		{"every database key", `database:
  file: d
`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := readGalleryConfig(writeConfig(t, test.config), nil); err != nil {
				t.Errorf("read failed: %v", err)
			}
		})
	}
}

func TestReadGalleryConfigRejectsRemovedKeys(t *testing.T) {
	cases := []struct {
		name   string
		config string
		key    string
	}{
		{"database.maxMemory", "database: {maxMemory: 512}\n", "maxMemory"},
		{"extractor.stream.printEntry", "extractor: {stream: {printEntry: false}}\n", "printEntry"},
		{"server.openBrowser", "server: {openBrowser: false}\n", "openBrowser"},
		{"server.api", "server: {api: {}}\n", "api"},
		{"configPrefix", "configPrefix: x-\n", "configPrefix"},
		{"webapp.disabled", "webapp: {disabled: [edit]}\n", "disabled"},
		{"webapp.pages", "webapp: {pages: {disabled: [map]}}\n", "pages"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := readGalleryConfig(writeConfig(t, test.config), nil)
			if err == nil || !strings.Contains(err.Error(), test.key) {
				t.Errorf("err = %v, want error naming %q", err, test.key)
			}
		})
	}
}

func TestReadGalleryConfigDecodesPlugins(t *testing.T) {
	config, err := readGalleryConfig(writeConfig(t,
		`pluginManager: {plugins: [{url: "http://x"}]}`+"\n",
	), nil)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if len(config.Plugins) != 1 || config.Plugins[0].URL != "http://x" {
		t.Errorf("plugins = %+v", config.Plugins)
	}
}

func TestReadGalleryConfigRewritesUserPairs(t *testing.T) {
	config, err := readGalleryConfig(writeConfig(t,
		"server: {auth: {users: [{alice: s3cret}], rules: [{allow: 127/8}]}}\n",
	), nil)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	auth := config.Server.Auth
	if len(auth.Users) != 1 ||
		auth.Users[0].Username != "alice" || auth.Users[0].Password != "s3cret" {
		t.Errorf("users = %+v", auth.Users)
	}
	if len(auth.Rules) != 1 ||
		auth.Rules[0].Type != "allow" || auth.Rules[0].Value != "127/8" {
		t.Errorf("rules = %+v", auth.Rules)
	}
}

func TestReadGalleryConfigDefaultsTheAPIServer(t *testing.T) {
	config, err := readGalleryConfig(writeConfig(t, "sources: []\n"), nil)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	api := config.APIServer
	if api.URL == nil || *api.URL != "http://127.0.0.1:3001" {
		t.Errorf("url = %v", api.URL)
	}
	if api.Timeout == nil || *api.Timeout != 30 {
		t.Errorf("timeout = %v", api.Timeout)
	}
	if port := config.Server.Port; port == nil || *port != 3000 {
		t.Errorf("port = %v", port)
	}
}

// A configuration file that is not a mapping names the file in the error.
func TestLoadGalleryRejectsAFileThatIsNotAnObject(t *testing.T) {
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
	for _, content := range []string{"- a\n", "", "42\n"} {
		file := writeConfig(t, content)
		_, err := loadGallery(file)
		if err == nil {
			t.Fatalf("loadGallery(%q) succeeded", content)
		}
		for _, part := range []string{file, "not an object"} {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("loadGallery(%q) error %q lacks %q", content, err, part)
			}
		}
	}
}

func TestLoadGalleryNamesATypoedKey(t *testing.T) {
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
	file := writeConfig(t, "database: {file: d.db, filee: x}\n")
	_, err := loadGallery(file)
	if err == nil || !strings.Contains(err.Error(), "filee") {
		t.Errorf("error = %v, want one naming filee", err)
	}
}

func TestLoadGalleryServesFixture(t *testing.T) {
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(fixture)
	gallery, err := loadGallery("gallery.config.yml")
	if err != nil {
		t.Fatalf("loadGallery failed: %v", err)
	}
	if got := gallery.entryCount(); got != 16 {
		t.Errorf("entries = %d, want 16", got)
	}
	if gallery.Address != "127.0.0.1:3000" {
		t.Errorf("address = %q", gallery.Address)
	}
}

// Relative configuration paths reach the server with the shared loader's values.
func TestLoadGalleryUsesSharedResolvedPaths(t *testing.T) {
	working := t.TempDir()
	configDir := t.TempDir()
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
	fixture, err := os.ReadFile("../../../tests/fixtures/gallery/database.db")
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{working, configDir} {
		if err := os.Mkdir(filepath.Join(root, "data"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "data/database.db"), fixture, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := cli.ValidateSchema(map[string]any{}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(working)
	for _, prefix := range []string{"", "./"} {
		file := filepath.Join(configDir, "reveries.config.yml")
		content := "database: {file: '" + prefix + "data/database.db'}\n" +
			"storage: {dir: '" + prefix + "data/storage'}\n" +
			"events: {file: '" + prefix + "data/events.db'}\n"
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		config, err := readGalleryConfig(file, environment())
		if err != nil {
			t.Fatal(err)
		}
		gallery, err := loadGallery(file)
		if err != nil {
			t.Fatal(err)
		}
		if gallery.DatabaseFile != config.Database.File || gallery.StorageDir != config.Storage.Dir ||
			gallery.EventsFile != config.Events.File {
			t.Fatalf("prefix %q: server paths differ from shared config", prefix)
		}
		if prefix == "" && gallery.DatabaseFile != "data/database.db" {
			t.Fatalf("working-directory path = %q", gallery.DatabaseFile)
		}
		if prefix == "./" && gallery.DatabaseFile != filepath.Join(configDir, "data/database.db") {
			t.Fatalf("config-directory path = %q", gallery.DatabaseFile)
		}
	}
}

func TestReadGalleryConfigNamesAnUnknownSetting(t *testing.T) {
	config := "server: {api: {tree: {monthGroupSize: 4}}}\n"
	if _, err := readGalleryConfig(writeConfig(t, config), nil); err == nil || !strings.Contains(err.Error(), "'api' not allowed") {
		t.Fatalf("read error = %v, want the unknown setting named", err)
	}
}

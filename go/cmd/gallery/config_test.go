package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "gallery.config.yml")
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
			"apiServer typo",
			"extractor: {apiServer: {ulr: x}}\n",
			[]string{"extractor.apiServer", "ulr"},
		},
		{
			"plugin typo",
			"pluginManager: {plugins: [{uri: x}]}\n",
			[]string{"pluginManager.plugins", "uri"},
		},
		{"plugin number", "pluginManager: {plugins: [7]}\n", []string{"plugin"}},
		{"prefix", "server: {prefix: /gallery}\n", []string{"server.prefix"}},
		{
			"rule type",
			"server: {auth: {rules: [{allow: 127/8}, {type: maybe, value: x}]}}\n",
			[]string{"server.auth.rules[1].type"},
		},
		{
			"user without a password",
			"server: {auth: {users: [{username: a, password: ''}]}}\n",
			[]string{"server.auth.users[0]", "username and a password"},
		},
		{
			"user filter",
			"server: {auth: {users: [{username: a, password: b, filter: 'year > 2020'}]}}\n",
			[]string{"user filters are not supported"},
		},
		{
			"public filter",
			"server: {auth: {users: [{username: a, password: b}], public: {filter: 'tag:x'}}}\n",
			[]string{"user filters are not supported"},
		},
		{
			"rule value",
			"server: {auth: {users: [{username: a, password: b}], rules: [{type: allow, value: lan}]}}\n",
			[]string{"server.auth.rules[0].value", `"lan"`},
		},
		{"fractional port", "server: {port: 3000.5}\n", []string{"server.port"}},
		{"huge port", "server: {port: 70000}\n", []string{"server.port"}},
		{"null port", "server: {port: ~}\n", []string{"server.port"}},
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
		{"unread section", "extractor: {image: {bogus: 1}}\n"},
		{"unread top level key", "logger: [{type: console, level: info, extra: 1}]\n"},
		{"empty prefix", "server: {prefix: ''}\n"},
		{"root prefix", "server: {prefix: /}\n"},
		{"port zero", "server: {port: 0}\n"},
		{"every server key", `server:
  port: 8080
  host: 127.0.0.1
  key: k.pem
  cert: c.pem
  basePath: /
  publicUrl: https://example.test
  openBrowser: false
  importSources: false
  watchSources: false
  remoteConsoleToken: t
  api: {tree: {monthGroupSize: 4, ignoreRecentYears: 4}}
  auth:
    users: [{username: a, password: b}]
    rules: [{type: allow, value: all}]
`},
		{"every webapp key", `webapp:
  title: T
  pluginManager: {plugins: [a]}
  disabled: [pwa]
  sources: [{downloadable: true, indexName: i}]
  pages: {disabled: [map], mediaView: {disabled: [nav]}}
  format: {date: "%d", monthYear: "%b", year: "%Y", time: "%H", hourMinute: "%M"}
`},
		{"every source key", `sources:
  - dir: p
    index: i
    excludeFromFile: e
    excludeIfPresent: .x
    maxFileSize: 20M
    matcher: size
    excludes: [a]
    offline: false
    downloadable: true
  - plain
`},
		{"every database key", `database:
  file: d
  excludeFromFile: e
  maxMemory: 512
  excludes: [a]
  supportedTypes: image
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

func TestReadGalleryConfigDecodesPlugins(t *testing.T) {
	config, err := readGalleryConfig(writeConfig(t,
		`pluginManager: {plugins: ["./p.js", {url: "http://x"}]}`+"\n",
	), nil)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if len(config.Plugins) != 2 ||
		config.Plugins[0].File == "" || config.Plugins[0].URL != "" ||
		config.Plugins[1].File != "" || config.Plugins[1].URL != "http://x" {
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
	t.Setenv("GALLERY_WEBAPP_DIR", webappDir(t))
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
	t.Setenv("GALLERY_WEBAPP_DIR", webappDir(t))
	file := writeConfig(t, "database: {file: d.db, filee: x}\n")
	_, err := loadGallery(file)
	if err == nil || !strings.Contains(err.Error(), "filee") {
		t.Errorf("error = %v, want one naming filee", err)
	}
}

func TestLoadGalleryServesFixture(t *testing.T) {
	t.Setenv("GALLERY_WEBAPP_DIR", webappDir(t))
	gallery, err := loadGallery("../../../tests/fixtures/gallery/gallery.config.yml")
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

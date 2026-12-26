package main

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gallerycli "github.com/kronael/reveries/go/internal/cli"
)

const inlineUsersRefusal = "server.auth.users is not read: put the users into the file named by" +
	" server.auth.usersFile, each with username and password"

const typedRuleRefusal = "server.auth.rules[0] is written with type and value:" +
	" write it as - allow: <address> or - deny: <address>"

// Every row either refuses to start or listens with a sign-in in front: no row
// ends in an open gallery.
func TestCLIServeRefusesOrAsksAStrangerToSignIn(t *testing.T) {
	const (
		signIn = "server:\n  auth:\n    usersFile: ./users.yml\n    rules: [{deny: all}]\n"
		google = "    google: {clientId: id, clientSecret: s3cret}\n"
	)
	webapp := t.TempDir()
	writeContractFile(t, filepath.Join(webapp, "index.html"), indexPage)
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	if err := gallerycli.ValidateSchema(map[string]any{}); err != nil {
		t.Fatalf("load the schema before the rows leave its directory: %v", err)
	}

	tests := []struct {
		name    string
		file    string
		config  string
		args    []string
		env     map[string]string
		refusal string
	}{
		{name: "the named file", config: signIn},
		{name: "the found file", config: signIn, args: []string{"serve"}},
		{name: "REVERIES_CONFIG", config: signIn, args: []string{"serve"},
			env: map[string]string{"REVERIES_CONFIG": "reveries.config.yml"}},
		{name: "a .json file", file: "reveries.config.json",
			config: `{"server":{"auth":{"usersFile":"./users.yml","rules":[{"deny":"all"}]}}}`},
		{name: "a merge key", config: "server:\n  <<: {auth: {usersFile: ./users.yml, rules: [{deny: all}]}}\n"},

		{name: "a missing --config", config: "sources: []\n",
			args: []string{"serve", "--config", "missing.yml"}, refusal: "missing.yml"},
		{name: "a missing REVERIES_CONFIG", config: "sources: []\n", args: []string{"serve"},
			env: map[string]string{"REVERIES_CONFIG": "missing.yml"}, refusal: "REVERIES_CONFIG"},
		{name: "server as a list", config: "server:\n  - auth: {usersFile: ./users.yml}\n",
			refusal: "at '/server': got array"},
		{name: "server as text", config: "server: signIn\n", refusal: "at '/server': got string"},
		{name: "auth as text", config: "server: {auth: text}\n", refusal: "/server/auth"},
		{name: "a misspelled key", config: "server: {auth: {userFile: ./users.yml}}\n", refusal: "userFile"},
		{name: "server twice", config: signIn + "server: {port: 4000}\n", refusal: `"server" already defined`},
		{name: "rules without users", config: "server: {auth: {rules: [{deny: all}]}}\n",
			refusal: "server.auth.usersFile"},
		{name: "a provider without users", config: "server:\n  publicUrl: https://a.example/\n  auth:\n" + google,
			refusal: "server.auth.usersFile"},
		{name: "a provider without publicUrl", config: signIn + google, refusal: "server.publicUrl"},
		{name: "a bad rule", config: "server: {auth: {usersFile: ./users.yml, rules: [{deny: everyone}]}}\n",
			refusal: "server.auth.rules[0].deny"},
		{name: "a rule with type and value", config: "server: {auth: {usersFile: ./users.yml," +
			" rules: [{type: deny, value: all}]}}\n", refusal: typedRuleRefusal},
		{name: "a second rule with type and value", config: "server: {auth: {usersFile: ./users.yml," +
			" rules: [{deny: all}, {type: allow, value: all}]}}\n", refusal: "server.auth.rules[1] is written"},
		{name: "a rule with a type only", config: "server: {auth: {usersFile: ./users.yml, rules: [{type: allow}]}}\n",
			refusal: typedRuleRefusal},
		{name: "a placeholder in usersFile", config: "server: {auth: {usersFile: '{HOME}/users.yml'}}\n",
			refusal: "server.auth.usersFile"},
		{name: "users in the configuration", config: "server: {auth: {users: [{username: anna, password: s3cret}]}}\n",
			refusal: inlineUsersRefusal},
		{name: "users beside a users file", config: signIn + "    users: [{username: anna, password: s3cret}]\n",
			refusal: inlineUsersRefusal},
		{name: "a user as a pair", config: "server: {auth: {users: [{anna: s3cret}], rules: [{deny: all}]}}\n",
			refusal: inlineUsersRefusal},
		{name: "an empty user list", config: "server: {auth: {users: []}}\n", refusal: inlineUsersRefusal},
		{name: "a public view and users", config: "server:\n  auth:\n    public: {filter: 'tag:x'}\n" +
			"    users: [{anna: s3cret}]\n", refusal: inlineUsersRefusal},
		{name: "users as nothing", config: signIn + "    users:\n", refusal: inlineUsersRefusal},
		{name: "a missing users file", config: "server: {auth: {usersFile: ./none.yml}}\n", refusal: "none.yml"},
		{name: "broken JSON", file: "reveries.config.json", config: `{"sources":[],}`, refusal: "parse configuration"},
		{name: "a secret with a star", config: "server: {auth: {google: {clientSecret: *s3cret}}}\n",
			refusal: "in quotes"},
		{name: "REVERIES_USER", config: "sources: []\n",
			env: map[string]string{"REVERIES_USER": "anna:s3cret"}, refusal: "REVERIES_USER is not read"},
		{name: "REVERIES_IP_WHITELIST_RULE", config: "sources: []\n",
			env: map[string]string{"REVERIES_IP_WHITELIST_RULE": "deny:all"}, refusal: "REVERIES_IP_WHITELIST_RULE is not read"},
		{name: "--user", config: "sources: []\n", args: []string{"serve", "--user", "anna:s3cret"},
			refusal: "not defined: -user"},
		{name: "an extra word", config: signIn, args: []string{"serve", "extra"}, refusal: "extra"},
		{name: "REVERIES_PORT", config: signIn, env: map[string]string{"REVERIES_PORT": "http"},
			refusal: "REVERIES_PORT"},
		{name: "--prefix", config: signIn, args: []string{"serve", "--prefix", "a b/.."}, refusal: "--prefix"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runtime := testCLIRuntime(t)
			t.Chdir(runtime.workingDir)
			ready := filepath.Join(runtime.workingDir, "ready")
			t.Setenv("REVERIES_READY_URL_FILE", ready)
			runtime.env["REVERIES_HOST"] = "127.0.0.1"
			runtime.env["REVERIES_PORT"] = "0"
			maps.Copy(runtime.env, test.env)
			runtime.serve = serveGallery
			file := test.file
			if file == "" {
				file = "reveries.config.yml"
			}
			writeContractFile(t, file, test.config+"\n")
			writeContractFile(t, "users.yml", "- {username: anna, password: pw-anna-1, admin: true}\n")
			args := test.args
			if args == nil {
				args = []string{"serve", "--config", file}
			}

			address, err := startServing(t, runtime, args)
			if err != nil {
				if test.refusal == "" || !strings.Contains(err.Error(), test.refusal) {
					t.Fatalf("stopped with %v, want %q", err, test.refusal)
				}
				if strings.Contains(err.Error(), "s3cret") {
					t.Fatalf("the refusal prints a secret: %v", err)
				}
				return
			}
			if test.refusal != "" {
				t.Fatalf("started at %s, want a refusal", address)
			}
			client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			response, err := client.Get(address + "/api/database.json")
			if err != nil {
				t.Fatal(err)
			}
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusUnauthorized {
				t.Fatalf("stranger got %d", response.StatusCode)
			}
		})
	}
}

// startServing runs the command until it listens, and returns the address or
// the error it stopped with. The server stops with the test.
func startServing(t *testing.T, runtime cliRuntime, args []string) (string, error) {
	t.Helper()
	ready := filepath.Join(runtime.workingDir, "ready")
	t.Setenv("REVERIES_READY_URL_FILE", ready)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runCLI(ctx, args, runtime) }()
	var address []byte
	for len(address) == 0 {
		select {
		case err := <-done:
			cancel()
			if err == nil {
				t.Fatal("stopped without listening and without an error")
			}
			return "", err
		case <-time.After(10 * time.Millisecond):
			address, _ = os.ReadFile(ready)
		}
	}
	t.Cleanup(func() {
		cancel()
		<-done
	})
	listening, err := url.Parse(strings.TrimSpace(string(address)))
	if err != nil {
		t.Fatal(err)
	}
	return "http://" + listening.Host, nil
}

func TestCLIServeStartsTheConfigurationOfAHomeServer(t *testing.T) {
	plugin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			_, _ = writer.Write([]byte(`{"name":"vision","version":"1.0.0","apiVersion":"1.0","capabilities":` +
				`[{"name":"objects","hooks":["extractor","database"],"entrySuffix":"objects.json",` +
				`"mediaTypes":["image"],"fields":[{"from":"score","to":"plugin.score"}]}]}`))
		case "/extract.schema.json":
			_, _ = writer.Write([]byte(`{"type":"object"}`))
		case "/ready":
			_, _ = writer.Write([]byte(`{"ready":true}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(plugin.Close)
	webapp := t.TempDir()
	writeContractFile(t, filepath.Join(webapp, "index.html"), indexPage)
	if err := gallerycli.ValidateSchema(map[string]any{}); err != nil {
		t.Fatalf("load the schema before the test leaves its directory: %v", err)
	}
	runtime := testCLIRuntime(t)
	t.Chdir(runtime.workingDir)
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	runtime.env["REVERIES_WEBAPP_DIR"] = webapp
	runtime.env["REVERIES_HOST"] = "127.0.0.1"
	runtime.env["REVERIES_PORT"] = "0"
	runtime.env["REVERIES_READY_URL_FILE"] = filepath.Join(runtime.workingDir, "ready")
	runtime.serve = serveGallery
	writeContractFile(t, "photos/note.txt", "")
	writeContractFile(t, "users.yml", "- {username: anna, password: pw-anna-1, admin: true}\n")
	writeContractFile(t, "events.db", `{"type":"home-gallery/events@1.0"}`+"\n")
	writeContractFile(t, "reveries.config.yml", `sources:
  - dir: ./photos
    index: ./photos.idx
storage: {dir: ./storage}
database: {file: ./database.db}
events: {file: ./events.db}
extractor: {apiServer: {url: "`+plugin.URL+`"}}
pluginManager: {plugins: [{url: "`+plugin.URL+`"}]}
server:
  publicUrl: https://gallery.example/
  auth:
    usersFile: ./users.yml
    trustedProxies: [127.0.0.1]
    rules:
      - deny: all
    google: {clientId: gid, clientSecret: gsecret}
    facebook: {clientId: fid, clientSecret: fsecret}
logger:
  - type: console
`)

	address, err := startServing(t, runtime, []string{"serve", "--config", "reveries.config.yml"})
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	get := func(path, password string) (int, string) {
		request, err := http.NewRequest(http.MethodGet, address+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if password != "" {
			request.SetBasicAuth("anna", password)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		if err := errors.Join(err, response.Body.Close()); err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body)
	}
	for _, path := range []string{"/api/plugins.json", "/api/events.json"} {
		if status, _ := get(path, ""); status != http.StatusUnauthorized {
			t.Errorf("a stranger on %s got %d, want 401", path, status)
		}
		if status, _ := get(path, "pw-anna-1"); status != http.StatusOK {
			t.Errorf("the user of the users file on %s got %d, want 200", path, status)
		}
	}
	for _, path := range []string{"/api/database.json", "/api/search.json?q=a"} {
		if status, _ := get(path, ""); status != http.StatusUnauthorized {
			t.Errorf("a stranger on %s got %d, want 401", path, status)
		}
	}
	status, page := get("/", "")
	if status != http.StatusOK || !strings.Contains(page, "<h1>Sign in to Reveries</h1>") {
		t.Errorf("a stranger on / got %d, want the sign-in page: %.200s", status, page)
	}
}

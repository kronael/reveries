package main

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gallerycli "github.com/kronael/reveries/go/internal/cli"
)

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
			refusal: "server.auth.rules[0].value"},
		{name: "a placeholder in usersFile", config: "server: {auth: {usersFile: '{HOME}/users.yml'}}\n",
			refusal: "server.auth.usersFile"},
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

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- runCLI(ctx, args, runtime) }()
			var address []byte
			for len(address) == 0 {
				select {
				case err := <-done:
					if test.refusal == "" || err == nil || !strings.Contains(err.Error(), test.refusal) {
						t.Fatalf("stopped with %v, want %q", err, test.refusal)
					}
					if strings.Contains(err.Error(), "s3cret") {
						t.Fatalf("the refusal prints a secret: %v", err)
					}
					return
				case <-time.After(10 * time.Millisecond):
					address, _ = os.ReadFile(ready)
				}
			}
			defer func() {
				cancel()
				<-done
			}()
			if test.refusal != "" {
				t.Fatalf("started at %s, want a refusal", address)
			}
			listening, err := url.Parse(strings.TrimSpace(string(address)))
			if err != nil {
				t.Fatal(err)
			}
			client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			response, err := client.Get("http://" + listening.Host + "/api/database.json")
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

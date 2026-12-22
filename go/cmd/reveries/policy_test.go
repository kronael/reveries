package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestPolicyPagesArePublic(t *testing.T) {
	for _, mount := range []struct{ prefix, base string }{
		{"", "/"},
		{"", "/family/"},
		{"/family", "/family/"},
	} {
		config := "server:\n  publicUrl: https://photos.example" + mount.base +
			"\n  prefix: '" + mount.prefix + "'\n  auth:\n" +
			"    users: [{username: alice, password: '{PLAIN}secret'}]\n" +
			"    google: {clientId: gid, clientSecret: gsecret}\n"
		routes := newRoutes(t, config)
		pages := []struct {
			path string
			want []string
		}{
			{"/", []string{
				"<h1>Sign in to Reveries</h1>", "private family photo and video gallery",
				"search for photos", "uses your Google account ID to link your gallery account",
				`href="` + mount.base + `privacy">Privacy</a>`,
				`href="` + mount.base + `terms">Terms</a>`,
				`href="` + mount.base + `auth/google?`,
				`>Sign in with Google</a>`,
			}},
			{"/about", []string{
				"<h1>About Reveries</h1>", "<dt>Version</dt><dd>development</dd>", "<dt>Commit</dt>",
				`href="https://github.com/kronael"`, `href="https://github.com/kronael/reveries"`,
			}},
			{"/privacy", []string{
				"<h1>Privacy policy</h1>", `datetime="2026-12-22"`,
				"<code>openid</code>", "read your Google account ID from Google over HTTPS",
				"does not request your email address", "only for gallery sign-in",
				"does not sell the ID", "share it with other services, or use it for advertising",
				"user settings on the owner's server", "sets permissions for the file owner alone",
				"does not save Google tokens",
				"up to 30 days", "Browser scripts cannot read", "Signing out ends the session",
				"until the owner unlinks Google or deletes the",
				"ask for deletion, contact the gallery owner",
				`href="` + mount.base + `">Back to gallery</a>`,
			}},
			{"/terms", []string{
				"<h1>Terms of service</h1>", `datetime="2026-12-22"`,
				"only with the owner's permission", "The owner can revoke access",
				`href="` + mount.base + `privacy">Privacy policy</a>`,
			}},
		}
		for _, page := range pages {
			path := mount.prefix + page.path
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				res := adminCall{path: path, method: method}.serve(routes)
				if res.Code != http.StatusOK || res.Header().Get("WWW-Authenticate") != "" ||
					res.Header().Get("Location") != "" {
					t.Errorf("%s %s: status %d, headers %v", method, path, res.Code, res.Header())
				}
				if method == http.MethodHead {
					continue
				}
				body := strings.Join(strings.Fields(res.Body.String()), " ")
				stylesheet := `href="` + mount.base + `fonts/source-sans.css"`
				if !strings.Contains(body, stylesheet) {
					t.Errorf("GET %s missing %q", path, stylesheet)
				}
				for _, want := range page.want {
					if !strings.Contains(body, want) {
						t.Errorf("GET %s with public base %s missing %q", path, mount.base, want)
					}
				}
			}
		}
	}
}

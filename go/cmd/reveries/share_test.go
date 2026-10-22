package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestShareLinkSignsInReadOnlyAndRevokesAccess(t *testing.T) {
	for _, test := range []struct {
		base   string
		webapp string
	}{
		{"/", ""},
		{"/gallery/", "webapp: {disabled: [serverEvents]}\n"},
	} {
		t.Run(test.base, func(t *testing.T) {
			base := test.base
			directory := t.TempDir()
			database := filepath.Join(directory, "database.db")
			mustReplaceDatabase(t, database, []json.RawMessage{
				json.RawMessage(`{"id":"` + searchFirstID + `","type":"image","tags":["wedding"]}`),
				json.RawMessage(`{"id":"` + searchSecondID + `","type":"image","tags":["private"]}`),
			})
			users := filepath.Join(directory, "users.yml")
			if err := os.WriteFile(users, []byte(
				"- {username: owner, password: '{PLAIN}secret', admin: true}\n"+
					"- {username: album, filter: 'tag:wedding', share: album-token}\n",
			), 0o600); err != nil {
				t.Fatal(err)
			}
			config := stateTestConfig(t, database, filepath.Join(directory, "events.db"))
			settings := string(readBytes(t, config)) +
				test.webapp + "server:\n  prefix: " + base +
				"\n  publicUrl: https://example.com" + base +
				"\n  auth:\n    usersFile: " + users + "\n    rules: [{deny: all}]\n"
			if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
				t.Fatal(err)
			}
			gallery, err := loadGallery(config)
			if err != nil {
				t.Fatal(err)
			}
			routes := gallery.routes()
			unknown := adminCall{path: base + "auth/share/unknown"}.serve(routes)
			if unknown.Code != http.StatusNotFound || len(unknown.Result().Cookies()) != 0 ||
				!strings.Contains(unknown.Body.String(), "This share link is not valid") {
				t.Errorf("unknown share = %d %s, cookies %v", unknown.Code,
					unknown.Body, unknown.Result().Cookies())
			}
			opened := adminCall{path: base + "auth/share/album-token"}.serve(routes)
			if opened.Code != http.StatusSeeOther {
				t.Fatalf("share sign-in = %d %s, want 303", opened.Code, opened.Body)
			}
			if got := opened.Header().Get("Location"); got != base+"photos?q=tag%3Awedding" {
				t.Errorf("redirect = %q", got)
			}
			cookies := opened.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != sessionCookie ||
				cookies[0].Value == "" || cookies[0].Path != base ||
				!cookies[0].Secure || !cookies[0].HttpOnly {
				t.Fatalf("session cookies = %v", cookies)
			}
			headers := map[string]string{"Cookie": cookies[0].String()}
			search := adminCall{path: base + "api/search.json?q=", headers: headers}.serve(routes)
			var page searchPage
			if err := json.Unmarshal(search.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if search.Code != http.StatusOK || page.Total != 1 ||
				len(page.Items) != 1 || page.Items[0].ID != searchFirstID {
				t.Fatalf("album search = %d %+v", search.Code, page)
			}
			for id, want := range map[string]int{searchFirstID: 200, searchSecondID: 404} {
				name := id[:2] + "/" + id[2:4] + "/" + id[4:] + "-image-preview-128.jpg"
				file := filepath.Join(gallery.StorageDir, name)
				if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte("preview"), 0o600); err != nil {
					t.Fatal(err)
				}
				response := adminCall{path: base + "files/" + name, headers: headers}.serve(routes)
				if response.Code != want {
					t.Errorf("file %s = %d, want %d", id, response.Code, want)
				}
			}
			event := adminCall{method: http.MethodPost, path: base + "api/events", headers: headers}.serve(routes)
			if event.Code != http.StatusForbidden ||
				!strings.Contains(event.Body.String(), "A share link cannot change tags") {
				t.Errorf("share event = %d %s", event.Code, event.Body)
			}
			for _, path := range accountPaths(gallery) {
				for _, method := range []string{http.MethodGet, http.MethodPost} {
					response := adminCall{
						method: method, path: base + strings.TrimPrefix(path, "/"), headers: headers,
					}.serve(routes)
					if response.Code != http.StatusForbidden {
						t.Errorf("share account %s %s = %d", method, path, response.Code)
					}
				}
			}
			webapp := adminCall{path: base, headers: headers}.serve(routes)
			state := readIndexState(t, webapp.Body.String())
			if webapp.Code != http.StatusOK || !slices.Contains(state.Disabled, "edit") ||
				strings.Contains(webapp.Body.String(), `"user":`) {
				t.Errorf("share page = %d %s", webapp.Code, webapp.Body)
			}
			if test.webapp != "" && !slices.Contains(state.Disabled, "serverEvents") {
				t.Errorf("share page lost disabled features: %v", state.Disabled)
			}
			owner := adminCall{path: base, login: "owner:secret"}.serve(routes)
			if slices.Contains(readIndexState(t, owner.Body.String()).Disabled, "edit") ||
				!strings.Contains(owner.Body.String(), `"user":`) {
				t.Errorf("owner page = %d %s", owner.Code, owner.Body)
			}
			cancelled := postAs("owner:secret", base+"admin/users/album/cancel-share", url.Values{}).serve(routes)
			if cancelled.Code != http.StatusSeeOther {
				t.Fatalf("cancel share = %d %s", cancelled.Code, cancelled.Body)
			}
			refused := adminCall{path: base + "api/search.json", headers: headers}.serve(routes)
			if refused.Code != http.StatusUnauthorized || refused.Header().Get("WWW-Authenticate") == "" {
				t.Errorf("revoked session = %d %s", refused.Code, refused.Body)
			}
			if got := (adminCall{path: base + "auth/share/album-token"}).serve(routes).Code; got != 404 {
				t.Errorf("revoked token = %d, want 404", got)
			}
		})
	}
}

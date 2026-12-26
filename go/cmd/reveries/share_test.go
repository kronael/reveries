package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

func TestShareLinkSignsInReadOnlyAndRevokesAccess(t *testing.T) {
	for _, base := range []string{"/", "/gallery/"} {
		t.Run(base, func(t *testing.T) {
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
				"server:\n  prefix: " + base +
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
				!strings.Contains(unknown.Body.String(), "This share link is not valid") ||
				!strings.Contains(unknown.Body.String(), "Ask the person who sent it for a new link") ||
				!strings.HasPrefix(unknown.Header().Get("Content-Type"), "text/html") {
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
			member := httptest.NewRecorder()
			gallery.startSession(member, "owner")
			kept := adminCall{path: base + "auth/share/album-token",
				headers: map[string]string{"Cookie": member.Result().Cookies()[0].String()}}.serve(routes)
			if len(kept.Result().Cookies()) != 0 || kept.Header().Get("Location") != opened.Header().Get("Location") {
				t.Errorf("a member lost their session: %v", kept.Header())
			}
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
			if webapp.Code != http.StatusOK || !state.ShareSession ||
				strings.Contains(webapp.Body.String(), `"user":`) {
				t.Errorf("share page = %d %s", webapp.Code, webapp.Body)
			}
			owner := adminCall{path: base, login: "owner:secret"}.serve(routes)
			if readIndexState(t, owner.Body.String()).ShareSession ||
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

const shareUsers = "- {username: owner, password: '{PLAIN}secret', admin: true}\n" +
	"- {username: album, filter: 'tag:wedding', share: album-token}\n"

func newShareGallery(t *testing.T) (*Gallery, http.Handler) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(shareUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery := newGallery(t, "server:\n  auth:\n    usersFile: "+file+"\n    rules: [{deny: all}]\n")
	return gallery, gallery.routes()
}

func shareCookie(t *testing.T, routes http.Handler) *http.Cookie {
	t.Helper()
	opened := adminCall{path: "/auth/share/album-token"}.serve(routes)
	if opened.Code != http.StatusSeeOther {
		t.Fatalf("share sign-in = %d %s, want 303", opened.Code, opened.Body)
	}
	cookies := opened.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookie ||
		cookies[0].Value == "" {
		t.Fatalf("share sign-in cookies = %v", cookies)
	}
	return cookies[0]
}

func revokeShare(users []userConfig) ([]userConfig, error) {
	users[userIndex(users, "album")].Share = ""
	return users, nil
}

func TestShareSessionSignsOut(t *testing.T) {
	_, routes := newShareGallery(t)
	cookie := shareCookie(t, routes)
	headers := map[string]string{"Cookie": cookie.String()}

	page := adminCall{path: "/", headers: headers}.serve(routes)
	if !strings.Contains(page.Body.String(), `"shareSession":true`) {
		t.Errorf("share page lacks shareSession: %s", page.Body)
	}
	owner := adminCall{path: "/", login: "owner:secret"}.serve(routes)
	if strings.Contains(owner.Body.String(), "shareSession") {
		t.Errorf("owner page has shareSession: %s", owner.Body)
	}

	out := adminCall{method: http.MethodPost, path: "/auth/logout", headers: headers}.serve(routes)
	cleared := out.Result().Cookies()
	if out.Code != http.StatusSeeOther || len(cleared) != 1 ||
		cleared[0].Name != sessionCookie || cleared[0].MaxAge >= 0 {
		t.Errorf("logout = %d, cookies %v", out.Code, cleared)
	}
	after := adminCall{path: "/api/search.json", headers: headers}.serve(routes)
	if after.Code != http.StatusUnauthorized {
		t.Errorf("signed-out session = %d, want 401", after.Code)
	}
}

func TestRevokingAShareRejectsItsIssuedSessionWithOldAccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery, routes := newShareGallery(t)
		old := gallery.access()
		cookie := shareCookie(t, routes)
		entered := make(chan struct{})
		release := make(chan struct{})
		done := make(chan error)
		go func() {
			done <- gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
				close(entered)
				<-release
				return revokeShare(users)
			})
		}()
		<-entered
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if gallery.sessions.user(cookie.Value) != "" {
			t.Fatal("revoked session still names a user")
		}
		if old.users[userIndex(old.users, "album")].Share == "" {
			t.Fatal("the captured access snapshot lost its share")
		}
		request := httptest.NewRequest(http.MethodPost, "/api/events", nil)
		request.RemoteAddr = remote
		request.AddCookie(cookie)
		writer := httptest.NewRecorder()
		_, allowed := old.auth.Allow(writer, request,
			gallery.sessionUser(request), http.HandlerFunc(gallery.refuse))
		if allowed || writer.Code != http.StatusUnauthorized {
			t.Errorf("captured access admits revoked session: %v, %d",
				allowed, writer.Code)
		}
		write := adminCall{
			method: http.MethodPost, path: "/api/events",
			headers: map[string]string{"Cookie": cookie.String()},
		}.serve(routes)
		if write.Code != http.StatusUnauthorized {
			t.Errorf("write with the revoked session = %d, want 401", write.Code)
		}
	})
}

type pausedCookieWriter struct {
	*httptest.ResponseRecorder
	created chan struct{}
	release chan struct{}
	// the security header wrapper reads the headers first; the cookie is the second read
	wrapped bool
}

func (writer *pausedCookieWriter) Header() http.Header {
	if !writer.wrapped {
		writer.wrapped = true
		return writer.ResponseRecorder.Header()
	}
	if writer.created != nil {
		created := writer.created
		writer.created = nil
		close(created)
		<-writer.release
	}
	return writer.ResponseRecorder.Header()
}

func TestShareSignInRacingARevokeLeavesNoSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery, routes := newShareGallery(t)
		created := make(chan struct{})
		release := make(chan struct{})
		first := &pausedCookieWriter{httptest.NewRecorder(), created, release, false}
		firstDone := make(chan struct{})
		go func() {
			request := httptest.NewRequest(http.MethodGet,
				"/auth/share/album-token", nil)
			routes.ServeHTTP(first, request)
			close(firstDone)
		}()
		<-created
		revoking := make(chan struct{})
		revoked := make(chan error)
		go func() {
			close(revoking)
			revoked <- gallery.editUsers(revokeShare)
		}()
		signingIn := make(chan struct{})
		opened := make(chan *httptest.ResponseRecorder)
		go func() {
			close(signingIn)
			opened <- adminCall{path: "/auth/share/album-token"}.serve(routes)
		}()
		<-revoking
		<-signingIn
		close(release)
		<-firstDone
		err := <-revoked
		second := <-opened
		if err != nil {
			t.Fatal(err)
		}
		cookies := first.Result().Cookies()
		if first.Code != http.StatusSeeOther || len(cookies) != 1 {
			t.Fatalf("first sign-in = %d, cookies %v", first.Code, cookies)
		}
		switch second.Code {
		case http.StatusSeeOther:
			issued := second.Result().Cookies()
			if len(issued) != 1 {
				t.Fatalf("second sign-in cookies = %v", issued)
			}
			cookies = append(cookies, issued...)
		case http.StatusNotFound:
			if len(second.Result().Cookies()) != 0 {
				t.Fatal("a refused sign-in issued a cookie")
			}
		default:
			t.Fatalf("second sign-in = %d", second.Code)
		}
		for _, cookie := range cookies {
			if cookie.Name != sessionCookie || cookie.Value == "" {
				t.Fatalf("invalid issued session cookie: %v", cookie)
			}
			if gallery.sessions.user(cookie.Value) != "" {
				t.Fatal("a racing sign-in retained its session")
			}
			write := adminCall{
				method: http.MethodPost, path: "/api/events",
				headers: map[string]string{"Cookie": cookie.String()},
			}.serve(routes)
			if write.Code != http.StatusUnauthorized {
				t.Fatalf("write with a racing session = %d, want 401", write.Code)
			}
		}
	})
}

func TestShareAndVisitorCannotMergePeopleOrBrowseUsers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(shareUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery := newGallery(t, "server:\n  auth:\n    usersFile: "+file+"\n    rules: [{allow: all}]\n    public: {filter: 'tag:wedding'}\n")
	routes := gallery.routes()
	shareHeaders := map[string]string{"Cookie": shareCookie(t, routes).String()}

	for _, test := range []struct {
		name    string
		headers map[string]string
	}{
		{"share", shareHeaders},
		{"visitor", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			merge := adminCall{
				method: http.MethodPost, path: "/api/people/merge",
				headers: test.headers,
			}.serve(routes)
			if merge.Code != http.StatusForbidden {
				t.Errorf("POST /api/people/merge = %d, want 403", merge.Code)
			}
			users := adminCall{
				path: "/api/suggest.json?browse=users", headers: test.headers,
			}.serve(routes)
			if users.Code != http.StatusBadRequest {
				t.Errorf("browse=users = %d, want 400", users.Code)
			}
			var home browsePage
			homeRes := adminCall{
				path: "/api/suggest.json?browse=home", headers: test.headers,
			}.serve(routes)
			if homeRes.Code != http.StatusOK || json.Unmarshal(homeRes.Body.Bytes(), &home) != nil {
				t.Fatalf("browse=home = %d %s", homeRes.Code, homeRes.Body)
			}
			if slices.ContainsFunc(home.Categories, func(row browseRow) bool { return row.Key == "users" }) {
				t.Errorf("home includes users category: %+v", home.Categories)
			}
		})
	}
}

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

const limitedUsers = "- {username: root, password: '{PLAIN}rootpw', admin: true}\n" +
	"- {username: alice, password: '{PLAIN}alicepw'}\n" +
	"- {username: bob, password: '{PLAIN}bobpw', filter: 'path:20240518_our-trip'}\n" +
	"- {username: album, filter: 'path:20240518_our-trip', share: album-token}\n"

// limitedGallery holds a trip of two photos: one that bob may see and one that
// he may not.
func limitedGallery(t *testing.T) (*Gallery, http.Handler) {
	t.Helper()
	directory := t.TempDir()
	photos := filepath.Join(directory, "photos")
	writeFiles(t, photos, map[string]string{
		"20240518_our-trip/a.jpg": "PHOTO", "20240518_our-trip/a.jpg.xmp": "@alice/surprise", "other/b.jpg": "OTHER",
	})
	database := filepath.Join(directory, "database.db")
	entry := func(id, name, tags string) json.RawMessage {
		return json.RawMessage(`{"id":"` + id + `","type":"image","date":"2024-05-18T00:00:00Z","tags":[` + tags +
			`],"appliedEventIds":["journey/` + searchSecondID + `"],"files":[{"index":"photos","type":"image","filename":"` + name +
			`"},{"index":"photos","type":"meta","filename":"` + name + `.xmp"}]}`)
	}
	mustReplaceDatabase(t, database, []json.RawMessage{
		entry(searchFirstID, "20240518_our-trip/a.jpg", `"beach","journey/trip/Monaco May 2024","@alice/surprise"`),
		entry(searchSecondID, "other/b.jpg", `"journey/trip/Monaco May 2024"`),
	})
	users := filepath.Join(directory, "users.yml")
	config := stateTestConfig(t, database, filepath.Join(directory, "events.db"))
	settings := string(readBytes(t, config)) +
		"sources:\n  - {dir: " + photos + ", index: photos, downloadable: true}\n" +
		"server:\n  auth:\n    usersFile: " + users + "\n    rules: [{deny: all}]\n"
	writeFiles(t, "", map[string]string{users: limitedUsers, config: settings})
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	return gallery, gallery.routes()
}

func TestALimitedUserReadsNothingAboutOtherPhotos(t *testing.T) {
	gallery, routes := limitedGallery(t)
	event := `{"type":"userAction","id":"personal","targetIds":["` + searchFirstID + `"],` +
		`"actions":[{"action":"addTag","value":"@alice/surprise"}]}`
	push := httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(event))
	push.Header.Set("Content-Type", "application/json")
	push.SetBasicAuth("alice", "alicepw")
	pushed := httptest.NewRecorder()
	if routes.ServeHTTP(pushed, push); pushed.Code != http.StatusCreated {
		t.Fatalf("push = %d %s", pushed.Code, pushed.Body)
	}
	secrets := []string{"Monaco", "@alice/surprise", searchSecondID}
	paths := []string{
		"/api/database.json", "/api/events.json", "/api/entry/" + searchFirstID, "/api/search.json",
		"/api/suggest.json", "/api/suggest.json?browse=home", "/api/suggest.json?browse=trips",
		"/api/suggest.json?browse=stories",
	}
	for name, headers := range map[string]map[string]string{
		"guest": basicHeader("bob:bobpw"), "album link": {"Cookie": shareCookie(t, routes).String()},
	} {
		for _, path := range paths {
			body := answerAs(t, routes, path, headers)
			for _, secret := range secrets {
				if strings.Contains(body, secret) {
					t.Errorf("%s: %s shows %q: %s", name, path, secret, body)
				}
			}
		}
	}
	member := answerAs(t, routes, "/api/database.json", basicHeader("alice:alicepw"))
	for _, text := range append(secrets, "appliedEventIds") {
		if !strings.Contains(member, text) {
			t.Errorf("a member does not see %q: %s", text, member)
		}
	}
	for login, want := range map[string]bool{"alice:alicepw": true, "bob:bobpw": false} {
		request := httptest.NewRequest(http.MethodGet, "/api/events/stream", nil)
		request.Header.Set("Authorization", basicHeader(login)["Authorization"])
		var shown bool
		gallery.gate(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			shown, _ = gallery.streamVisible(request, []byte(event))
		})).ServeHTTP(httptest.NewRecorder(), request)
		if shown != want {
			t.Errorf("the stream shows a personal tag to %s: %v, want %v", login, shown, want)
		}
	}
}

func TestALimitedUserDownloadsNoSidecar(t *testing.T) {
	_, routes := limitedGallery(t)
	const photo = "/api/sources/photos/20240518_our-trip/a.jpg"
	for login, want := range map[string]int{"alice:alicepw": http.StatusOK, "bob:bobpw": http.StatusNotFound} {
		headers := basicHeader(login)
		if body := answerAs(t, routes, photo, headers); body != "PHOTO" {
			t.Errorf("%s: photo = %q", login, body)
		}
		if response := (call{path: photo + ".xmp", peer: remote, headers: headers}).serve(routes); response.Code != want {
			t.Errorf("%s: sidecar = %d, want %d", login, response.Code, want)
		}
		response := adminCall{method: http.MethodPost, path: "/api/zip", login: login,
			form: url.Values{"password": {"tokavi-47"}, "id": {searchFirstID}}}.serve(routes)
		if holds := strings.Contains(response.Body.String(), "a.jpg.xmp"); response.Code != http.StatusOK || holds != (want == http.StatusOK) {
			t.Errorf("%s: ZIP = %d, with sidecar %v", login, response.Code, holds)
		}
	}
}

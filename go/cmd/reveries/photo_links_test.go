package main

import (
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
)

const photoLinksAlice, photoLinksBob = "alice:pa", "bob:pb"

func photoLinkCall(t *testing.T, server *httptest.Server, method, path, login string, form url.Values) (int, string) {
	t.Helper()
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	if login != "" {
		headers["Authorization"] = basicHeader(login)["Authorization"]
	}
	status, _, body := httpCall(t, server.Client(), method, server.URL+path, form.Encode(), headers)
	return status, string(body)
}

func createPhotoLink(t *testing.T, server *httptest.Server, login string, form url.Values) string {
	t.Helper()
	status, body := photoLinkCall(t, server, http.MethodPost, "/api/links", login, form)
	var created photoLinkAnswer
	if err := json.Unmarshal([]byte(body), &created); err != nil || status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	return created.Name
}

func TestAPhotoLinkShowsOnePhotoWithoutAnAccount(t *testing.T) {
	server := newAccessServer(t)
	form := url.Values{"photo": {aliceEntry}, "name": {"beach-sunset"}, "days": {"7"}}
	status, body := photoLinkCall(t, server, http.MethodPost, "/api/links", photoLinksAlice, form)
	var created photoLinkAnswer
	if err := json.Unmarshal([]byte(body), &created); err != nil || status != http.StatusCreated ||
		!regexp.MustCompile(`^beach-sunset-[a-z2-7]{8}$`).MatchString(created.Name) || created.URL != server.URL+"/s/"+created.Name {
		t.Fatalf("create: %d %s", status, body)
	}
	name := created.Name
	if status, _ := photoLinkCall(t, server, http.MethodGet, "/s/beach-sunset", "", nil); status != http.StatusNotFound {
		t.Errorf("the chosen name alone opens the photo: %d", status)
	}

	status, page := photoLinkCall(t, server, http.MethodGet, "/s/"+name, "", nil)
	if status != http.StatusOK || !strings.Contains(page, `property="og:image" content="`+server.URL+`/s/`+name+`/photo"`) ||
		!strings.Contains(page, `<img src="`+name+`/photo"`) {
		t.Fatalf("page: %d %.900s", status, page)
	}
	for _, private := range []string{aliceEntry, "a.jpg", "alice", "family secret", "nádraží"} {
		if strings.Contains(page, private) {
			t.Errorf("the public page names %q", private)
		}
	}
	if status, body := photoLinkCall(t, server, http.MethodGet, "/s/"+name+"/photo", "", nil); status != http.StatusOK || body != "preview-alice" {
		t.Errorf("photo: %d %q", status, body)
	}
	for _, path := range []string{"/s/" + name + "/video", "/s/other", "/s/other/photo"} {
		if status, _ := photoLinkCall(t, server, http.MethodGet, path, "", nil); status != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, status)
		}
	}

	status, body = photoLinkCall(t, server, http.MethodGet, "/api/entry/"+aliceEntry, photoLinksAlice, nil)
	if status != http.StatusOK || !strings.Contains(body, `"share":{"name":"`+name+`"`) {
		t.Errorf("list: %d %s", status, body)
	}
	form.Set("name", "")
	if status, _ := photoLinkCall(t, server, http.MethodPost, "/api/links", photoLinksAlice, form); status != http.StatusConflict {
		t.Errorf("a second link for a shared photo: %d, want 409", status)
	}
	form.Set("name", "beach-sunset")
	if status, _ := photoLinkCall(t, server, http.MethodDelete, "/api/links/"+name, photoLinksBob, nil); status != http.StatusNotFound {
		t.Errorf("bob stops alice's link through the API: %d, want 404", status)
	}
	if status, _ := photoLinkCall(t, server, http.MethodDelete, "/api/links/"+name, photoLinksAlice, nil); status != http.StatusNoContent {
		t.Errorf("stop: %d, want 204", status)
	}
	if status, _ := photoLinkCall(t, server, http.MethodGet, "/s/"+name+"/photo", "", nil); status != http.StatusNotFound {
		t.Errorf("a stopped link serves the photo: %d", status)
	}
	if status, _ := photoLinkCall(t, server, http.MethodPost, "/api/links", photoLinksAlice, form); status != http.StatusCreated {
		t.Errorf("alice cannot share the photo again: %d", status)
	}
}

func TestAPhotoLinkRefusesWhatItsCreatorMayNotShare(t *testing.T) {
	server := newAccessServer(t)
	valid := url.Values{"photo": {aliceEntry}, "name": {"mine"}, "days": {"7"}}
	if status, body := photoLinkCall(t, server, http.MethodPost, "/api/links", photoLinksAlice, valid); status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	for label, test := range map[string]struct {
		login, key, value string
		status            int
	}{
		"another user's photo": {photoLinksAlice, "photo", bobEntry, http.StatusNotFound},
		"an unknown photo":     {photoLinksAlice, "photo", strings.Repeat("c", 40), http.StatusNotFound},
		"a bad name":           {photoLinksAlice, "name", "My Photo", http.StatusBadRequest},
		"no lifetime":          {photoLinksAlice, "days", "0", http.StatusBadRequest},
		"a guest":              {"", "name", "guest", http.StatusUnauthorized},
	} {
		form := url.Values{"photo": {aliceEntry}, "name": {"next"}, "days": {"7"}}
		form.Set(test.key, test.value)
		if status, body := photoLinkCall(t, server, http.MethodPost, "/api/links", test.login, form); status != test.status {
			t.Errorf("%s: %d %s, want %d", label, status, body, test.status)
		}
	}
}

func TestAPhotoLinkEndsWithItsCreatorsAccess(t *testing.T) {
	for label, test := range map[string]struct{ path, form string }{
		"filter":  {"/admin/users", "username=alice&filter=tag:b"},
		"account": {"/admin/users/alice/delete", ""},
	} {
		t.Run(label, func(t *testing.T) {
			server := newAccessServer(t)
			name := createPhotoLink(t, server, photoLinksAlice,
				url.Values{"photo": {aliceEntry}, "name": {"mine"}, "days": {"7"}})
			if status, _ := photoLinkCall(t, server, http.MethodGet, "/s/"+name+"/photo", "", nil); status != http.StatusOK {
				t.Fatalf("before: %d", status)
			}
			form, _ := url.ParseQuery(test.form)
			photoLinkCall(t, server, http.MethodPost, test.path, photoLinksBob, form)
			for _, path := range []string{"/s/" + name, "/s/" + name + "/photo"} {
				if status, _ := photoLinkCall(t, server, http.MethodGet, path, "", nil); status != http.StatusNotFound {
					t.Errorf("GET %s = %d after alice lost the photo", path, status)
				}
			}
		})
	}
}

func TestHidingAPhotoClosesItsPublicLink(t *testing.T) {
	server := newAccessServer(t)
	form := url.Values{"photo": {bobEntry}, "name": {"mine"}, "days": {"7"}}
	name := createPhotoLink(t, server, photoLinksBob, form)
	headers := basicHeader(photoLinksBob)
	headers["Content-Type"] = "application/json"
	body := `{"type":"userAction","id":"hide-1","targetIds":["` + bobEntry + `"],"actions":[{"action":"addTag","value":"hidden"}]}`
	if status, _, answer := httpCall(t, server.Client(), http.MethodPost, server.URL+"/api/events", body, headers); status != http.StatusCreated {
		t.Fatalf("hide = %d %s", status, answer)
	}
	for _, path := range []string{"/s/" + name, "/s/" + name + "/photo"} {
		if status, _ := photoLinkCall(t, server, http.MethodGet, path, "", nil); status != http.StatusNotFound {
			t.Errorf("GET %s = %d after the admin hid the photo", path, status)
		}
	}
	if status, answer := photoLinkCall(t, server, http.MethodPost, "/api/links", photoLinksBob, form); status != http.StatusConflict || !strings.Contains(answer, "hidden") {
		t.Errorf("a link to a hidden photo = %d %s", status, answer)
	}
}

func TestPhotoLinksPersistAndExpire(t *testing.T) {
	gallery, file := newUsersGallery(t, `users:
- {username: root, password: '{PLAIN}rootpw', admin: true}
invites: []
links:
- {name: old, photo: e268dbb03b404267f39cec9de368d0d5700e8075, user: root, expires: 2000-01-01T00:00:00Z}
- {name: live, photo: e268dbb03b404267f39cec9de368d0d5700e8075, user: root, expires: 2999-01-01T00:00:00Z}
`)
	routes := gallery.routes()
	if got := (adminCall{path: "/s/old"}).serve(routes).Code; got != http.StatusNotFound {
		t.Errorf("an expired link answers %d", got)
	}
	if got := (adminCall{path: "/s/live"}).serve(routes).Code; got != http.StatusOK {
		t.Errorf("a live link answers %d", got)
	}
	stopped := adminCall{method: http.MethodDelete, path: "/api/links/live", login: "root:rootpw"}.serve(routes)
	if stopped.Code != http.StatusNoContent {
		t.Fatalf("stop: %d %s", stopped.Code, stopped.Body)
	}
	reused := postAs("root:rootpw", "/api/links", url.Values{
		"photo": {"e268dbb03b404267f39cec9de368d0d5700e8075"}, "name": {"old"}, "days": {"1"},
	}).serve(routes)
	if reused.Code != http.StatusCreated {
		t.Fatalf("a photo cannot be shared again after its link ended: %d %s", reused.Code, reused.Body)
	}
	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := readUsersFile(file)
	if err != nil || len(snapshot.Links) != 3 || snapshot.validate() != nil {
		t.Errorf("users file: %v %s", err, saved)
	}
}

func TestAdminStopsAnyPhotoLink(t *testing.T) {
	server := newAccessServer(t)
	name := createPhotoLink(t, server, photoLinksAlice,
		url.Values{"photo": {aliceEntry}, "name": {"mine"}, "days": {"7"}})
	if _, page := photoLinkCall(t, server, http.MethodGet, "/admin/links/"+name, photoLinksBob, nil); !strings.Contains(page, server.URL+"/s/"+name) ||
		!strings.Contains(page, "<h1>a.jpg</h1>") || !strings.Contains(page, "<dd>alice</dd>") {
		t.Fatalf("the admin page does not describe the link: %s", page[strings.Index(page, "<h1>"):][:200])
	}
	if status, _ := photoLinkCall(t, server, http.MethodPost, "/admin/links/"+name+"/stop", photoLinksAlice, url.Values{}); status != http.StatusForbidden {
		t.Errorf("a member stops a link through Admin: %d", status)
	}
	photoLinkCall(t, server, http.MethodPost, "/admin/links/"+name+"/stop", photoLinksBob, url.Values{})
	if status, _ := photoLinkCall(t, server, http.MethodGet, "/s/"+name, "", nil); status != http.StatusNotFound {
		t.Errorf("the stopped link answers %d", status)
	}
}

func TestAStillWithAVideoSharesOnlyTheStill(t *testing.T) {
	still := &query.Entry{Fields: map[string]any{"type": "image",
		"previews": []any{"a-image-preview-320.jpg", "b-video-preview-720.mp4"}}}
	if video := sharedVideo(still); video != "" {
		t.Errorf("a still shares %q", video)
	}
	still.Fields["type"] = "video"
	if video := sharedVideo(still); video != "b-video-preview-720.mp4" {
		t.Errorf("a video shares %q", video)
	}
}

func TestAnAlbumVisitorDoesNotSeeTheMembersPhotoLink(t *testing.T) {
	server := newAccessServer(t)
	name := createPhotoLink(t, server, photoLinksAlice,
		url.Values{"photo": {aliceEntry}, "name": {"mine"}, "days": {"7"}})
	photoLinkCall(t, server, http.MethodPost, "/admin/users/alice/share", photoLinksBob, url.Values{})
	_, page := photoLinkCall(t, server, http.MethodGet, "/admin/users/alice", photoLinksBob, nil)
	_, rest, _ := strings.Cut(page, "/auth/share/")
	token, _, _ := strings.Cut(rest, `"`)
	client := *server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	opened, err := client.Get(server.URL + "/auth/share/" + token)
	if err != nil {
		t.Fatal(err)
	}
	_ = opened.Body.Close()
	request, _ := http.NewRequest(http.MethodGet, server.URL+"/api/entry/"+aliceEntry, nil)
	for _, cookie := range opened.Cookies() {
		request.AddCookie(cookie)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || strings.Contains(string(body), "/s/"+name) {
		t.Errorf("an album visitor gets %d %s", response.StatusCode, body)
	}
}

func changePhotoLink(t *testing.T, server *httptest.Server, name, login string, form url.Values) (int, photoLinkAnswer) {
	t.Helper()
	status, body := photoLinkCall(t, server, http.MethodPost, "/api/links/"+name, login, form)
	var changed photoLinkAnswer
	if status == http.StatusOK {
		if err := json.Unmarshal([]byte(body), &changed); err != nil {
			t.Fatalf("change: %s", body)
		}
	}
	return status, changed
}

func opens(t *testing.T, server *httptest.Server, name string) bool {
	t.Helper()
	status, _ := photoLinkCall(t, server, http.MethodGet, "/s/"+name+"/photo", "", nil)
	return status == http.StatusOK
}

func TestAPhotoLinkMadeWithNothingChosenWorksForEver(t *testing.T) {
	server := newAccessServer(t)
	status, body := photoLinkCall(t, server, http.MethodPost, "/api/links", photoLinksAlice, url.Values{"photo": {aliceEntry}})
	var created photoLinkAnswer
	if err := json.Unmarshal([]byte(body), &created); err != nil || status != http.StatusCreated ||
		!regexp.MustCompile(`^[a-z2-7]{16}$`).MatchString(created.Name) || strings.Contains(body, "expires") {
		t.Fatalf("create: %d %s", status, body)
	}
	if !opens(t, server, created.Name) {
		t.Error("the link does not open")
	}
	if _, page := photoLinkCall(t, server, http.MethodGet, "/admin/links", photoLinksBob, nil); !strings.Contains(page, "<span>For ever</span>") {
		t.Errorf("the admin list does not say for ever: %.900s", page)
	}
}

// The end and the name of a link change in place: the same link gets another
// address, and the old one stops.
func TestAPhotoLinkGetsAnotherEndAndName(t *testing.T) {
	server := newAccessServer(t)
	first := createPhotoLink(t, server, photoLinksAlice, url.Values{"photo": {aliceEntry}})

	status, changed := changePhotoLink(t, server, first, photoLinksAlice, url.Values{"days": {"30"}})
	if left := time.Until(changed.Expires); status != http.StatusOK || changed.Name != first ||
		left < 29*24*time.Hour || left > 30*24*time.Hour {
		t.Fatalf("30 days: %d %+v", status, changed)
	}
	if status, changed = changePhotoLink(t, server, first, photoLinksAlice, url.Values{"days": {"forever"}}); status != http.StatusOK || !changed.Expires.IsZero() {
		t.Fatalf("for ever: %d %+v", status, changed)
	}

	status, changed = changePhotoLink(t, server, first, photoLinksAlice, url.Values{"name": {"summer"}})
	if status != http.StatusOK || !regexp.MustCompile(`^summer-[a-z2-7]{8}$`).MatchString(changed.Name) || !changed.Expires.IsZero() {
		t.Fatalf("name: %d %+v", status, changed)
	}
	for name, want := range map[string]bool{changed.Name: true, first: false, "summer": false} {
		if opens(t, server, name) != want {
			t.Errorf("%s opens = %t, want %t", name, !want, want)
		}
	}
	// Whoever had a named address cannot work out the next one.
	_, again := changePhotoLink(t, server, changed.Name, photoLinksAlice, url.Values{"name": {"winter"}})
	if _, ending, _ := strings.Cut(changed.Name, "-"); strings.HasSuffix(again.Name, ending) {
		t.Errorf("the next address %s keeps the ending of %s", again.Name, changed.Name)
	}
	for label, form := range map[string]url.Values{
		"no days": {"days": {"0"}}, "a bad name": {"name": {"My Photo"}},
	} {
		if status, _ := changePhotoLink(t, server, again.Name, photoLinksAlice, form); status != http.StatusBadRequest {
			t.Errorf("%s: %d", label, status)
		}
	}
}

func TestAPhotoLinkIsChangedByItsOwnerOrAnAdmin(t *testing.T) {
	server := newAccessServer(t)
	mine := createPhotoLink(t, server, photoLinksAlice, url.Values{"photo": {aliceEntry}})
	his := createPhotoLink(t, server, photoLinksBob, url.Values{"photo": {bobEntry}})
	for label, test := range map[string]struct {
		link, login string
		status      int
	}{
		"a guest":                   {mine, "", http.StatusUnauthorized},
		"a member, another's link":  {his, photoLinksAlice, http.StatusNotFound},
		"an admin, a member's link": {mine, photoLinksBob, http.StatusOK},
	} {
		if status, _ := changePhotoLink(t, server, test.link, test.login, url.Values{"days": {"7"}}); status != test.status {
			t.Errorf("%s: %d, want %d", label, status, test.status)
		}
	}
	photoLinkCall(t, server, http.MethodDelete, "/api/links/"+mine, photoLinksAlice, nil)
	if status, _ := changePhotoLink(t, server, mine, photoLinksAlice, url.Values{"days": {"forever"}}); status != http.StatusNotFound || opens(t, server, mine) {
		t.Errorf("a stopped link comes back: %d", status)
	}
}

// A file may leave the end of a link out. What is written back has one, because
// the version before this one stops at a link without.
func TestALinkWithoutAnEndWorksForEverAndIsWrittenWithOne(t *testing.T) {
	gallery, file := newUsersGallery(t, `users:
- {username: root, password: '{PLAIN}rootpw', admin: true}
links:
- {name: ever, photo: e268dbb03b404267f39cec9de368d0d5700e8075, user: root}
- {name: old, photo: e268dbb03b404267f39cec9de368d0d5700e8075, user: root, expires: 2000-01-01T00:00:00Z}
`)
	routes := gallery.routes()
	for path, want := range map[string]int{"/s/ever": http.StatusOK, "/s/old": http.StatusNotFound} {
		if got := (adminCall{path: path}).serve(routes).Code; got != want {
			t.Errorf("GET %s = %d, want %d", path, got, want)
		}
	}
	changed := postAs("root:rootpw", "/api/links/ever", url.Values{"name": {"mine"}}).serve(routes)
	if changed.Code != http.StatusOK {
		t.Fatalf("change: %d %s", changed.Code, changed.Body)
	}
	saved := string(readBytes(t, file))
	snapshot, err := readUsersFile(file)
	if err != nil || strings.Count(saved, "expires:") != 2 || len(snapshot.Links) != 2 ||
		!isForEver(snapshot.Links[0].Expires) || snapshot.Links[1].Expires.Year() != 2000 {
		t.Errorf("users file: %v %s", err, saved)
	}
}

func TestAnInviteCanBeMadeForEver(t *testing.T) {
	rig := newOAuthRig(t, rootUsers)
	form := url.Values{"days": {"forever"}, "maxUses": {"5"}, "all": {"1"}}
	created := postAs("root:rootpw", "/admin/invites", form).serve(rig.routes)
	invites := rig.gallery.access().invites
	if created.Code != http.StatusSeeOther || len(invites) != 1 || !isForEver(invites[0].Expires) || invites[0].MaxUses != 5 {
		t.Fatalf("create: %d %+v", created.Code, invites)
	}
	page := html.UnescapeString(getPage(rig.routes, "/admin/invites/"+invites[0].Token, "root:rootpw"))
	if !strings.Contains(page, "<dd>For ever</dd>") || !strings.Contains(page, "The%20link%20has%20no%20end%20date.") {
		t.Errorf("page: %s", page)
	}
	// Nothing chosen is the short invite for one person.
	form2 := getPage(rig.routes, "/admin/create-invite", "root:rootpw")
	for _, want := range []string{`value="7" checked`, `name="maxUses" min="1" value="1"`, "https://h/reveries/join/"} {
		if !strings.Contains(form2, want) {
			t.Errorf("the form lacks %q", want)
		}
	}
}

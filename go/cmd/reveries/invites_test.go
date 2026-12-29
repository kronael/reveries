package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func filterOf(user userConfig) string {
	if user.Filter == nil {
		return "everything"
	}
	return *user.Filter
}

func TestAnInviteAddsToWhatAUserSees(t *testing.T) {
	text := func(value string) *string { return &value }
	for _, test := range []struct {
		name         string
		held, filter *string
		admin        bool
		want         string
	}{
		{"another album", text("index=a not tag:b"), text("tag:c or tag:d"), false, "(index=a not tag:b) or (tag:c or tag:d)"},
		{"the third album", text("(tag:a) or (tag:b)"), text("tag:c"), false, "((tag:a) or (tag:b)) or (tag:c)"},
		{"everything", text("tag:a"), nil, false, "everything"},
		{"admin rights", text("tag:a"), text("tag:a"), true, "tag:a"},
		{"nothing: the same", text("tag:a"), text("tag:a"), false, ""},
		{"nothing: the first again", text("((tag:a) or (tag:b)) or (tag:c)"), text("tag:a"), false, ""},
		{"nothing: the last again", text("((tag:a) or (tag:b)) or (tag:c)"), text("tag:c"), false, ""},
		{"nothing: sees all", nil, text("tag:c"), false, ""},
		{"what the filter shuts out", text("index=a not (tag:c)"), text("tag:c"), false, "(index=a not (tag:c)) or (tag:c)"},
	} {
		user, invite := userConfig{Username: "bob", Filter: test.held}, inviteConfig{Filter: test.filter, Admin: test.admin}
		if invite.adds(user) != (test.want != "") {
			t.Errorf("%s: adds = %v", test.name, invite.adds(user))
			continue
		}
		if test.want == "" {
			continue
		}
		if err := invite.extend(&user); err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if filterOf(user) != test.want || user.Admin != test.admin {
			t.Errorf("%s: %q admin %v, want %q", test.name, filterOf(user), user.Admin, test.want)
		}
		if invite.adds(user) {
			t.Errorf("%s: the invite adds again to %q", test.name, filterOf(user))
		}
	}
}

func TestAFilterThatWouldChangeInTheUnionIsRefused(t *testing.T) {
	for _, test := range []struct{ held, filter string }{
		{"index=fam not path:'a", "tag:kids'"}, // the union would show path 'a
		{"tag:dad's", "tag:mom's"},
		{"tag:a order by date", "tag:b"},
		{"tag:a", "tag:b order by date"},
	} {
		user, invite := userConfig{Filter: &test.held}, inviteConfig{Filter: &test.filter, Admin: true}
		if err := invite.extend(&user); err == nil || *user.Filter != test.held || user.Admin {
			t.Errorf("%s + %s = %s, admin %v, %v", test.held, test.filter, *user.Filter, user.Admin, err)
		}
	}
	rig, _ := bobWithInvite(t, 1)
	for filter, want := range map[string]int{
		"tag:b order by date": http.StatusBadRequest, "tag:mom's": http.StatusBadRequest, `tag:"mom's"`: http.StatusSeeOther,
	} {
		recorder := adminCall{method: http.MethodPost, path: "/admin/invites", login: "root:rootpw",
			form: url.Values{"days": {"7"}, "maxUses": {"1"}, "filter": {filter}}}.serve(rig.routes)
		if recorder.Code != want {
			t.Errorf("an invite for %s: %d, want %d", filter, recorder.Code, want)
		}
	}
}

// bobWithInvite is a gallery in which bob sees nothing and the invite tok shows one photo.
func bobWithInvite(t *testing.T, maxUses int) (*oauthRig, string) {
	t.Helper()
	rig := newOAuthRig(t, usersWithInvite(rootUsers+"- username: bob\n  filter: id:none\n  google: g-1\n",
		"tok", time.Now().Add(time.Hour), maxUses))
	return rig, rig.gallery.sessions.start("bob")
}

func (rig *oauthRig) addInvite(token string, headers map[string]string) (status int, location string) {
	recorder := adminCall{method: http.MethodPost, path: "/auth/invite",
		form: url.Values{"invite": {token}}, headers: headers}.serve(rig.routes)
	return recorder.Code, recorder.Header().Get("Location")
}

func TestASignedInUserAddsAnInviteToTheAccount(t *testing.T) {
	rig, session := bobWithInvite(t, 1)
	before := string(readBytes(t, rig.file))
	page := adminCall{path: "/auth/sign-in?invite=tok", headers: sessionHeader(session)}.serve(rig.routes)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "You are signed in as <strong>bob</strong>") ||
		!strings.Contains(page.Body.String(), "<li>") || strings.Contains(page.Body.String(), "admin rights") {
		t.Fatalf("the invite page: %d %s", page.Code, page.Body)
	}
	if string(readBytes(t, rig.file)) != before {
		t.Fatal("looking at an invite used it")
	}

	photos := "/reveries/photos?q=id%3Ae268dbb03b"
	for range 2 { // the second tap costs nothing and shows the photos too
		if status, location := rig.addInvite("tok", sessionHeader(session)); status != http.StatusSeeOther || location != photos {
			t.Fatalf("add: status %d to %q", status, location)
		}
	}
	if used := rig.gallery.access().invites[0].Used; used != 1 {
		t.Errorf("the invite was used %d times", used)
	}
	if status, entries := databaseStatus(rig.routes, remote, session); status != http.StatusOK || entries != 1 {
		t.Errorf("bob sees status %d, %d entries, want 200 and 1", status, entries)
	}
	if bob := rig.bob(); filterOf(bob) != "(id:none) or (id:e268dbb03b)" || bob.Google != "g-1" || bob.Admin || len(rig.users()) != 2 {
		t.Errorf("bob = %+v", bob)
	}
	again := adminCall{path: "/auth/sign-in?invite=tok", headers: sessionHeader(session)}.serve(rig.routes)
	if again.Code != http.StatusSeeOther || again.Header().Get("Location") != photos {
		t.Errorf("the spent invite again: %d to %q, want the photos", again.Code, again.Header().Get("Location"))
	}
	other := adminCall{path: "/auth/sign-in?invite=tok&new=1", headers: sessionHeader(session)}.serve(rig.routes)
	if other.Code != http.StatusBadRequest {
		t.Errorf("a spent invite for somebody else: %d", other.Code)
	}
}

func TestOnlyASignedInUserExtendsAnAccount(t *testing.T) {
	rig, session := bobWithInvite(t, 1)
	before := string(readBytes(t, rig.file))
	foreign := sessionHeader(session)
	foreign["Origin"] = "https://elsewhere.example"
	foreign["Sec-Fetch-Site"] = "cross-site"
	for name, headers := range map[string]map[string]string{
		"a stranger": {}, "a wrong session": sessionHeader("nope"), "another site": foreign,
	} {
		if status, _ := rig.addInvite("tok", headers); status < http.StatusBadRequest {
			t.Errorf("%s: status %d", name, status)
		}
	}
	if err := rig.gallery.editUsersFile(func(snapshot *usersFile) error {
		snapshot.Users[userIndex(snapshot.Users, "bob")].Share = "album"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	session = rig.gallery.sessions.start("bob")
	if status, _ := rig.addInvite("tok", sessionHeader(session)); status != http.StatusBadRequest {
		t.Errorf("an album visitor: status %d", status)
	}
	page := adminCall{path: "/auth/sign-in?invite=tok", headers: sessionHeader(session)}.serve(rig.routes).Body.String()
	if !strings.Contains(page, "Join Reveries") {
		t.Errorf("an album visitor gets no way to join: %.300s", page)
	}
	if rig.gallery.access().invites[0].Used != 0 || !strings.Contains(before, "id:none") || filterOf(rig.bob()) != "id:none" {
		t.Errorf("bob = %+v", rig.bob())
	}
}

func TestAnExpiredInviteAddsNothing(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+"- username: bob\n  filter: id:none\n", "tok", time.Now().Add(-time.Hour), 1))
	session := rig.gallery.sessions.start("bob")
	if status, _ := rig.addInvite("tok", sessionHeader(session)); status != http.StatusBadRequest || filterOf(rig.bob()) != "id:none" {
		t.Errorf("status %d, bob = %+v", status, rig.bob())
	}
	page := adminCall{path: "/auth/sign-in?invite=tok", headers: sessionHeader(session)}.serve(rig.routes)
	if page.Code != http.StatusBadRequest {
		t.Errorf("the page of an expired invite: %d", page.Code)
	}
}

// A person whose Google account is known signs in with the invite open.
func TestAKnownAccountKeepsTheInviteThroughTheSignIn(t *testing.T) {
	rig, _ := bobWithInvite(t, 1)
	recorder := rig.signIn("google", "tok")
	session := cookieNamed(recorder, sessionCookie)
	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != "/reveries/join/tok" || session == nil {
		t.Fatalf("sign-in: %d to %q", recorder.Code, recorder.Header().Get("Location"))
	}
	if rig.gallery.sessions.user(session.Value) != "bob" || len(rig.users()) != 2 || rig.gallery.access().invites[0].Used != 0 {
		t.Errorf("users = %+v", rig.users())
	}
	if status, _ := rig.addInvite("tok", sessionHeader(session.Value)); status != http.StatusSeeOther {
		t.Errorf("add after the sign-in: %d", status)
	}
}

func TestAnAllPhotosInviteAndSignInLinkLandOnPhotos(t *testing.T) {
	expires := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	rig := newOAuthRig(t, "users:\n"+rootUsers+"- username: bob\n  filter: id:none\n"+
		"invites:\n- token: alltok\n  expires: "+expires+"\n  maxUses: 1\n  used: 0\n"+
		"- token: signtok\n  user: bob\n  expires: "+expires+"\n  maxUses: 1\n  used: 0\n")
	session := rig.gallery.sessions.start("bob")
	if status, location := rig.addInvite("alltok", sessionHeader(session)); status != http.StatusSeeOther || location != "/reveries/photos" {
		t.Fatalf("all-photos invite: status %d to %q, want 303 to /reveries/photos", status, location)
	}
	again := adminCall{path: "/auth/sign-in?invite=alltok", headers: sessionHeader(session)}.serve(rig.routes)
	if again.Code != http.StatusSeeOther || again.Header().Get("Location") != "/reveries/photos" {
		t.Errorf("re-opened all-photos invite: status %d to %q, want 303 to /reveries/photos", again.Code, again.Header().Get("Location"))
	}
	signedIn := rig.signIn("google", "signtok")
	if signedIn.Code != http.StatusSeeOther || signedIn.Header().Get("Location") != "/reveries/photos" {
		t.Errorf("OAuth sign-in link: status %d to %q, want 303 to /reveries/photos", signedIn.Code, signedIn.Header().Get("Location"))
	}
}

func TestInviteFromListShowsGuestTheExactPhotos(t *testing.T) {
	dir := t.TempDir()
	dbFile := filepath.Join(dir, "database.db")
	eventsFile := filepath.Join(dir, "events.db")
	usersFile := filepath.Join(dir, "users.yml")
	if err := os.WriteFile(usersFile, []byte(rootUsers+bobUsers+
		"- username: mum\n  password: '{PLAIN}mumpw'\n  admin: true\n  filter: not path:other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry := func(id, filename, date, city string, tags ...string) map[string]any {
		row := map[string]any{
			"id": id, "type": "image", "date": date, "width": 800, "height": 600,
			"previews": []string{id + "-image-preview-320.jpg"},
			"files":    []map[string]any{{"index": "photos", "filename": filename, "size": 100, "type": "image"}},
		}
		if city != "" {
			row["city"] = city
		}
		if len(tags) > 0 {
			row["tags"] = tags
		}
		return row
	}
	database := map[string]any{
		"type": "home-gallery/database@1.0", "created": "2025-01-01T00:00:00Z",
		"data": []map[string]any{
			entry("a111111111", "20240518_our-trip/a.jpg", "2024-05-18T10:00:00Z", "Prague", "person/Anna", "journey/trip/Rome"),
			entry("a222222222", "20240518_our-trip/b.jpg", "2024-05-18T11:00:00Z", ""),
			entry("b111111111", "Anna's trip/c.jpg", "2024-06-01T10:00:00Z", "", "Anna's tag"),
			entry("c111111111", `Say "hi"/d.jpg`, "2024-07-01T10:00:00Z", "", `Say "hi"`),
			entry("d111111111", "other/e.jpg", "2023-01-01T10:00:00Z", "", "hidden"),
			entry("e111111111", "other/f.jpg", "2024-08-01T10:00:00Z", ""),
		},
	}
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	if err := json.NewEncoder(gz).Encode(database); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbFile, compressed.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	webDir := filepath.Join(dir, "web")
	if err := os.MkdirAll(webDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webDir)
	configFile := filepath.Join(dir, "reveries.config.yml")
	cfg := "storage:\n  dir: " + dir + "\ndatabase:\n  file: " + dbFile + "\nevents:\n  file: " + eventsFile + "\n" +
		"extractor:\n  apiServer:\n    url: \"\"\n" +
		"server:\n  publicUrl: https://h/reveries/\n  auth:\n    usersFile: " + usersFile + "\n" +
		"    google: {clientId: gid, clientSecret: gsecret}\n"
	if err := os.WriteFile(configFile, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	fake := newFakeProvider(t)
	gallery, err := loadGallery(configFile)
	if err != nil {
		t.Fatalf("loadGallery: %v", err)
	}
	routes := gallery.routes()
	rig := &oauthRig{t: t, fake: fake, gallery: gallery, routes: routes, file: usersFile}

	// Admin writes a shared tag ("wedding") and a personal tag ("@root/picks") via events.
	for index, ev := range []struct{ id, target, tag string }{
		{"ev-shared-1", "a222222222", "wedding"},
		{"ev-shared-2", "e111111111", "wedding"},
		{"ev-personal-1", "e111111111", "@root/picks"},
	} {
		body := `{"type":"userAction","id":"` + ev.id + `","targetIds":["` + ev.target + `"],"actions":[{"action":"addTag","value":"` + ev.tag + `"}]}`
		request := httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(body))
		request.RemoteAddr = remote
		request.Header.Set("Content-Type", "application/json")
		request.SetBasicAuth("root", "rootpw")
		recorder := httptest.NewRecorder()
		routes.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusCreated {
			t.Fatalf("event %d (%s): status %d %s", index, ev.tag, recorder.Code, recorder.Body)
		}
	}

	searchIDs := func(login, token, q string) searchPage {
		t.Helper()
		headers := map[string]string{}
		if token != "" {
			headers = sessionHeader(token)
		}
		rec := adminCall{path: "/api/search.json?q=" + url.QueryEscape(q), login: login, headers: headers}.serve(routes)
		if rec.Code != http.StatusOK {
			t.Fatalf("search %q: status %d %s", q, rec.Code, rec.Body)
		}
		var page searchPage
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	idsOf := func(page searchPage) []string {
		ids := make([]string, len(page.Items))
		for index, item := range page.Items {
			ids[index] = item.ID
		}
		slices.Sort(ids)
		return ids
	}

	filterInput := regexp.MustCompile(`<input[^>]*name="filter"[^>]*value="([^"]*)"`)
	cases := []struct {
		name      string
		query     string
		wantText  string
		wantIDs   []string
		wantTagOn string // if non-empty, guest must also see this tag on returned items
	}{
		{"folder with order", "path:20240518_our-trip order by filename desc", "path:20240518_our-trip", []string{"a111111111", "a222222222"}, ""},
		{"shared tag", "tag:wedding", "tag:wedding", []string{"a222222222", "e111111111"}, "wedding"},
		{"personal tag", `tag:"@root/picks"`, `tag:"@root/picks"`, []string{"e111111111"}, ""},
		{"folder with apostrophe", `path:"Anna's trip" order by date asc`, `path:"Anna's trip"`, []string{"b111111111"}, ""},
		{"tag with apostrophe", `tag:"Anna's tag"`, `tag:"Anna's tag"`, []string{"b111111111"}, "Anna's tag"},
		{"folder with double quote", `path:'Say "hi"'`, `path:'Say "hi"'`, []string{"c111111111"}, ""},
		{"tag with double quote", `tag:'Say "hi"'`, `tag:'Say "hi"'`, []string{"c111111111"}, `Say "hi"`},
		{"named person", `tag:"person/Anna"`, `tag:"person/Anna"`, []string{"a111111111"}, ""},
		{"place", `city:"Prague"`, `city:"Prague"`, []string{"a111111111"}, ""},
		{"place in a year", `(city:"Prague") (year:2024)`, `(city:"Prague") (year:2024)`, []string{"a111111111"}, ""},
		{"year", "year:2024", "year:2024", []string{"a111111111", "a222222222", "b111111111", "c111111111", "e111111111"}, ""},
	}

	for index, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			adminPage := searchIDs("root:rootpw", "", tc.query)
			if adminPage.InviteFilter != tc.wantText {
				t.Fatalf("inviteFilter for %q = %q, want %q", tc.query, adminPage.InviteFilter, tc.wantText)
			}
			if got := idsOf(adminPage); !slices.Equal(got, tc.wantIDs) {
				t.Fatalf("admin list %q = %v, want %v", tc.query, got, tc.wantIDs)
			}
			// Non-admin must never receive inviteFilter.
			if bobPage := searchIDs("bob:bobpw", "", tc.query); bobPage.InviteFilter != "" {
				t.Fatalf("non-admin got inviteFilter %q", bobPage.InviteFilter)
			}
			// Pre-filled /admin/create-invite carries the exact filter text.
			formPage := getPage(routes, "/admin/create-invite?filter="+url.QueryEscape(adminPage.InviteFilter), "root:rootpw")
			match := filterInput.FindStringSubmatch(formPage)
			if len(match) != 2 || html.UnescapeString(match[1]) != tc.wantText {
				t.Fatalf("create-invite filter input = %v, want %q", match, tc.wantText)
			}
			// Submitting the form stores that exact filter on the invite.
			created := postAs("root:rootpw", "/admin/invites", url.Values{
				"days": {"7"}, "maxUses": {"1"}, "filter": {html.UnescapeString(match[1])},
			}).serve(routes)
			if created.Code != http.StatusSeeOther {
				t.Fatalf("create invite: status %d %s", created.Code, created.Body)
			}
			invites := gallery.access().invites
			invite := invites[len(invites)-1]
			if invite.Filter == nil || *invite.Filter != tc.wantText {
				t.Fatalf("stored invite filter = %v, want %q", invite.Filter, tc.wantText)
			}
			// Invited guest joins and sees the exact same photos.
			fake.answer("google", fakeAnswer{tokenStatus: http.StatusOK, identityBody: `{"sub":"guest-` + string(rune('a'+index)) + `"}`})
			joined := rig.signIn("google", invite.Token)
			cookie := cookieNamed(joined, sessionCookie)
			if joined.Code != http.StatusSeeOther || cookie == nil {
				t.Fatalf("guest join: status %d", joined.Code)
			}
			guestPage := searchIDs("", cookie.Value, "")
			if got := idsOf(guestPage); !slices.Equal(got, idsOf(adminPage)) {
				t.Errorf("guest sees %v, want %v", got, idsOf(adminPage))
			}
			if tc.wantTagOn != "" {
				for _, item := range guestPage.Items {
					if !slices.Contains(item.Tags, tc.wantTagOn) {
						t.Errorf("guest item %s tags = %v, want %q", item.ID, item.Tags, tc.wantTagOn)
					}
				}
			}
		})
	}

	// The photos that a filter hides from an admin would show to the guest.
	if page := searchIDs("mum:mumpw", "", "year:2024"); page.InviteFilter != "" || len(page.Items) != 4 {
		t.Errorf("an admin with a filter got inviteFilter %q for %d photos, want none for 4", page.InviteFilter, len(page.Items))
	}

	// Lists that are no plain rule offer no invite.
	for _, excluded := range []string{
		"",
		"order by date asc",
		`path:"Trash"`,
		"story:2024-05",
		"similar:a111111111",
		"face:a111111111.0",
		"person:merge1",
		"beach",
		`"red boat"`,
		"tag:wedding beach",
		"tag:hidden",
		"tag:mom's",
		`tag:"journey/trip/Rome"`,
		"path:trash/old",
		"tag:wedding or tag:beach",
		"not tag:wedding",
	} {
		page := searchIDs("root:rootpw", "", excluded)
		if page.InviteFilter != "" {
			t.Errorf("excluded query %q got inviteFilter %q, want empty", excluded, page.InviteFilter)
		}
	}

	// Confirm why tag:hidden is excluded: a non-admin guest with filter tag:hidden sees 0 photos.
	created := postAs("root:rootpw", "/admin/invites", url.Values{
		"days": {"7"}, "maxUses": {"1"}, "filter": {"tag:hidden"},
	}).serve(routes)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create hidden invite: status %d", created.Code)
	}
	hiddenInvite := gallery.access().invites[len(gallery.access().invites)-1]
	fake.answer("google", fakeAnswer{tokenStatus: http.StatusOK, identityBody: `{"sub":"guest-hidden"}`})
	hiddenCookie := cookieNamed(rig.signIn("google", hiddenInvite.Token), sessionCookie)
	if hiddenPage := searchIDs("", hiddenCookie.Value, ""); len(hiddenPage.Items) != 0 {
		t.Errorf("non-admin guest with tag:hidden saw %d photos, want 0", len(hiddenPage.Items))
	}
}

package main

import (
	"net/http"
	"net/url"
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

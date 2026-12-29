package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const (
	rootUsers = "- username: root\n  password: '{PLAIN}rootpw'\n  admin: true\n"
	bobUsers  = "- username: bob\n  password: '{PLAIN}bobpw'\n  filter: id:e268dbb03b\n"
)

func newUsersGallery(t *testing.T, users string) (*Gallery, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := os.WriteFile(file, []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery := newGallery(t, "server:\n  auth:\n    usersFile: "+file+
		"\n    public: {filter: 'id:0 and not id:0'}\n")
	return gallery, file
}

func visibleCount(routes http.Handler, userinfo string) (status, entries int) {
	recorder := call{
		path: "/api/database.json", peer: remote, headers: basicHeader(userinfo),
	}.serve(routes)
	var body struct{ Data []json.RawMessage }
	if recorder.Code == http.StatusOK {
		_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	}
	return recorder.Code, len(body.Data)
}

func addUser(user userConfig) func([]userConfig) ([]userConfig, error) {
	return func(users []userConfig) ([]userConfig, error) {
		return append(users, user), nil
	}
}

func text(value string) *string { return &value }

func TestTagOwner(t *testing.T) {
	for _, test := range []struct{ name, owner string }{
		{"@alice/summer", "alice"},
		{"@Alice._-09/person/Bob", "Alice._-09"},
		{"@alice/", "alice"},
		{"@" + strings.Repeat("a", 64) + "/x", strings.Repeat("a", 64)},
		{"@" + strings.Repeat("a", 65) + "/x", ""},
		{"@alice", ""}, {"@al ice/x", ""}, {"@/x", ""},
		{"@@alice/x", ""}, {"summer", ""}, {"person/Alice", ""},
		{" @alice/x", ""}, {"@alice\n/x", ""}, {"", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := tagOwner(test.name); got != test.owner {
				t.Errorf("tagOwner(%q) = %q, want %q", test.name, got, test.owner)
			}
		})
	}
}

func TestPersonalTagVisibility(t *testing.T) {
	for _, test := range []struct {
		user *userConfig
		tag  string
		want bool
	}{
		{nil, "summer", true},
		{nil, "@alice", true},
		{nil, "@alice/summer", false},
		{&userConfig{Username: "alice"}, "@alice/summer", true},
		{&userConfig{Username: "bob"}, "@alice/summer", false},
		{&userConfig{Username: "bob", Follows: []string{"alice"}}, "@alice/summer", true},
		{&userConfig{Username: "bob", Follows: []string{"Alice"}}, "@alice/summer", false},
		{&userConfig{Username: "bob", Follows: []string{"deleted"}}, "@deleted/x", true},
		{&userConfig{Username: "bob"}, "journey/trip/Monaco", true},
		{&userConfig{Username: "bob", Filter: text(" ")}, "journey/trip/Monaco", true},
		{&userConfig{Username: "bob", Filter: text("tag:beach")}, "journey/trip/Monaco", false},
		{&userConfig{Username: "bob", Filter: text("tag:beach")}, "beach", true},
	} {
		if got := test.user.canShowTag(test.tag); got != test.want {
			t.Errorf("%+v canShowTag(%q) = %v, want %v",
				test.user, test.tag, got, test.want)
		}
	}
}

func TestUsersValidateFollows(t *testing.T) {
	for _, name := range []string{"alice", "deleted", "Alice._-09", "anonymous",
		"", "al ice", "alice/bob", strings.Repeat("a", 65)} {
		users := []userConfig{{Username: "root", Admin: true, Follows: []string{name}}}
		err := validateUsers(users)
		valid := slices.Contains([]string{"alice", "deleted", "Alice._-09", "anonymous"}, name)
		if (err == nil) != valid {
			t.Errorf("follows %q: %v, valid=%v", name, err, valid)
		}
	}
}

func TestUsersRejectCaseCollisionsAtStartupAndOnSave(t *testing.T) {
	const users = rootUsers + "- username: alice\n"
	for _, name := range []string{"alice", "Alice", "ALICE"} {
		t.Run(name, func(t *testing.T) {
			gallery, file := newUsersGallery(t, users)
			before := gallery.access()
			err := gallery.editUsers(addUser(userConfig{Username: name}))
			if err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("save collision %q: %v", name, err)
			}
			if string(readBytes(t, file)) != users || gallery.access() != before {
				t.Fatal("rejected collision changed the file or access state")
			}
			if err := os.WriteFile(file,
				[]byte(users+"- username: "+name+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadUsers(gallery.config); err == nil {
				t.Fatal("users file accepted a colliding username")
			}
			config := newGalleryConfig(t, usersSettings(t,
				"- {username: alice, password: x}\n- {username: "+name+", password: x}\n"))
			if _, err := loadGallery(config); err == nil {
				t.Fatal("the start accepted a colliding username")
			}
		})
	}
}

func TestTheStartRefusesAMisspelledUserKeyAndAPair(t *testing.T) {
	for users, word := range map[string]string{
		"- {username: a, pasword: s3cret}\n": "pasword",
		"- {anna: s3cret}\n":                 "anna",
	} {
		_, err := loadGallery(newGalleryConfig(t, usersSettings(t, users)))
		if err == nil || !strings.Contains(err.Error(), word) || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%q: err = %v, want one naming %s without the password", users, err, word)
		}
	}
}

func TestUsersFileHoldsEveryPasswordSchemeAndRoundTrips(t *testing.T) {
	users := []userConfig{
		{Username: "root", Password: "{PLAIN}secret", Admin: true,
			Follows: []string{"alice", "deleted"}},
		{Username: "sha", Password: "{SHA}W6ph5Mm5Pz8GgiULbPgzG37mj9g="},
		{
			Username: "salted", Filter: text("tag:family"), Name: "Sal",
			Password: "{SHA256-salted}FkcbhhcHYW0DdE9u.P9Ik9MG8ldtO0fzGB+RV186vi8PZMomsya5OWC0AEiA=",
		},
		{Username: "provider", Google: "1234567890", Facebook: "42", Picture: "abc"},
		{Username: "invited"},
		{Username: "shared", Share: "share-token", Filter: text("tag:wedding")},
	}
	file := filepath.Join(t.TempDir(), "users.yml")
	if err := writeUsersFile(file, usersFile{Users: users}); err != nil {
		t.Fatal(err)
	}
	got, err := readUsersFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Users, users) {
		t.Errorf("read back %+v, want %+v", got, users)
	}
}

func TestUsersFileWithoutShareSavesByteIdentical(t *testing.T) {
	const original = rootUsers + "- username: anna\n  filter: tag:wedding\n"
	gallery, file := newUsersGallery(t, original)
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(readBytes(t, file)); got != original {
		t.Errorf("users file changed on save:\n%s\nwant:\n%s", got, original)
	}
}

func TestUsersFileRefusesAShareUserWithAdminOrWithoutAFilter(t *testing.T) {
	for name, fields := range map[string]string{
		"admin":      "  admin: true\n  filter: tag:wedding\n",
		"no-filter":  "",
		"empty":      "  filter: ''\n",
		"whitespace": "  filter: '  '\n",
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "users.yml")
			data := rootUsers + "- username: anna\n  share: token\n" + fields
			if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			config := newGalleryConfig(t, "server:\n  auth:\n    usersFile: "+file+"\n")
			_, err := loadGallery(config)
			if err == nil || !strings.Contains(err.Error(), "anna") {
				t.Errorf("startup error = %v, want one naming anna", err)
			}
		})
	}
}

func TestUsersShareTokenReplacementEndsSessions(t *testing.T) {
	for _, after := range []string{"first", "second", ""} {
		t.Run("token="+after, func(t *testing.T) {
			gallery, _ := newUsersGallery(t, rootUsers+
				"- username: anna\n  filter: tag:wedding\n  share: first\n")
			token := gallery.sessions.start("anna")
			routes := gallery.routes()
			err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
				users[1].Share = after
				return users, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			want := http.StatusUnauthorized
			if after == "first" {
				want = http.StatusOK
			}
			got := adminCall{
				path: "/api/database.json", headers: sessionHeader(token),
			}.serve(routes).Code
			if got != want {
				t.Errorf("session after token %q: status %d, want %d", after, got, want)
			}
		})
	}
}

func TestAUsersFileNamesItsUsersAndThePasswordsStillMatch(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	if status, entries := visibleCount(routes, "root:rootpw"); status != 200 || entries != 16 {
		t.Errorf("root: status %d, %d entries, want 200 and 16", status, entries)
	}
	if status, entries := visibleCount(routes, "bob:bobpw"); status != 200 || entries != 1 {
		t.Errorf("bob: status %d, %d entries, want 200 and 1", status, entries)
	}
	if status, _ := visibleCount(routes, "bob:wrong"); status != 401 {
		t.Errorf("wrong password: status %d, want 401", status)
	}
	if !gallery.access().gated {
		t.Error("a gallery with users is not gated")
	}
}

func TestAMissingUsersFileIsAStartupError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "gone.yml")
	config := newGalleryConfig(t, "server:\n  auth:\n    usersFile: "+file+"\n")
	_, err := loadGallery(config)
	if err == nil || !strings.Contains(err.Error(), "server.auth.usersFile") {
		t.Errorf("err = %v, want one naming server.auth.usersFile", err)
	}
}

func TestAUsersFileWithNoAdminOrNoUserIsAStartupError(t *testing.T) {
	for label, users := range map[string]string{
		"no admin":  bobUsers,
		"no user":   "",
		"anonymous": "- username: anonymous\n  password: x\n  admin: true\n",
	} {
		file := filepath.Join(t.TempDir(), "users.yml")
		if err := os.WriteFile(file, []byte(users), 0o600); err != nil {
			t.Fatal(err)
		}
		config := newGalleryConfig(t, "server:\n  auth:\n    usersFile: "+file+"\n")
		if _, err := loadGallery(config); err == nil {
			t.Errorf("%s: the gallery started", label)
		}
	}
}

func TestAUsersFileErrorHidesThePassword(t *testing.T) {
	for written, advice := range map[string]string{
		" *s3cret": "in quotes", " !!int s3cret": "in quotes", "s3cret": "a space after",
	} {
		file := filepath.Join(t.TempDir(), "users.yml")
		users := "- {username: anna, admin: true, password:" + written + "}\n"
		if err := os.WriteFile(file, []byte(users), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := loadGallery(newGalleryConfig(t, "server:\n  auth:\n    usersFile: "+file+"\n"))
		if err == nil {
			t.Fatalf("%s: the gallery started", written)
		}
		message := err.Error()
		if !strings.Contains(message, file) || !strings.Contains(message, advice) ||
			strings.Contains(message, "s3c") {
			t.Errorf("%s: %q, want the file, what to write and no password", written, message)
		}
	}
}

func TestAUsersFileRefusesAKeyNobodyReads(t *testing.T) {
	file := filepath.Join(t.TempDir(), "users.yml")
	unknown := rootUsers + "  nickname: r\n"
	if err := os.WriteFile(file, []byte(unknown), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readUsersFile(file); err == nil {
		t.Error("an unknown key was accepted")
	}
}

func TestASaveTakesEffectOnTheNextRequestWithoutARestart(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()

	carol := userConfig{Username: "carol", Password: "{PLAIN}carolpw", Filter: text("id:403eb372e8")}
	if status, _ := visibleCount(routes, "carol:carolpw"); status != 401 {
		t.Fatalf("carol before her save: status %d, want 401", status)
	}
	if err := gallery.editUsers(addUser(carol)); err != nil {
		t.Fatal(err)
	}
	if status, entries := visibleCount(routes, "carol:carolpw"); status != 200 || entries != 1 {
		t.Errorf("carol after: status %d, %d entries, want 200 and 1", status, entries)
	}

	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		users[1].Filter = text("id:4fe24e1a25")
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := call{
		path: "/api/database.json", peer: remote, headers: basicHeader("bob:bobpw"),
	}.serve(routes)
	if !strings.Contains(recorder.Body.String(), "4fe24e1a25") ||
		strings.Contains(recorder.Body.String(), "e268dbb03b") {
		t.Errorf("bob's changed filter did not apply: %.200s", recorder.Body)
	}

	err = gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		return users[:1], nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := visibleCount(routes, "bob:bobpw"); status != 401 {
		t.Errorf("removed bob: status %d, want 401", status)
	}
	if status, _ := visibleCount(routes, "carol:carolpw"); status != 401 {
		t.Errorf("removed carol: status %d, want 401", status)
	}
}

func TestASaveWritesAPasswordTheGateAccepts(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers)
	routes := gallery.routes()
	hashed := server.HashPassword("typed on the admin page")
	err := gallery.editUsers(addUser(userConfig{Username: "dana", Password: hashed}))
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := visibleCount(routes, "dana:typed on the admin page"); status != 200 {
		t.Errorf("dana: status %d, want 200", status)
	}
	if status, _ := visibleCount(routes, "dana:other"); status != 401 {
		t.Errorf("dana with another password: status %d, want 401", status)
	}
	snapshot, err := readUsersFile(file)
	users := snapshot.Users
	if err != nil || len(users) != 2 || users[1].Password != hashed {
		t.Errorf("file holds %+v, %v", users, err)
	}
}

func TestARefusedSaveChangesNeitherTheFileNorTheState(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers+bobUsers)
	routes := gallery.routes()
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	state := gallery.access()

	for label, edit := range map[string]func([]userConfig) ([]userConfig, error){
		"no admin": func(users []userConfig) ([]userConfig, error) {
			users[0].Admin = false
			return users, nil
		},
		"no user":             func([]userConfig) ([]userConfig, error) { return nil, nil },
		"a space in the name": addUser(userConfig{Username: "a b", Password: "x"}),
		"a colon in the name": addUser(userConfig{Username: "a:b", Password: "x"}),
		"an empty name":       addUser(userConfig{Password: "x"}),
		"too long a name": addUser(userConfig{
			Username: strings.Repeat("a", 65), Password: "x",
		}),
		"anonymous":    addUser(userConfig{Username: "anonymous", Password: "x"}),
		"a name twice": addUser(userConfig{Username: "bob", Password: "x"}),
		"a filter nothing serves": addUser(userConfig{
			Username: "eve", Password: "x", Filter: text("tag in (x)"),
		}),
		"a filter that does not parse": addUser(userConfig{
			Username: "eve", Password: "x", Filter: text("tag:("),
		}),
		"the edit's own error": func([]userConfig) ([]userConfig, error) {
			return nil, fmt.Errorf("refused")
		},
	} {
		if err := gallery.editUsers(edit); err == nil {
			t.Errorf("%s: the save was accepted", label)
		}
		after, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Errorf("%s: the file changed:\n%s", label, after)
		}
		if gallery.access() != state {
			t.Errorf("%s: the access state was swapped", label)
		}
	}
	if status, entries := visibleCount(routes, "bob:bobpw"); status != 200 || entries != 1 {
		t.Errorf("bob after the refusals: status %d, %d entries", status, entries)
	}
	entries, err := os.ReadDir(filepath.Dir(file))
	if err != nil || len(entries) != 1 {
		t.Errorf("directory holds %v, %v: a temporary file stayed", entries, err)
	}
}

func TestConcurrentSavesLeaveAFileThatParses(t *testing.T) {
	gallery, file := newUsersGallery(t, rootUsers)
	const writers = 20
	var group sync.WaitGroup
	for index := range writers {
		group.Add(1)
		go func() {
			defer group.Done()
			user := userConfig{Username: fmt.Sprintf("u%02d", index), Password: "x"}
			if err := gallery.editUsers(addUser(user)); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	snapshot, err := readUsersFile(file)
	users := snapshot.Users
	if err != nil {
		t.Fatal(err)
	}
	if err := validateUsers(users); err != nil || len(users) != writers+1 {
		t.Errorf("%d users after %d saves, %v", len(users), writers, err)
	}
	if got := len(gallery.access().users); got != writers+1 {
		t.Errorf("state holds %d users, want %d", got, writers+1)
	}
}

func TestARequestKeepsTheAccessItWasAdmittedUnder(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	var shown []*query.Entry
	handler := gallery.gate(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
			return users[:1], nil
		})
		if err != nil {
			t.Error(err)
		}
		shown, err = gallery.query(request, gallery.loadedEntries(), "")
		if err != nil {
			t.Error(err)
		}
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = remote
	request.Header.Set("Authorization", basicHeader("bob:bobpw")["Authorization"])
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if len(shown) != 1 {
		t.Errorf("a removed user's request in flight saw %d entries, want 1", len(shown))
	}
}

func TestUsersFileMigratesLegacyInvites(t *testing.T) {
	users := rootUsers + bobUsers + "  google: g-1\n  invite: legacy\n  invited: 2026-10-18T10:00:00Z\n" +
		"- username: share\n  share: share-token\n  filter: id:e268dbb03b\n"
	rig := newOAuthRig(t, users)
	before := readBytes(t, rig.file)
	rig.refused(rig.start("google", url.Values{"invite": {"legacy"}}, nil), before, "legacy token")
	if response := rig.signIn("google", ""); cookieNamed(response, sessionCookie) == nil {
		t.Fatal("legacy Google binding failed to sign in")
	}
	shared := adminCall{path: "/auth/share/share-token"}.serve(rig.routes)
	if cookieNamed(shared, sessionCookie) == nil {
		t.Fatal("legacy share token failed to sign in")
	}
	response := postAs("bob:bobpw", "/auth/account", url.Values{"name": {"Bob"}}).serve(rig.routes)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("save: %d", response.Code)
	}
	after := string(readBytes(t, rig.file))
	if strings.Contains(after, "invite:") || strings.Contains(after, "invited:") ||
		!strings.HasPrefix(after, "- username: root") {
		t.Fatalf("expected a sequence with no legacy invite fields: %s", after)
	}
}

func TestInviteSaveFailureChangesNeitherUsersNorUses(t *testing.T) {
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 1))
	before := readBytes(t, rig.file)
	state := stateOf(t, rig.start("google", url.Values{"invite": {"tok"}}, nil))
	original := rig.file + ".original"
	if err := os.Rename(rig.file, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(rig.file, 0o700); err != nil {
		t.Fatal(err)
	}
	response := rig.finish("google", state, "c", stateCookie+"="+state)
	snapshot := rig.gallery.access()
	if response.Code != http.StatusInternalServerError || cookieNamed(response, sessionCookie) != nil ||
		len(snapshot.users) != 2 || snapshot.invites[0].Used != 0 || !bytes.Equal(before, readBytes(t, original)) {
		t.Fatalf("save failure: %d, users %d, uses %d", response.Code, len(snapshot.users), snapshot.invites[0].Used)
	}
}

func TestUsersFileRejectsMalformedInviteRecords(t *testing.T) {
	valid := usersWithInvite(rootUsers, "tok", time.Now().Add(time.Hour), 1)
	for value, replacement := range map[string]string{
		"token: tok":            "token: ''",
		"expires: ":             "expires: invalid-",
		"maxUses: 1":            "maxUses: 0",
		"    used: 0\n":         "",
		"used: 0":               "used: 2",
		"filter: id:e268dbb03b": "unknown: true",
	} {
		file := filepath.Join(t.TempDir(), "users.yml")
		if err := os.WriteFile(file, []byte(strings.Replace(valid, value, replacement, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		config := newGalleryConfig(t, "server:\n  auth:\n    usersFile: "+file+"\n")
		if _, err := loadGallery(config); err == nil {
			t.Errorf("startup accepted %q", replacement)
		}
	}
}

func TestInactiveInvitesWithObsoleteFiltersRemainRevocable(t *testing.T) {
	gallery, file := newUsersGallery(t, `users:
- username: root
  password: '{PLAIN}rootpw'
  admin: true
invites:
- token: expired
  expires: 2000-01-01T00:00:00Z
  maxUses: 1
  used: 0
  filter: 'unserved:tag'
- token: spent
  expires: 2100-01-01T00:00:00Z
  maxUses: 1
  used: 1
  filter: 'unserved:tag'
`)
	for _, token := range []string{"expired", "spent"} {
		if gallery.isInviteActive(token) {
			t.Fatalf("invite %s is active", token)
		}
		response := postAs("root:rootpw", "/admin/invites/"+token+"/revoke", nil).serve(gallery.routes())
		if response.Code != http.StatusSeeOther {
			t.Fatalf("revoke %s returned %d: %s", token, response.Code, response.Body)
		}
	}
	if len(gallery.access().invites) != 0 || strings.Contains(string(readBytes(t, file)), "unserved:tag") {
		t.Fatal("revoked invites are still present")
	}
}

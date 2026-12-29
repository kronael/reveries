package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
)

// device is a phone with one passkey. A test bends a field to play a wrong one.
type device struct {
	t      *testing.T
	key    *ecdsa.PrivateKey
	id     []byte
	user   []byte
	origin string
	host   string
	flags  byte
}

const verifiedPerson = 0x05

func newDevice(t *testing.T) *device {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &device{t: t, key: key, id: []byte(rand.Text()), origin: "https://gallery.example",
		host: "gallery.example", flags: verifiedPerson}
}

func (phone *device) answer(options *httptest.ResponseRecorder) string {
	phone.t.Helper()
	var asked struct {
		PublicKey struct {
			Challenge string
			User      *struct{ ID string }
		}
	}
	if err := json.Unmarshal(options.Body.Bytes(), &asked); err != nil {
		phone.t.Fatalf("options %d %s: %v", options.Code, options.Body, err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	kind, response := "webauthn.get", map[string]string{}
	hash := sha256.Sum256([]byte(phone.host))
	data := binary.BigEndian.AppendUint32(append(hash[:], phone.flags), 0)
	if asked.PublicKey.User != nil {
		kind = "webauthn.create"
		phone.user, _ = base64.RawURLEncoding.DecodeString(asked.PublicKey.User.ID)
		point, err := phone.key.PublicKey.Bytes()
		if err != nil {
			phone.t.Fatal(err)
		}
		public, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})
		data[32] |= 0x40
		data = binary.BigEndian.AppendUint16(append(data, make([]byte, 16)...), uint16(len(phone.id)))
		data = append(append(data, phone.id...), public...)
		attestation, _ := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": data})
		response["attestationObject"] = encode(attestation)
	}
	client, _ := json.Marshal(map[string]string{
		"type": kind, "challenge": asked.PublicKey.Challenge, "origin": phone.origin})
	response["clientDataJSON"] = encode(client)
	if asked.PublicKey.User == nil {
		clientHash := sha256.Sum256(client)
		signed := sha256.Sum256(append(data, clientHash[:]...))
		signature, err := ecdsa.SignASN1(rand.Reader, phone.key, signed[:])
		if err != nil {
			phone.t.Fatal(err)
		}
		response["authenticatorData"], response["signature"] = encode(data), encode(signature)
		response["userHandle"] = encode(phone.user)
	}
	body, _ := json.Marshal(map[string]any{
		"id": encode(phone.id), "rawId": encode(phone.id), "type": "public-key", "response": response})
	return string(body)
}

type passkeyRig struct {
	*oauthRig
}

func newPasskeyRig(t *testing.T) passkeyRig {
	t.Helper()
	rig := newOAuthRig(t, usersWithInvite(rootUsers+bobUsers, "tok", time.Now().Add(time.Hour), 1))
	gallery := newGallery(t, "server:\n  publicUrl: https://gallery.example/\n  auth: {usersFile: "+rig.file+"}\n")
	rig.gallery, rig.routes = gallery, gallery.routes()
	return passkeyRig{rig}
}

// use makes both requests of a passkey form and returns the last answer.
func (rig passkeyRig) use(phone *device, path string, form url.Values, session string) *httptest.ResponseRecorder {
	rig.t.Helper()
	options := adminCall{method: http.MethodPost, path: path, form: form,
		headers: map[string]string{"Cookie": session}}.serve(rig.routes)
	cookie := cookieNamed(options, passkeyCookie)
	if options.Code != http.StatusOK || cookie == nil {
		return options
	}
	return rig.post(path+"/finish", phone.answer(options), session+"; "+passkeyCookie+"="+cookie.Value)
}

func (rig passkeyRig) post(path, body, cookies string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.RemoteAddr = remote
	request.Header.Set("Cookie", cookies)
	recorder := httptest.NewRecorder()
	rig.routes.ServeHTTP(recorder, request)
	return recorder
}

func (rig passkeyRig) join(phone *device, invite, name string) *httptest.ResponseRecorder {
	return rig.use(phone, "/auth/new-passkey", url.Values{"invite": {invite}, "name": {name}}, "")
}

func (rig passkeyRig) signIn(phone *device) *httptest.ResponseRecorder {
	return rig.use(phone, "/auth/passkey", url.Values{}, "")
}

func (rig passkeyRig) sessionOf(answer *httptest.ResponseRecorder) string {
	rig.t.Helper()
	cookie := cookieNamed(answer, sessionCookie)
	if answer.Code != http.StatusNoContent || cookie == nil {
		rig.t.Fatalf("no session: %d %s", answer.Code, answer.Body)
	}
	return rig.gallery.sessions.user(cookie.Value)
}

func TestAnInvitedPersonJoinsAndReturnsWithAPasskey(t *testing.T) {
	rig, phone := newPasskeyRig(t), newDevice(t)
	page := call{path: "/auth/sign-in?invite=tok", peer: remote}.serve(rig.routes).Body.String()
	if !strings.Contains(page, "This browser cannot make a passkey here.") {
		t.Errorf("a browser without passkeys sees an empty join page: %.600s", page)
	}
	if !strings.Contains(page, `data-next="/photos"`) {
		t.Errorf("passkey join form does not land on /photos: %.600s", page)
	}
	username := rig.sessionOf(rig.join(phone, "tok", "Anna"))
	users := rig.users()
	anna := users[len(users)-1]
	if anna.Username != username || anna.Name != "Anna" || len(anna.Passkeys) != 1 ||
		anna.Filter == nil || anna.Admin || rig.gallery.access().invites[0].Used != 1 {
		t.Fatalf("the new user = %+v", anna)
	}
	if again := rig.sessionOf(rig.signIn(phone)); again != username {
		t.Errorf("signed in as %q, want %q", again, username)
	}
	if second := rig.join(newDevice(t), "tok", "Eve"); second.Code != http.StatusBadRequest ||
		!strings.Contains(second.Body.String(), "invite") {
		t.Errorf("a used invite = %d %s", second.Code, second.Body)
	}
}

func TestAPasskeyThatIsNotTheUsersIsRefused(t *testing.T) {
	rig, phone := newPasskeyRig(t), newDevice(t)
	rig.sessionOf(rig.join(phone, "tok", "Anna"))
	stranger := newDevice(t)
	for label, bend := range map[string]func(*device){
		"another key":             func(wrong *device) { wrong.key = stranger.key },
		"another passkey id":      func(wrong *device) { wrong.id = stranger.id },
		"another user":            func(wrong *device) { wrong.user = []byte("root") },
		"nobody":                  func(wrong *device) { wrong.user = []byte("nobody") },
		"another site":            func(wrong *device) { wrong.origin = "https://evil.example" },
		"another host":            func(wrong *device) { wrong.host = "evil.example" },
		"no fingerprint or code":  func(wrong *device) { wrong.flags = 0x01 },
		"a passkey now copied on": func(wrong *device) { wrong.flags |= 0x08 },
	} {
		wrong := *phone
		bend(&wrong)
		if answer := rig.signIn(&wrong); answer.Code != http.StatusBadRequest || cookieNamed(answer, sessionCookie) != nil {
			t.Errorf("%s = %d %s", label, answer.Code, answer.Body)
		}
	}
	options := adminCall{method: http.MethodPost, path: "/auth/passkey"}.serve(rig.routes)
	other := adminCall{method: http.MethodPost, path: "/auth/passkey"}.serve(rig.routes)
	for label, cookie := range map[string]string{
		"no cookie": "", "the cookie of another sign-in": cookieNamed(other, passkeyCookie).Value,
		"a changed cookie": "A" + cookieNamed(options, passkeyCookie).Value,
	} {
		answer := rig.post("/auth/passkey/finish", phone.answer(options), passkeyCookie+"="+cookie)
		if answer.Code != http.StatusBadRequest || cookieNamed(answer, sessionCookie) != nil {
			t.Errorf("%s = %d %s", label, answer.Code, answer.Body)
		}
	}
	for label, form := range map[string]url.Values{"nobody": {}, "an unknown invite": {"invite": {"x"}}} {
		if answer := rig.use(newDevice(t), "/auth/new-passkey", form, ""); answer.Code != http.StatusBadRequest {
			t.Errorf("a new passkey for %s = %d %s", label, answer.Code, answer.Body)
		}
	}
}

func TestASignInLinkOpensTheSameAccountOnce(t *testing.T) {
	rig, phone := newPasskeyRig(t), newDevice(t)
	username := rig.sessionOf(rig.join(phone, "tok", "Anna"))
	link := func() string {
		made := postAs("root:rootpw", "/admin/users/"+username+"/sign-in-link", nil).serve(rig.routes)
		invites := rig.gallery.access().invites
		if made.Code != http.StatusSeeOther || invites[len(invites)-1].User != username {
			t.Fatalf("sign-in link = %d %s, invites %+v", made.Code, made.Body, invites)
		}
		return invites[len(invites)-1].Token
	}
	old, token := link(), link()
	if answer := rig.join(newDevice(t), old, ""); answer.Code != http.StatusBadRequest {
		t.Errorf("a replaced link = %d", answer.Code)
	}
	page := getPage(rig.routes, "/auth/sign-in?invite="+token, "")
	if !strings.Contains(page, "Welcome back") || strings.Contains(page, "Your name") || !strings.Contains(page, `data-next="/photos"`) {
		t.Errorf("the page of a sign-in link: %.900s", page)
	}
	replacement := newDevice(t)
	if got := rig.sessionOf(rig.join(replacement, token, "Somebody else")); got != username {
		t.Errorf("the link opened %q, want %q", got, username)
	}
	users := rig.users()
	if len(users) != 3 || users[2].Name != "Anna" || len(users[2].Passkeys) != 2 {
		t.Errorf("users after the link = %+v", users)
	}
	if answer := rig.join(newDevice(t), token, ""); answer.Code != http.StatusBadRequest {
		t.Errorf("a used link = %d", answer.Code)
	}

	session := cookieNamed(rig.signIn(phone), sessionCookie).Value
	if unlinked := postAs("root:rootpw", "/admin/users/"+username+"/unlink/passkey", nil).serve(rig.routes); unlinked.Code != http.StatusSeeOther {
		t.Fatalf("unlink = %d", unlinked.Code)
	}
	if rig.gallery.sessions.user(session) != "" || rig.signIn(phone).Code != http.StatusBadRequest {
		t.Error("an unlinked passkey still opens the gallery")
	}
	token = link()
	if gone := postAs("root:rootpw", "/admin/users/"+username+"/delete", nil).serve(rig.routes); gone.Code != http.StatusSeeOther {
		t.Fatalf("delete = %d", gone.Code)
	}
	if rig.gallery.isInviteActive(token) {
		t.Error("the sign-in link outlives its user")
	}
}

func TestAnInviteRevokedWhileThePhoneAsksMakesNoAccount(t *testing.T) {
	rig, phone := newPasskeyRig(t), newDevice(t)
	options := adminCall{method: http.MethodPost, path: "/auth/new-passkey", form: url.Values{"invite": {"tok"}}}.serve(rig.routes)
	postAs("root:rootpw", "/admin/invites/tok/revoke", nil).serve(rig.routes)
	answer := rig.post("/auth/new-passkey/finish", phone.answer(options),
		passkeyCookie+"="+cookieNamed(options, passkeyCookie).Value)
	if answer.Code != http.StatusBadRequest || cookieNamed(answer, sessionCookie) != nil || len(rig.users()) != 2 {
		t.Errorf("a revoked invite = %d %s, %d users", answer.Code, answer.Body, len(rig.users()))
	}
}

// A stranger who sends an answer one byte at a time must not stop the others.
func TestASlowPhoneDoesNotHoldUpTheOthers(t *testing.T) {
	rig := newPasskeyRig(t)
	options := adminCall{method: http.MethodPost, path: "/auth/passkey"}.serve(rig.routes)
	body, writer := io.Pipe()
	request := httptest.NewRequest(http.MethodPost, "/auth/passkey/finish", body)
	request.RemoteAddr = remote
	request.Header.Set("Cookie", passkeyCookie+"="+cookieNamed(options, passkeyCookie).Value)
	done := make(chan struct{})
	go func() {
		defer close(done)
		rig.routes.ServeHTTP(httptest.NewRecorder(), request)
	}()
	if _, err := writer.Write([]byte("{")); err != nil {
		t.Fatal(err)
	}
	free := rig.gallery.usersMutex.TryLock()
	if free {
		rig.gallery.usersMutex.Unlock()
	}
	_ = writer.Close()
	<-done
	if !free {
		t.Error("the slow request holds the users lock")
	}
}

func TestASignInLinkAlsoTakesGoogle(t *testing.T) {
	rig := newOAuthRig(t, rootUsers+bobUsers)
	postAs("root:rootpw", "/admin/users/bob/sign-in-link", nil).serve(rig.routes)
	answer := rig.signIn("google", rig.gallery.access().invites[0].Token)
	if cookieNamed(answer, sessionCookie) == nil || rig.bob().Google != "g-1" || len(rig.users()) != 2 {
		t.Errorf("google through the link = %d %s, users %+v", answer.Code, answer.Body, rig.users())
	}
}

func TestAUserAddsAPasskeyAndAnAlbumVisitorCannot(t *testing.T) {
	rig, phone := newPasskeyRig(t), newDevice(t)
	session := func(username string) string { return sessionCookie + "=" + rig.gallery.sessions.start(username) }
	if answer := rig.use(phone, "/auth/new-passkey", url.Values{}, session("bob")); answer.Code != http.StatusNoContent {
		t.Fatalf("bob adds a passkey = %d %s", answer.Code, answer.Body)
	}
	if got := rig.sessionOf(rig.signIn(phone)); got != "bob" {
		t.Errorf("signed in as %q, want bob", got)
	}
	postAs("root:rootpw", "/admin/users/bob/share", nil).serve(rig.routes)
	if answer := rig.use(newDevice(t), "/auth/new-passkey", url.Values{}, session("bob")); answer.Code != http.StatusBadRequest {
		t.Errorf("an album visitor adds a passkey = %d", answer.Code)
	}
}

func TestPasskeysNeedAPublicHTTPSHost(t *testing.T) {
	for address, offered := range map[string]bool{
		"https://gallery.example/reveries/": true, "http://gallery.example/": false, "https://192.0.2.1/": false,
		"https://nas/": false, "https://localhost:8443/": true,
	} {
		rig := newOAuthRig(t, rootUsers)
		routes := newGallery(t, "server:\n  publicUrl: "+address+"\n  auth: {usersFile: "+rig.file+"}\n").routes()
		if page := getPage(routes, "/auth/sign-in", ""); strings.Contains(page, "data-host=") != offered {
			t.Errorf("%s offers passkeys: %v, want %v", address, !offered, offered)
		}
	}
	config := &galleryConfig{}
	config.Server.PublicURL = "https://gallery.lan./"
	config.Server.Auth = &authConfig{UsersFile: "users.yml"}
	if _, err := newPasskeys(config); err == nil {
		t.Error("a host name that passkeys refuse starts without a word")
	}
}

func TestPasskeyRoutesRefuseAnotherSite(t *testing.T) {
	rig := newPasskeyRig(t)
	for _, path := range []string{
		"/auth/passkey", "/auth/passkey/finish", "/auth/new-passkey", "/auth/new-passkey/finish",
	} {
		answer := adminCall{method: http.MethodPost, path: path, form: url.Values{"invite": {"tok"}},
			headers: map[string]string{"Sec-Fetch-Site": "cross-site"}}.serve(rig.routes)
		if answer.Code != http.StatusForbidden || cookieNamed(answer, passkeyCookie) != nil {
			t.Errorf("%s from another site = %d %s", path, answer.Code, answer.Body)
		}
	}
}

func TestAPasskeyWithoutAVerifiedPersonIsNotRegistered(t *testing.T) {
	rig, phone := newPasskeyRig(t), newDevice(t)
	phone.flags = 0x01
	answer := rig.join(phone, "tok", "Anna")
	if answer.Code != http.StatusBadRequest || cookieNamed(answer, sessionCookie) != nil || len(rig.users()) != 2 {
		t.Errorf("no fingerprint or code = %d %s, %d users", answer.Code, answer.Body, len(rig.users()))
	}
}

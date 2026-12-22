package server

import (
	"bytes"
	"encoding/base64"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf16"
)

func discardLog() *log.Logger {
	return log.New(io.Discard, "", 0)
}

func basic(userinfo string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(userinfo))
}

func TestPasswordSchemesMatchTheirStoredForms(t *testing.T) {
	auth := NewAuth([]User{
		{Username: "sha", Password: "{SHA}W6ph5Mm5Pz8GgiULbPgzG37mj9g="},
		{
			Username: "salted",
			Password: "{SHA256-salted}YWJj.FtYi5qVLsm6R12rRZQuutTmgWxEfr3H+zBzSdnma9jg=",
		},
		{Username: "plain", Password: "{PLAIN}pw"},
		{Username: "bare", Password: "bare"},
		{Username: "nodot", Password: "{SHA256-salted}nodot"},
	}, nil, nil, nil, NewGuesses(), discardLog(), discardLog())

	cases := []struct {
		user, password string
		want           bool
	}{
		{"sha", "password", true},
		{"sha", "Password", false},
		{"salted", "pw", true},
		{"salted", "pw2", false},
		{"plain", "pw", true},
		{"plain", "{PLAIN}pw", false},
		{"bare", "bare", true},
		{"nodot", "nodot", false},
		{"nodot", "{SHA256-salted}nodot", false},
		{"sha", "", false},
		{"", "password", false},
		{"nobody", "password", false},
		{"constructor", "x", false},
	}
	for _, test := range cases {
		if got := auth.Matches(test.user, test.password); got != test.want {
			t.Errorf("Matches(%q, %q) = %v, want %v", test.user, test.password, got, test.want)
		}
	}
}

func TestAHashedPasswordIsReadBackAndSaltedPerCall(t *testing.T) {
	secrets := []string{"pw", "päss wörd", "with.dot:colon", "{PLAIN}x"}
	for _, secret := range secrets {
		first, second := HashPassword(secret), HashPassword(secret)
		if first == second {
			t.Errorf("%q hashed twice to %q", secret, first)
		}
		if !strings.HasPrefix(first, "{SHA256-salted}") {
			t.Errorf("%q hashed to %q", secret, first)
		}
		auth := NewAuth([]User{
			{Username: "a", Password: first}, {Username: "none"},
		}, nil, nil, nil, NewGuesses(), discardLog(), discardLog())
		if !auth.Matches("a", secret) || auth.Matches("a", secret+"x") ||
			auth.Matches("a", "") || auth.Matches("none", secret) {
			t.Errorf("%q: the stored form %q does not match as it should", secret, first)
		}
	}
}

func TestPasswordMatchesReadsEveryStoredScheme(t *testing.T) {
	for _, test := range []struct {
		stored, candidate string
		want              bool
	}{
		{HashPassword("pw"), "pw", true},
		{HashPassword("pw"), "other", false},
		{"{PLAIN}pw", "pw", true},
		{"{SHA}W6ph5Mm5Pz8GgiULbPgzG37mj9g=", "password", true},
		{"{PLAIN}pw", "", false},
		{"", "", false},
		{"", "pw", false},
	} {
		if got := PasswordMatches(test.stored, test.candidate); got != test.want {
			t.Errorf("PasswordMatches(%q, %q) = %v, want %v",
				test.stored, test.candidate, got, test.want)
		}
	}
}

func TestTheLastUserOfAMultiplyNamedUserWins(t *testing.T) {
	auth := NewAuth([]User{
		{Username: "a", Password: "one"},
		{Username: "a", Password: "two"},
	}, nil, nil, nil, NewGuesses(), discardLog(), discardLog())
	if auth.Matches("a", "one") || !auth.Matches("a", "two") {
		t.Error("the later user did not replace the earlier one")
	}
}

func TestJSSubstringSwapsAndClamps(t *testing.T) {
	units := utf16.Encode([]rune("abcdef"))
	cases := []struct {
		start, end int
		want       string
	}{
		{1, 3, "bc"},
		{3, 1, "bc"},
		{-1, 2, "ab"},
		{2, -1, "ab"},
		{4, 99, "ef"},
		{0, 15, "abcdef"},
		{15, 0, "abcdef"},
	}
	for _, test := range cases {
		if got := jsSubstring(units, test.start, test.end); got != test.want {
			t.Errorf("jsSubstring(%d, %d) = %q, want %q", test.start, test.end, got, test.want)
		}
	}
}

func TestClientIPReadsForwardedForOnlyFromATrustedPeer(t *testing.T) {
	trusted := CompileTrusted([]string{"10/8"})
	cases := []struct {
		label     string
		peer      string
		forwarded []string
		trusted   []WhitelistRule
		want      string
	}{
		{"no header", "10.0.0.5:1", nil, trusted, "10.0.0.5"},
		{"an untrusted peer", "203.0.113.9:1", []string{"127.0.0.1"}, trusted, "203.0.113.9"},
		{"no trusted networks", "10.0.0.5:1", []string{"1.2.3.4"}, nil, "10.0.0.5"},
		{"a trusted peer", "10.0.0.5:1", []string{"127.0.0.1, 203.0.113.9"}, trusted, "203.0.113.9"},
		{"a trusted hop", "10.0.0.5:1", []string{"203.0.113.9, 10.0.0.7"}, trusted, "203.0.113.9"},
		{"two header lines", "10.0.0.5:1", []string{"1.1.1.1", "2.2.2.2"}, trusted, "2.2.2.2"},
		{"every address trusted", "10.0.0.5:1", []string{"10.0.0.1, 10.0.0.2"}, trusted, "10.0.0.1"},
		{"blank entries", "10.0.0.5:1", []string{",,"}, trusted, "10.0.0.5"},
		{"a garbage entry", "10.0.0.5:1", []string{"127.0.0.1, unknown"}, trusted, "unknown"},
		{"a garbage entry in the middle", "10.0.0.5:1", []string{"unknown, 10.0.0.7"}, trusted, "unknown"},
		{"an IPv6 peer", "[::1]:8", []string{"1.2.3.4"}, trusted, "::1"},
		{"a peer without a port", "10.0.0.5", []string{"1.2.3.4"}, trusted, "1.2.3.4"},
	}
	for _, test := range cases {
		got := ClientIP(test.peer, test.forwarded, test.trusted)
		if got != test.want {
			t.Errorf("%s: ClientIP = %q, want %q", test.label, got, test.want)
		}
	}
}

func TestATrustedAllNetworkTrustsEveryPeer(t *testing.T) {
	got := ClientIP("203.0.113.9:1", []string{"1.2.3.4"}, CompileTrusted([]string{"all"}))
	if got != "1.2.3.4" {
		t.Errorf("ClientIP = %q, want 1.2.3.4", got)
	}
}

func TestCredentialsSplitAtTheFirstColon(t *testing.T) {
	cases := []struct {
		header, user, secret string
	}{
		{"", "", ""},
		{"Bearer x", "", ""},
		{"basic " + base64.StdEncoding.EncodeToString([]byte("a:b")), "", ""},
		{basic("a:b"), "a", "b"},
		{basic("a:b:c"), "a", "b:c"},
		{basic("a"), "a", ""},
		{basic(":b"), "", "b"},
		{"Basic  ", "", ""},
	}
	for _, test := range cases {
		user, secret, err := Credentials(test.header)
		if err != nil || user != test.user || secret != test.secret {
			t.Errorf("Credentials(%q) = %q, %q, %v", test.header, user, secret, err)
		}
	}
	if _, _, err := Credentials("Basic"); err == nil {
		t.Error("Credentials(Basic) = no error, want the missing payload")
	}
}

func serveAuth(auth *Auth, header http.Header, peer string) *httptest.ResponseRecorder {
	echo := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		username, ignoreAuth := RequestUser(request.Context())
		_, _ = writer.Write([]byte(username + "|" + toText(ignoreAuth)))
	})
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = peer
	for name, values := range header {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	recorder := httptest.NewRecorder()
	if allowed, ok := auth.Allow(recorder, request, "", http.HandlerFunc(refuseWithSignInPage)); ok {
		echo.ServeHTTP(recorder, allowed)
	}
	return recorder
}

const signInPage = "the sign-in page"

func refuseWithSignInPage(writer http.ResponseWriter, _ *http.Request) {
	http.Error(writer, signInPage, http.StatusUnauthorized)
}

func toText(value any) string {
	switch value := value.(type) {
	case bool:
		if value {
			return "true"
		}
		return "false"
	default:
		return "undefined"
	}
}

func TestAllowGatesByCredentialsThenAddress(t *testing.T) {
	public := "id:x"
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}}, nil, nil, &public, NewGuesses(),
		discardLog(), discardLog(),
	)
	const loopback, remote = "127.0.0.1:40000", "10.0.0.5:40000"
	withAuth := func(userinfo string) http.Header {
		return http.Header{"Authorization": {basic(userinfo)}}
	}
	spoofed := http.Header{"X-Forwarded-For": {"127.0.0.1"}}

	cases := []struct {
		label  string
		peer   string
		header http.Header
		status int
		body   string
	}{
		{"loopback needs nothing", loopback, nil, 200, "|true"},
		{"remote without credentials", remote, nil, 401, signInPage},
		{"remote with credentials", remote, withAuth("alice:secret"), 200, "alice|false"},
		{"loopback with credentials", loopback, withAuth("alice:secret"), 200, "alice|false"},
		{"wrong password", remote, withAuth("alice:wrong"), 401, signInPage},
		{"no password", remote, withAuth("alice"), 401, signInPage},
		{"a colon in the password", remote, withAuth("alice:secret:more"), 401, signInPage},
		{"unknown user", remote, withAuth("mallory:secret"), 401, signInPage},
		{"prototype name", remote, withAuth("constructor:x"), 401, signInPage},
		{"a spoofed forwarded address", remote, spoofed, 401, signInPage},
		{"loopback with a wrong password is anonymous", loopback, withAuth("alice:wrong"), 200, "|true"},
		{"loopback with an unknown user is anonymous", loopback, withAuth("mallory:x"), 200, "|true"},
	}
	for _, test := range cases {
		recorder := serveAuth(auth, test.header, test.peer)
		body := strings.TrimSuffix(recorder.Body.String(), "\n")
		if recorder.Code != test.status || body != test.body {
			t.Errorf("%s: %d %q, want %d %q",
				test.label, recorder.Code, body, test.status, test.body)
		}
	}

	denied := serveAuth(auth, nil, remote)
	if got := denied.Header().Get("WWW-Authenticate"); got != `Basic realm="HomeGallery"` {
		t.Errorf("WWW-Authenticate = %q", got)
	}
}

func TestRefusedCredentialsLogAsErrors(t *testing.T) {
	var info, errors bytes.Buffer
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}}, nil, nil, nil, NewGuesses(),
		log.New(&info, "", 0), log.New(&errors, "", 0),
	)
	header := http.Header{"Authorization": {basic("alice:wrong")}}
	if got := serveAuth(auth, header, "203.0.113.9:1").Code; got != 401 {
		t.Fatalf("status = %d, want 401", got)
	}
	want := "invalid credentials for user \"alice\". Block client with ip " +
		"\"203.0.113.9\". Request authentication\n"
	if got := errors.String(); got != want {
		t.Errorf("error log = %q, want %q", got, want)
	}
	if got := info.String(); got != "set basic auth for users: alice\n" {
		t.Errorf("info log = %q, want only auth setup", got)
	}
}

func TestASessionNamesAKnownUserBeforeAnyHeaderIsRead(t *testing.T) {
	public := "id:x"
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}, {Username: "", Password: "x"}},
		nil, nil, &public, NewGuesses(), discardLog(), discardLog(),
	)
	const loopback, remote = "127.0.0.1:40000", "10.0.0.5:40000"
	header := func(userinfo string) http.Header {
		if userinfo == "" {
			return http.Header{"Authorization": {"Basic"}}
		}
		return http.Header{"Authorization": {basic(userinfo)}}
	}

	cases := []struct {
		label   string
		session string
		header  http.Header
		peer    string
		status  int
		user    string
	}{
		{"a known user", "alice", nil, remote, 200, "alice"},
		{"a known user over a wrong password", "alice", header("alice:no"), remote, 200, "alice"},
		{"a known user over a malformed header", "alice", header(""), remote, 200, "alice"},
		{"a user who is gone, remote", "mallory", nil, remote, 401, ""},
		{"a user who is gone, loopback", "mallory", nil, loopback, 200, ""},
		{"no session, with a user of no name", "", nil, remote, 401, ""},
	}
	for _, test := range cases {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = test.peer
		request.Header = test.header.Clone()
		if request.Header == nil {
			request.Header = http.Header{}
		}
		recorder := httptest.NewRecorder()
		allowed, ok := auth.Allow(
			recorder, request, test.session, http.HandlerFunc(refuseWithSignInPage),
		)
		if test.status == 401 && (ok || recorder.Code != 401) {
			t.Errorf("%s: admitted %v, status %d, want 401", test.label, ok, recorder.Code)
		}
		if test.status == 200 {
			username, _ := RequestUser(allowed.Context())
			if !ok || username != test.user {
				t.Errorf("%s: admitted %v as %q, want %q", test.label, ok, username, test.user)
			}
		}
	}
}

func TestATrustedProxyNamesTheClientBehindIt(t *testing.T) {
	trusted := CompileTrusted([]string{"10/8"})
	public := "id:x"
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}}, nil, trusted, &public,
		NewGuesses(), discardLog(), discardLog(),
	)
	const proxy = "10.0.0.5:40000"

	cases := []struct {
		label     string
		forwarded string
		status    int
	}{
		{"a loopback client", "127.0.0.1", 200},
		{"a remote client", "203.0.113.9", 401},
		{"a remote client that names loopback first", "127.0.0.1, 203.0.113.9", 401},
	}
	for _, test := range cases {
		header := http.Header{"X-Forwarded-For": {test.forwarded}}
		if got := serveAuth(auth, header, proxy).Code; got != test.status {
			t.Errorf("%s: status %d, want %d", test.label, got, test.status)
		}
	}
}

func TestRulesDecideWhoNeedsCredentials(t *testing.T) {
	users := []User{{Username: "alice", Password: "secret"}}

	denyAll := NewAuth(
		users, []Rule{{Type: "deny", Value: "all"}}, nil, nil, NewGuesses(),
		discardLog(), discardLog(),
	)
	if got := serveAuth(denyAll, nil, "127.0.0.1:1").Code; got != 401 {
		t.Errorf("deny all from loopback = %d, want 401", got)
	}

	public := "id:x"
	var logs bytes.Buffer
	open := NewAuth(
		users, []Rule{}, nil, &public, NewGuesses(), log.New(&logs, "", 0), discardLog(),
	)
	if got := serveAuth(open, nil, "10.0.0.5:1").Code; got != 200 {
		t.Errorf("empty rules = %d, want 200", got)
	}
	if !strings.Contains(logs.String(), "every client sees the public view without credentials") {
		t.Errorf("empty rules logged %q", logs.String())
	}
}

func TestWithoutUsersThereIsNoGateAndNoName(t *testing.T) {
	var logs bytes.Buffer
	auth := NewAuth(
		nil, []Rule{{Type: "deny", Value: "all"}}, nil, nil, NewGuesses(),
		log.New(&logs, "", 0), discardLog(),
	)
	if auth != nil {
		t.Fatal("NewAuth without users returned a gate")
	}
	if !strings.Contains(logs.String(), "no effect without users") {
		t.Errorf("logged %q", logs.String())
	}

	header := http.Header{"Authorization": {basic("alice:wrong")}}
	recorder := serveAuth(auth, header, "10.0.0.5:1")
	if recorder.Code != 200 || recorder.Body.String() != "|undefined" {
		t.Errorf("%d %q", recorder.Code, recorder.Body.String())
	}
}

func TestABasicHeaderWithoutPayloadIsAServerError(t *testing.T) {
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}}, nil, nil, nil, NewGuesses(), discardLog(), discardLog(),
	)
	recorder := serveAuth(auth, http.Header{"Authorization": {"Basic"}}, "127.0.0.1:1")
	if recorder.Code != 500 {
		t.Errorf("status = %d, want 500", recorder.Code)
	}
}

// A user name carrying a newline cannot write a second, forged log line.
func TestAUserNameCannotForgeALogLine(t *testing.T) {
	var out bytes.Buffer
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}}, nil, nil, nil,
		NewGuesses(), discardLog(), log.New(&out, "[reveries] ", 0),
	)
	out.Reset()
	forged := "x'. Block client with ip 1.2.3.4. Request authentication\n" +
		"[reveries] forged:pw"

	serveAuth(auth, http.Header{"Authorization": {basic(forged)}}, "203.0.113.9:1")

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 1 {
		t.Errorf("one refused request wrote %d log lines:\n%s", len(lines), out.String())
	}
}

func TestAWhitelistedClientWithoutAPublicViewIsChallenged(t *testing.T) {
	const loopback = "127.0.0.1:40000"
	users := []User{{Username: "alice", Password: "secret"}}
	closed := NewAuth(users, nil, nil, nil, NewGuesses(), discardLog(), discardLog())
	recorder := serveAuth(closed, nil, loopback)
	if recorder.Code != 401 || recorder.Header().Get("WWW-Authenticate") != authRealm {
		t.Errorf("no public view = %d %q, want 401 and the challenge",
			recorder.Code, recorder.Header().Get("WWW-Authenticate"))
	}

	filter := "id:x"
	users = append(users, User{Username: AnonymousUsername, Filter: &filter})
	open := NewAuth(users, nil, nil, nil, NewGuesses(), discardLog(), discardLog())
	if got := serveAuth(open, nil, loopback).Code; got != 200 {
		t.Errorf("an anonymous user with a filter = %d, want 200", got)
	}
}

func TestFiveWrongPasswordsAnswerTooManyRequests(t *testing.T) {
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}}, nil, nil, nil, NewGuesses(),
		discardLog(), discardLog(),
	)
	const guesser, other = "10.0.0.5:40000", "10.0.0.6:40000"
	wrong := http.Header{"Authorization": {basic("alice:wrong")}}
	right := http.Header{"Authorization": {basic("alice:secret")}}
	for range guessLimit {
		if got := serveAuth(auth, wrong, guesser).Code; got != 401 {
			t.Fatalf("a wrong password = %d, want 401", got)
		}
	}
	if got := serveAuth(auth, right, guesser).Code; got != 429 {
		t.Errorf("the right password after five wrong = %d, want 429", got)
	}
	if got := serveAuth(auth, right, other).Code; got != 200 {
		t.Errorf("another address = %d, want 200", got)
	}

	stranger := http.Header{"Authorization": {basic("mallory:x")}}
	for range guessLimit {
		if got := serveAuth(auth, stranger, guesser).Code; got != 401 {
			t.Fatalf("an unknown user = %d, want 401", got)
		}
	}
	if got := serveAuth(auth, stranger, guesser).Code; got != 429 {
		t.Errorf("an unknown user after five wrong passwords = %d, want 429", got)
	}
}

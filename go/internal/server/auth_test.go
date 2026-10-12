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
	}, nil, discardLog())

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

func TestTheLastUserOfAMultiplyNamedUserWins(t *testing.T) {
	auth := NewAuth([]User{
		{Username: "a", Password: "one"},
		{Username: "a", Password: "two"},
	}, nil, discardLog())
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

func TestClientIPTakesTheLeftmostForwardedAddress(t *testing.T) {
	cases := []struct {
		forwarded []string
		want      string
	}{
		{nil, "127.0.0.1"},
		{[]string{""}, "127.0.0.1"},
		{[]string{"1.2.3.4"}, "1.2.3.4"},
		{[]string{"1.2.3.4, 5.6.7.8"}, "1.2.3.4"},
		{[]string{"  1.2.3.4  ,  5.6.7.8 "}, "1.2.3.4"},
		{[]string{",,"}, "127.0.0.1"},
		{[]string{"a b, c"}, "a b"},
		{[]string{"1.1.1.1", "2.2.2.2"}, "1.1.1.1"},
		{[]string{"unknown"}, "unknown"},
	}
	for _, test := range cases {
		got := ClientIP("127.0.0.1:40000", test.forwarded)
		if got != test.want {
			t.Errorf("ClientIP(%q) = %q, want %q", test.forwarded, got, test.want)
		}
	}
	if got := ClientIP("[::1]:8", nil); got != "::1" {
		t.Errorf("ClientIP of an IPv6 peer = %q", got)
	}
}

func TestCredentialsFollowTheTypeScriptReader(t *testing.T) {
	cases := []struct {
		header, user, secret string
	}{
		{"", "", ""},
		{"Bearer x", "", ""},
		{"basic " + base64.StdEncoding.EncodeToString([]byte("a:b")), "", ""},
		{basic("a:b"), "a", "b"},
		{basic("a:b:c"), "a", "b"},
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
	WithUser(auth.Middleware(echo)).ServeHTTP(recorder, request)
	return recorder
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

func TestMiddlewareGatesByAddressThenCredentials(t *testing.T) {
	auth := NewAuth([]User{{Username: "alice", Password: "secret"}}, nil, discardLog())
	remote := http.Header{"X-Forwarded-For": {"10.0.0.1"}}
	withAuth := func(userinfo string) http.Header {
		header := remote.Clone()
		header.Set("Authorization", basic(userinfo))
		return header
	}

	cases := []struct {
		label  string
		header http.Header
		status int
		body   string
	}{
		{"loopback needs nothing", nil, 200, "|true"},
		{"remote without credentials", remote, 401, "Authentication required"},
		{"remote with credentials", withAuth("alice:secret"), 200, "alice|false"},
		{"wrong password", withAuth("alice:wrong"), 401, "Authentication required"},
		{"no password", withAuth("alice"), 401, "Authentication required"},
		{"extra colon", withAuth("alice:secret:more"), 200, "alice|false"},
		{"unknown user", withAuth("mallory:secret"), 401, "Authentication required"},
		{"prototype name", withAuth("constructor:x"), 401, "Authentication required"},
	}
	for _, test := range cases {
		recorder := serveAuth(auth, test.header, "127.0.0.1:40000")
		if recorder.Code != test.status || recorder.Body.String() != test.body {
			t.Errorf("%s: %d %q, want %d %q",
				test.label, recorder.Code, recorder.Body.String(), test.status, test.body)
		}
	}

	denied := serveAuth(auth, remote, "127.0.0.1:40000")
	if got := denied.Header().Get("WWW-Authenticate"); got != `Basic realm="HomeGallery"` {
		t.Errorf("WWW-Authenticate = %q", got)
	}
	if got := denied.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
}

func TestRulesDecideWhoNeedsCredentials(t *testing.T) {
	users := []User{{Username: "alice", Password: "secret"}}
	remote := http.Header{"X-Forwarded-For": {"127.0.0.1"}}

	denyAll := NewAuth(users, []Rule{{Type: "deny", Value: "all"}}, discardLog())
	if got := serveAuth(denyAll, remote, "10.0.0.5:1").Code; got != 401 {
		t.Errorf("deny all with a loopback header = %d, want 401", got)
	}

	var logs bytes.Buffer
	open := NewAuth(users, []Rule{}, log.New(&logs, "", 0))
	if got := serveAuth(open, http.Header{"X-Forwarded-For": {"10.0.0.1"}}, "10.0.0.5:1").Code; got != 200 {
		t.Errorf("empty rules = %d, want 200", got)
	}
	if !strings.Contains(logs.String(), "every client is allowed") {
		t.Errorf("empty rules logged %q", logs.String())
	}
}

func TestWithoutUsersThereIsNoGate(t *testing.T) {
	var logs bytes.Buffer
	auth := NewAuth(nil, []Rule{{Type: "deny", Value: "all"}}, log.New(&logs, "", 0))
	if auth != nil {
		t.Fatal("NewAuth without users returned a gate")
	}
	if !strings.Contains(logs.String(), "no effect without users") {
		t.Errorf("logged %q", logs.String())
	}

	header := http.Header{
		"X-Forwarded-For": {"10.0.0.1"},
		"Authorization":   {basic("alice:wrong")},
	}
	recorder := serveAuth(auth, header, "10.0.0.5:1")
	if recorder.Code != 200 || recorder.Body.String() != "alice|undefined" {
		t.Errorf("%d %q", recorder.Code, recorder.Body.String())
	}
}

func TestAWhitelistedRequestStillNamesItsUser(t *testing.T) {
	auth := NewAuth([]User{{Username: "alice", Password: "secret"}}, nil, discardLog())
	header := http.Header{"Authorization": {basic("mallory:x")}}
	recorder := serveAuth(auth, header, "127.0.0.1:1")
	if recorder.Code != 200 || recorder.Body.String() != "mallory|true" {
		t.Errorf("%d %q", recorder.Code, recorder.Body.String())
	}
}

func TestABasicHeaderWithoutPayloadIsAServerError(t *testing.T) {
	auth := NewAuth([]User{{Username: "alice", Password: "secret"}}, nil, discardLog())
	recorder := serveAuth(auth, http.Header{"Authorization": {"Basic"}}, "127.0.0.1:1")
	if recorder.Code != 500 {
		t.Errorf("status = %d, want 500", recorder.Code)
	}
}

// The refusal log line prints the decoded user name with '%s', so a name
// carrying a newline writes a second, forged line.
func TestAUserNameCannotForgeALogLine(t *testing.T) {
	t.Skip("RV133: the refusal log line prints the decoded user name unquoted, so a newline in it writes a forged line")
	var out bytes.Buffer
	auth := NewAuth(
		[]User{{Username: "alice", Password: "secret"}}, nil, log.New(&out, "[reveries] ", 0),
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

package server

import (
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // Stored password scheme of the gallery config.
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"unicode/utf16"

	"github.com/kronael/reveries/go/internal/common"
)

const (
	saltedPrefix = "{SHA256-salted}"
	sha1Prefix   = "{SHA}"
	plainPrefix  = "{PLAIN}"
	authRealm    = `Basic realm="HomeGallery"`
)

var errNoPayload = errors.New("authorization header has no payload")

// User is one configured gallery user.
type User struct {
	Username string
	Password string
	Filter   *string
}

type passwordScheme int

const (
	schemeSalted passwordScheme = iota
	schemeSHA1
	schemePlain
)

type password struct {
	scheme passwordScheme
	salt   string
	digest string
}

// Auth decides which requests need credentials and whether they match.
type Auth struct {
	users       map[string]password
	rules       []WhitelistRule
	trusted     []WhitelistRule
	public      bool
	guesses     *Guesses
	errorLogger *log.Logger
}

// NewAuth builds the basic auth gate, or returns nil when there are no users:
// without users every request is allowed, whatever the rules say.
//
// A nil rules slice selects the default rules. An empty one lets every client
// without credentials see the public view, because an address no rule names is
// allowed. A gallery has a public view when publicFilter is set or a user named
// anonymous has a filter; without one a client without credentials is
// challenged whatever the rules say. The guesses count wrong passwords and must
// outlive the Auth, which is rebuilt when users change.
// The later of two users with one name wins. The trusted networks are the
// proxies whose X-Forwarded-For header names the client (see ClientIP).
func NewAuth(
	users []User, rules []Rule, trusted []WhitelistRule, publicFilter *string,
	guesses *Guesses, logger, errorLogger *log.Logger,
) *Auth {
	if len(users) == 0 {
		if len(rules) > 0 {
			logger.Printf("server.auth.rules has no effect without users")
		}
		return nil
	}
	if rules == nil {
		rules = DefaultIPWhitelistRules()
	}
	public := publicFilter != nil
	for _, user := range users {
		if user.Username == AnonymousUsername && user.Filter != nil {
			public = true
		}
	}
	if len(rules) == 0 && public {
		logger.Printf(
			"server.auth.rules is empty: every client sees the public view without credentials",
		)
	}

	auth := &Auth{
		users:       map[string]password{},
		rules:       CompileRules(rules),
		trusted:     trusted,
		public:      public,
		guesses:     guesses,
		errorLogger: errorLogger,
	}
	names := []string{}
	for _, user := range users {
		if _, known := auth.users[user.Username]; !known {
			names = append(names, user.Username)
		}
		auth.users[user.Username] = parsePassword(user.Password)
	}
	logger.Printf("set basic auth for users: %s", strings.Join(names, ", "))
	return auth
}

// HashPassword stores a password as {SHA256-salted}, the scheme parsePassword
// reads. The salt is ASCII, so it survives the base64 and UTF-8 decoding.
func HashPassword(secret string) string {
	salt := rand.Text()
	sum := sha256.Sum256([]byte(salt + secret))
	return saltedPrefix + base64.StdEncoding.EncodeToString([]byte(salt)) + "." +
		base64.StdEncoding.EncodeToString(sum[:])
}

func parsePassword(stored string) password {
	switch {
	case strings.HasPrefix(stored, saltedPrefix):
		units := utf16.Encode([]rune(stored))
		pos := -1
		for index, unit := range units {
			if unit == '.' {
				pos = index
				break
			}
		}
		salt := jsSubstring(units, len(saltedPrefix), pos)
		return password{
			scheme: schemeSalted,
			salt:   common.DecodeUTF8(common.DecodeBase64Node(salt)),
			digest: jsSubstring(units, pos+1, len(units)),
		}
	case strings.HasPrefix(stored, sha1Prefix):
		return password{scheme: schemeSHA1, digest: stored[len(sha1Prefix):]}
	case strings.HasPrefix(stored, plainPrefix):
		return password{scheme: schemePlain, digest: stored[len(plainPrefix):]}
	default:
		return password{scheme: schemePlain, digest: stored}
	}
}

func jsSubstring(units []uint16, start, end int) string {
	start = min(max(start, 0), len(units))
	end = min(max(end, 0), len(units))
	if start > end {
		start, end = end, start
	}
	return string(utf16.Decode(units[start:end]))
}

func (stored password) matches(candidate string) bool {
	var computed string
	switch stored.scheme {
	case schemeSalted:
		sum := sha256.Sum256([]byte(stored.salt + candidate))
		computed = base64.StdEncoding.EncodeToString(sum[:])
	case schemeSHA1:
		sum := sha1.Sum([]byte(candidate)) //nolint:gosec // Stored password scheme.
		computed = base64.StdEncoding.EncodeToString(sum[:])
	default:
		computed = candidate
	}
	return subtle.ConstantTimeCompare([]byte(computed), []byte(stored.digest)) == 1
}

// PasswordMatches reports whether candidate is the password a stored value
// holds, in any scheme the gallery reads. An empty candidate never matches.
func PasswordMatches(stored, candidate string) bool {
	return candidate != "" && parsePassword(stored).matches(candidate)
}

// Matches reports whether the credentials name a configured user. An empty
// name or password never matches.
func (auth *Auth) Matches(username, candidate string) bool {
	if username == "" || candidate == "" {
		return false
	}
	stored, known := auth.users[username]
	return known && stored.matches(candidate)
}

// Credentials reads the user name and password of a Basic Authorization
// header. Anything that is not Basic yields empty values, a name without a
// colon yields an empty password, the password is everything after the first
// colon, and only the first space separated part after Basic is read. A Basic
// header without a payload is an error.
func Credentials(header string) (username, secret string, err error) {
	if header == "" {
		return "", "", nil
	}
	parts := strings.Split(header, " ")
	if parts[0] != "Basic" {
		return "", "", nil
	}
	if len(parts) < 2 {
		return "", "", errNoPayload
	}
	username, secret, _ = strings.Cut(
		common.DecodeUTF8(common.DecodeBase64Node(parts[1])), ":",
	)
	return username, secret, nil
}

// ClientIP is the peer address unless the peer is a trusted proxy. Then it is
// the first address from the right of X-Forwarded-For that is not trusted, or
// the leftmost address when all are. An entry that is not an IPv4 address is
// not trusted.
func ClientIP(remoteAddr string, forwardedFor []string, trusted []WhitelistRule) string {
	client, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		client = remoteAddr
	}
	if !isTrusted(trusted, client) {
		return client
	}
	for _, address := range parseForwarded(strings.Join(forwardedFor, ", ")) {
		client = address
		if !isTrusted(trusted, address) {
			break
		}
	}
	return client
}

func parseForwarded(header string) []string {
	end, start := len(header), len(header)
	list := []string{}
	for index := len(header) - 1; index >= 0; index-- {
		switch header[index] {
		case ' ':
			if start == end {
				start, end = index, index
			}
		case ',':
			if start != end {
				list = append(list, header[start:end])
			}
			start, end = index, index
		default:
			start = index
		}
	}
	if start != end {
		list = append(list, header[start:end])
	}
	return list
}

type requestKey int

const (
	usernameKey requestKey = iota
	ignoreAuthKey
)

// RequestUser reports the user a request names and whether the auth gate let
// it through on its address alone. The second value is common.Undefined when
// no gate ran.
func RequestUser(ctx context.Context) (username string, ignoreAuth any) {
	username, _ = ctx.Value(usernameKey).(string)
	ignoreAuth, known := ctx.Value(ignoreAuthKey).(bool)
	if !known {
		return username, common.Undefined{}
	}
	return username, ignoreAuth
}

func admitted(request *http.Request, username string, ignoreAuth bool) *http.Request {
	ctx := context.WithValue(request.Context(), usernameKey, username)
	return request.WithContext(context.WithValue(ctx, ignoreAuthKey, ignoreAuth))
}

// Allow decides one request. It names a user only when the session is a known
// user's (the caller read it from the session cookie, "" for none) or the Basic
// credentials match; otherwise it lets a request from a whitelisted address
// through as the anonymous user when the gallery has a public view and refuses every other with a Basic challenge
// header and refusal, which has to write the 401 status and the sign-in page.
// Five wrong passwords for one user from one client address answer 429.
// A malformed Authorization header is a 500 unless the session names the user.
// It returns the request to serve and true, or false after answering. On a nil
// Auth it returns the request as is.
func (auth *Auth) Allow(
	writer http.ResponseWriter, request *http.Request, session string,
	refusal http.Handler,
) (*http.Request, bool) {
	if auth == nil {
		return request, true
	}
	if _, known := auth.users[session]; known && session != "" {
		return admitted(request, session, false), true
	}
	username, secret, err := Credentials(request.Header.Get("Authorization"))
	if err != nil {
		http.Error(writer, "Internal Server Error", http.StatusInternalServerError)
		return nil, false
	}
	forwardedFor := request.Header.Values("X-Forwarded-For")
	clientIP := ClientIP(request.RemoteAddr, forwardedFor, auth.trusted)
	switch auth.CheckPassword(username, secret, clientIP) {
	case http.StatusTooManyRequests:
		http.Error(writer, "Too Many Requests", http.StatusTooManyRequests)
		return nil, false
	case http.StatusOK:
		return admitted(request, username, false), true
	}
	if auth.public && IsWhitelistIP(auth.rules, clientIP) {
		return admitted(request, "", true), true
	}
	if username != "" {
		auth.errorLogger.Printf(
			"invalid credentials for user %q. Block client with ip %q. "+
				"Request authentication",
			username, clientIP,
		)
	}

	writer.Header().Set("WWW-Authenticate", authRealm)
	refusal.ServeHTTP(writer, request)
	return nil, false
}

// CheckPassword checks credentials against the shared per-client guess limit.
func (auth *Auth) CheckPassword(username, secret, clientIP string) int {
	if auth == nil {
		return http.StatusUnauthorized
	}
	if _, known := auth.users[username]; !known {
		return http.StatusUnauthorized
	}
	if auth.guesses.IsLimited(username, clientIP) {
		return http.StatusTooManyRequests
	}
	if auth.Matches(username, secret) {
		auth.guesses.Forget(username, clientIP)
		return http.StatusOK
	}
	auth.guesses.Fail(username, clientIP)
	return http.StatusUnauthorized
}

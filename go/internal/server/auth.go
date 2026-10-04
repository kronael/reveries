package server

import (
	"context"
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

	"github.com/reveries-gallery/reveries/go/internal/common"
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

// password is a stored password in one of the gallery's schemes.
type password struct {
	scheme passwordScheme
	salt   string
	digest string
}

// Auth decides which requests need credentials and whether they match.
type Auth struct {
	users map[string]password
	rules []WhitelistRule
	log   *log.Logger
}

// NewAuth builds the basic auth gate, or returns nil when there are no users:
// without users every request is allowed, whatever the rules say.
//
// A nil rules slice selects the default rules. An empty one allows every
// client without credentials, because an address no rule names is allowed.
// The later of two users with one name wins.
func NewAuth(users []User, rules []Rule, logger *log.Logger) *Auth {
	if len(users) == 0 {
		if len(rules) > 0 {
			logger.Printf("server.auth.rules has no effect without users")
		}
		return nil
	}
	if rules == nil {
		rules = DefaultIPWhitelistRules()
	}
	if len(rules) == 0 {
		logger.Printf(
			"server.auth.rules is empty: every client is allowed without credentials",
		)
	}

	auth := &Auth{
		users: map[string]password{},
		rules: CompileRules(rules),
		log:   logger,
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

// jsSubstring is String.prototype.substring on UTF-16 units: both bounds are
// clamped to the text and a start behind the end swaps them.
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
// colon yields an empty password, and only the first space separated part
// after Basic is read. A Basic header without a payload is an error, as the
// TypeScript server crashes on it.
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
	fields := strings.Split(common.DecodeUTF8(common.DecodeBase64Node(parts[1])), ":")
	if len(fields) > 1 {
		secret = fields[1]
	}
	return fields[0], secret, nil
}

// ClientIP names the client as a server that trusts every proxy does: the
// leftmost X-Forwarded-For entry, else the peer address.
func ClientIP(remoteAddr string, forwardedFor []string) string {
	peer, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		peer = remoteAddr
	}
	addresses := append([]string{peer}, parseForwarded(strings.Join(forwardedFor, ", "))...)
	return addresses[len(addresses)-1]
}

// parseForwarded splits an X-Forwarded-For value from its end, rightmost entry
// first. A comma closes an entry, a space only trims at the edges of one.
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

// WithUser names the user of every request from its credentials, before and
// whether or not they are checked, so a request from a whitelisted address
// can still carry a name. A malformed Authorization header is a 500.
func WithUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		username, _, err := Credentials(request.Header.Get("Authorization"))
		if err != nil {
			http.Error(writer, "Internal Server Error", http.StatusInternalServerError)
			return
		}
		if username != "" {
			request = request.WithContext(
				context.WithValue(request.Context(), usernameKey, username),
			)
		}
		next.ServeHTTP(writer, request)
	})
}

// Middleware lets a request through when its address is whitelisted or its
// credentials match, and answers 401 with a Basic challenge otherwise. On a
// nil Auth it returns next unchanged.
func (auth *Auth) Middleware(next http.Handler) http.Handler {
	if auth == nil {
		return next
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		clientIP := ClientIP(request.RemoteAddr, request.Header.Values("X-Forwarded-For"))
		ignoreAuth := IsWhitelistIP(auth.rules, clientIP)
		request = request.WithContext(
			context.WithValue(request.Context(), ignoreAuthKey, ignoreAuth),
		)
		if ignoreAuth {
			next.ServeHTTP(writer, request)
			return
		}

		username, secret, err := Credentials(request.Header.Get("Authorization"))
		if err == nil && username != "" {
			if auth.Matches(username, secret) {
				next.ServeHTTP(writer, request)
				return
			}
			auth.log.Printf(
				"invalid credentials for user '%s'. Block client with ip %s. "+
					"Request authentication",
				username, clientIP,
			)
		}

		writer.Header().Set("WWW-Authenticate", authRealm)
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		writer.WriteHeader(http.StatusUnauthorized)
		_, _ = writer.Write([]byte("Authentication required"))
	})
}

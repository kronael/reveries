package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const (
	sessionCookie = "reveries_session"
	sessionLife   = 30 * 24 * time.Hour
	pendingLife   = 10 * time.Minute
	returnLimit   = 2048
)

type session struct {
	username string
	expires  time.Time
}

type pendingSignIn struct {
	returnTo string
	invite   string
}

type sessionStore struct {
	mutex   sync.Mutex
	byToken map[string]session
	key     []byte
}

func newSessionStore() *sessionStore {
	return &sessionStore{byToken: map[string]session{}, key: []byte(rand.Text() + rand.Text())}
}

func (store *sessionStore) dropExpired(now time.Time) {
	for token, held := range store.byToken {
		if now.After(held.expires) {
			delete(store.byToken, token)
		}
	}
}

func (store *sessionStore) start(username string) string {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	now := time.Now()
	store.dropExpired(now)
	token := rand.Text() + rand.Text()
	store.byToken[token] = session{username: username, expires: now.Add(sessionLife)}
	return token
}

// begin returns the provider state and the signed cookie that remembers the
// sign-in. The server keeps nothing, so strangers cannot use up its places.
func (store *sessionStore) begin(provider, returnTo, invite string) (state, cookie string) {
	state = rand.Text()
	expires := strconv.FormatInt(time.Now().Add(pendingLife).Unix(), 10)
	held := strings.Join([]string{state, provider, expires, invite, returnTo}, "\n")
	return state, base64.RawURLEncoding.EncodeToString(append(store.sign(held), held...))
}

func (store *sessionStore) sign(text string) []byte {
	mac := hmac.New(sha256.New, store.key)
	mac.Write([]byte(text))
	return mac.Sum(nil)
}

func (store *sessionStore) open(cookie string) (string, bool) {
	data, err := base64.RawURLEncoding.DecodeString(cookie)
	if err != nil || len(data) < sha256.Size {
		return "", false
	}
	held := string(data[sha256.Size:])
	return held, hmac.Equal(data[:sha256.Size], store.sign(held))
}

func (store *sessionStore) pending(cookie, provider, state string) (pendingSignIn, bool) {
	held, valid := store.open(cookie)
	parts := strings.SplitN(held, "\n", 5)
	if !valid || len(parts) < 5 || parts[0] != state || parts[1] != provider {
		return pendingSignIn{}, false
	}
	expires, err := strconv.ParseInt(parts[2], 10, 64)
	return pendingSignIn{invite: parts[3], returnTo: parts[4]}, err == nil && time.Now().Unix() < expires
}

func (store *sessionStore) endUser(username string) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	for token, held := range store.byToken {
		if held.username == username {
			delete(store.byToken, token)
		}
	}
}

func (store *sessionStore) user(token string) string {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	held, found := store.byToken[token]
	if !found {
		return ""
	}
	if time.Now().After(held.expires) {
		delete(store.byToken, token)
		return ""
	}
	return held.username
}

func (store *sessionStore) end(token string) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	delete(store.byToken, token)
}

func (gallery *Gallery) sessionUser(request *http.Request) string {
	cookie, err := request.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return gallery.sessions.user(cookie.Value)
}

func (gallery *Gallery) startSession(writer http.ResponseWriter, username string) {
	token := gallery.sessions.start(username)
	gallery.setCookie(writer, sessionCookie, token, int(sessionLife/time.Second))
}

func (gallery *Gallery) setCookie(writer http.ResponseWriter, name, value string, maxAge int) *http.Cookie {
	publicURL, _ := url.Parse(gallery.config.Server.PublicURL)
	cookie := &http.Cookie{
		Name: name, Value: value, Path: gallery.publicBase(), MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: publicURL.Scheme != "http",
	}
	http.SetCookie(writer, cookie)
	return cookie
}

func (gallery *Gallery) publicBase() string {
	publicURL := gallery.config.Server.PublicURL
	if publicURL == "" {
		return gallery.basePath
	}
	// validated at load
	parsed, _ := url.Parse(publicURL)
	return server.BrowserBasePath(parsed.Path)
}

func safeReturn(base, value string) string {
	path, _, _ := strings.Cut(value, "?")
	inside := strings.HasPrefix(value, base)
	plain := !strings.Contains(value, `\`) && !strings.Contains(value, "//") &&
		!strings.ContainsFunc(value, unicode.IsControl)
	climbs := slices.Contains(strings.Split(path, "/"), "..")
	if inside && plain && !climbs && len(value) <= returnLimit {
		return value
	}
	return base
}

func (gallery *Gallery) handleSignIn(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodPost {
		gallery.handlePasswordSignIn(writer, request)
		return
	}
	query := request.URL.Query()
	if query.Has("invite") {
		if gallery.openInvite(writer, request, query.Get("invite")) {
			return
		}
		if !gallery.isInviteActive(query.Get("invite")) || !gallery.canJoin() {
			gallery.refuseInvite(writer, false)
			return
		}
	}
	returnTo := safeReturn(gallery.publicBase(), query.Get("return"))
	gallery.renderSignIn(writer, http.StatusOK, returnTo, returnTo, query.Get("invite"), "")
}

func (gallery *Gallery) handlePasswordSignIn(writer http.ResponseWriter, request *http.Request) {
	if err := parseForm(writer, request); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	username := request.PostFormValue("username")
	returnTo := safeReturn(gallery.publicBase(), request.PostFormValue("return"))
	address := server.ClientIP(request.RemoteAddr, request.Header.Values("X-Forwarded-For"), gallery.trusted)
	gallery.usersMutex.Lock()
	status := gallery.access().auth.CheckPassword(username, request.PostFormValue("password"), address)
	if status == http.StatusOK {
		gallery.startSession(writer, username)
	}
	gallery.usersMutex.Unlock()
	if status != http.StatusOK {
		gallery.refusedSignIn(request, fmt.Sprintf("invalid credentials for user %q", username))
		message := "Incorrect username or password."
		if status == http.StatusTooManyRequests {
			message = "Too many attempts. Try again in 15 minutes."
		}
		gallery.renderSignIn(writer, status, returnTo, returnTo, "", message)
		return
	}
	writer.Header().Set("Cache-Control", "no-store")
	redirect(writer, returnTo)
}

// failedSignIn logs a sign-in that failed through no fault of the client, at
// most once a minute and with no address to block.
func (gallery *Gallery) failedSignIn(line string) {
	gallery.guesses.Report(gallery.errorLogger, "unavailable", line)
}

// refusedSignIn counts a sign-in that a stranger can make fail, and logs it
// with the address at most once a minute.
func (gallery *Gallery) refusedSignIn(request *http.Request, line string) {
	address := server.ClientIP(request.RemoteAddr, request.Header.Values("X-Forwarded-For"), gallery.trusted)
	gallery.guesses.Report(gallery.errorLogger, address, fmt.Sprintf("%s. Block client with ip %q", line, address))
}

func shareIndex(users []userConfig, token string) int {
	return slices.IndexFunc(users, func(user userConfig) bool {
		return user.Share != "" && user.Share == token
	})
}

func (gallery *Gallery) handleShareSignIn(writer http.ResponseWriter, request *http.Request) {
	gallery.usersMutex.Lock()
	users := gallery.access().users
	index := shareIndex(users, request.PathValue("token"))
	if index < 0 {
		gallery.usersMutex.Unlock()
		err := pages.Denied(writer, http.StatusNotFound, pages.DeniedData{
			AssetBase: gallery.publicBase(),
			Title:     "This share link is not valid",
			Hint:      "It may have been removed. Ask the person who sent it for a new link.",
		})
		if err != nil {
			writeError(writer, http.StatusNotFound, "This share link is not valid")
		}
		return
	}
	user := users[index]
	member := userIndex(users, gallery.sessionUser(request))
	if member < 0 || users[member].Share != "" || users[member].Filter != nil {
		gallery.startSession(writer, user.Username)
	}
	gallery.usersMutex.Unlock()
	http.Redirect(writer, request, gallery.publicBase()+"photos?q="+url.QueryEscape(*user.Filter),
		http.StatusSeeOther)
}

func (gallery *Gallery) refuse(writer http.ResponseWriter, request *http.Request) {
	base := gallery.publicBase()
	requested := safeReturn(base, strings.TrimSuffix(base, "/")+request.URL.RequestURI())
	status := http.StatusUnauthorized
	formReturn := base
	read := request.Method == http.MethodGet || request.Method == http.MethodHead
	home := request.URL.Path == "/" && request.Header.Get("Authorization") == ""
	browser := request.Header.Get("Sec-Fetch-Mode") == "navigate" ||
		strings.Contains(request.Header.Get("Accept"), "text/html")
	if browser || (read && home) {
		writer.Header().Del("WWW-Authenticate")
		if read {
			formReturn = requested
		}
	}
	if read && home {
		status = http.StatusOK
	}
	gallery.renderSignIn(writer, status, formReturn, requested, "", "")
}

func (gallery *Gallery) renderSignIn(
	writer http.ResponseWriter, status int, formReturn, returnTo, invite, message string,
) {
	data := pages.SignInData{
		AssetBase: gallery.publicBase(), Return: formReturn, Next: returnTo, Invite: invite, Error: message,
		PasskeyHost: gallery.passkeyHost(),
	}
	if invites := gallery.access().invites; invite != "" {
		if index := inviteIndex(invites, invite); index >= 0 {
			data.Returning = invites[index].User != ""
		}
		data.Member = gallery.publicBase() + "auth/sign-in?return=" + url.QueryEscape(gallery.publicBase()+"join/"+url.PathEscape(invite))
	}
	query := url.Values{"return": {returnTo}}
	if invite != "" {
		setInviteHeaders(writer)
		query = url.Values{"invite": {invite}}
	}
	for _, name := range gallery.providerNames() {
		provider := pages.SignInProvider{
			Label: gallery.config.Server.Auth.label(name),
			Href:  gallery.publicBase() + "auth/" + name + "?" + query.Encode(),
		}
		if name == "google" {
			data.Providers = slices.Insert(data.Providers, 0, provider)
		} else {
			data.Providers = append(data.Providers, provider)
		}
	}
	if err := pages.SignIn(writer, status, data); err != nil {
		gallery.errorf("Failed to serve the sign-in page: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError,
			"Failed to serve the sign-in page. Please see server logs for details")
	}
}

func (gallery *Gallery) handleLogout(writer http.ResponseWriter, request *http.Request) {
	if cookie, err := request.Cookie(sessionCookie); err == nil {
		gallery.sessions.end(cookie.Value)
	}
	cookie := gallery.setCookie(writer, sessionCookie, "", -1)
	// Previews the browser keeps would stay readable. Over http a browser
	// ignores the header.
	if cookie.Secure {
		writer.Header().Set("Clear-Site-Data", `"cache"`)
	}
	redirect(writer, "../")
}

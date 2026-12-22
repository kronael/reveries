package main

import (
	"crypto/rand"
	"net/http"
	"net/url"
	"slices"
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
	pendingLimit  = 1000
	returnLimit   = 2048
)

type session struct {
	username string
	expires  time.Time
}

type pendingSignIn struct {
	provider string
	returnTo string
	invite   string
	expires  time.Time
}

type sessionStore struct {
	mutex   sync.Mutex
	byToken map[string]session
	pending map[string]pendingSignIn
}

func newSessionStore() *sessionStore {
	return &sessionStore{
		byToken: map[string]session{},
		pending: map[string]pendingSignIn{},
	}
}

func (store *sessionStore) dropExpired(now time.Time) {
	for token, held := range store.byToken {
		if now.After(held.expires) {
			delete(store.byToken, token)
		}
	}
	for state, held := range store.pending {
		if now.After(held.expires) {
			delete(store.pending, state)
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

func (store *sessionStore) begin(provider, returnTo, invite string) (string, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	now := time.Now()
	store.dropExpired(now)
	if len(store.pending) >= pendingLimit {
		return "", false
	}
	state := rand.Text() + rand.Text()
	store.pending[state] = pendingSignIn{
		provider: provider, returnTo: returnTo, invite: invite,
		expires: now.Add(pendingLife),
	}
	return state, true
}

func (store *sessionStore) take(state string) (pendingSignIn, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	held, found := store.pending[state]
	delete(store.pending, state)
	return held, found && time.Now().Before(held.expires)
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

func (gallery *Gallery) setCookie(writer http.ResponseWriter, name, value string, maxAge int) {
	publicURL, _ := url.Parse(gallery.config.Server.PublicURL)
	http.SetCookie(writer, &http.Cookie{
		Name: name, Value: value, Path: gallery.publicBase(), MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: publicURL.Scheme != "http",
	})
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
		if !gallery.isInviteActive(query.Get("invite")) || len(gallery.providerNames()) == 0 {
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
	gallery.startSession(writer, user.Username)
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
		AssetBase: gallery.publicBase(), Return: formReturn, Invite: invite, Error: message,
	}
	query := url.Values{"return": {returnTo}}
	if invite != "" {
		setInviteHeaders(writer)
		query = url.Values{"invite": {invite}}
	}
	for _, name := range gallery.providerNames() {
		provider := pages.SignInProvider{
			Label: providers[name].label,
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
	gallery.setCookie(writer, sessionCookie, "", -1)
	redirect(writer, "../")
}

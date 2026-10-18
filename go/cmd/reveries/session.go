package main

import (
	"crypto/rand"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/server"
	"github.com/reveries-gallery/reveries/go/internal/server/pages"
)

const (
	sessionCookie = "reveries_session"
	sessionLife   = 30 * 24 * time.Hour
)

type session struct {
	username string
	expires  time.Time
}

type sessionStore struct {
	mutex   sync.Mutex
	byToken map[string]session
}

func newSessionStore() *sessionStore {
	return &sessionStore{byToken: map[string]session{}}
}

func (store *sessionStore) start(username string) string {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	now := time.Now()
	for token, held := range store.byToken {
		if now.After(held.expires) {
			delete(store.byToken, token)
		}
	}
	token := rand.Text() + rand.Text()
	store.byToken[token] = session{username: username, expires: now.Add(sessionLife)}
	return token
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
	http.SetCookie(writer, &http.Cookie{
		Name: name, Value: value, Path: gallery.publicBase(), MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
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
	plain := !strings.Contains(value, `\`) && !strings.Contains(value, "//")
	climbs := slices.Contains(strings.Split(path, "/"), "..")
	if inside && plain && !climbs {
		return value
	}
	return base
}

func (gallery *Gallery) handleSignIn(writer http.ResponseWriter, request *http.Request) {
	data := pages.SignInData{
		Return: safeReturn(gallery.publicBase(), request.URL.Query().Get("return")),
	}
	if err := pages.SignIn(writer, http.StatusOK, data); err != nil {
		gallery.logf("Failed to serve the sign-in page: %s", server.ErrorChain(err))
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

package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const (
	stateCookie = "reveries_state"
	inviteLife  = 7 * 24 * time.Hour
)

type provider struct {
	label, authorize, token, identity, idField, scope string
	proof                                             bool
}

var providers = map[string]provider{
	"facebook": {
		label:     "Facebook",
		authorize: "https://www.facebook.com/v25.0/dialog/oauth",
		token:     "https://graph.facebook.com/v25.0/oauth/access_token",
		identity:  "https://graph.facebook.com/v25.0/me?fields=id",
		idField:   "id",
		proof:     true,
	},
	"google": {
		label:     "Google",
		authorize: "https://accounts.google.com/o/oauth2/v2/auth",
		token:     "https://oauth2.googleapis.com/token",
		identity:  "https://openidconnect.googleapis.com/v1/userinfo",
		idField:   "sub",
		scope:     "openid",
	},
}

var providerClient = &http.Client{Timeout: 10 * time.Second}

func (gallery *Gallery) oauthRoutes() map[string]http.Handler {
	routes := map[string]http.Handler{}
	for name := range providers {
		routes["/auth/"+name] = methods(
			gallery.providerRoute(name, gallery.handleProviderStart),
			http.MethodGet, http.MethodHead,
		)
		routes["/auth/"+name+"/callback"] = methods(
			gallery.providerRoute(name, gallery.handleProviderCallback),
			http.MethodGet, http.MethodHead,
		)
	}
	return routes
}

func (gallery *Gallery) providerRoute(
	name string, handle func(http.ResponseWriter, *http.Request, string, providerConfig),
) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		auth := gallery.config.Server.Auth
		if auth == nil || auth.provider(name) == nil {
			writeError(writer, http.StatusNotFound, "Unknown sign-in provider")
			return
		}
		handle(writer, request, name, *auth.provider(name))
	})
}

func (gallery *Gallery) providerNames() []string {
	auth := gallery.config.Server.Auth
	names := []string{}
	if auth == nil {
		return names
	}
	for _, name := range slices.Sorted(maps.Keys(providers)) {
		if auth.provider(name) != nil {
			names = append(names, name)
		}
	}
	return names
}

func (gallery *Gallery) links(user userConfig) []pages.Link {
	links := []pages.Link{}
	for _, name := range gallery.providerNames() {
		links = append(links, pages.Link{
			Name: name, Label: providers[name].label, Linked: *user.link(name) != "",
		})
	}
	return links
}

func (gallery *Gallery) inviteLink(token string) string {
	return strings.TrimSuffix(gallery.config.Server.PublicURL, "/") + "/auth/sign-in?invite=" + token
}

func inviteNote(user userConfig) string {
	invited, err := time.Parse(time.RFC3339, user.Invited)
	until := invited.Add(inviteLife)
	if err != nil || !time.Now().Before(until) {
		return "expired"
	}
	return "valid until " + until.UTC().Format("2006-01-02 15:04 UTC")
}

func (gallery *Gallery) callbackURL(name string) string {
	return strings.TrimSuffix(gallery.config.Server.PublicURL, "/") + "/auth/" + name + "/callback"
}

func (gallery *Gallery) handleProviderStart(
	writer http.ResponseWriter, request *http.Request, name string, settings providerConfig,
) {
	query := request.URL.Query()
	invite := query.Get("invite")
	if invite != "" && inviteIndex(gallery.access().users, invite) < 0 {
		gallery.refuseInvite(writer, request)
		return
	}
	returnTo := safeReturn(gallery.publicBase(), query.Get("return"))
	state, began := gallery.sessions.begin(name, returnTo, invite)
	if !began {
		writeError(writer, http.StatusServiceUnavailable, "Too many sign-ins are waiting. Try again later")
		return
	}
	gallery.setCookie(writer, stateCookie, state, int(pendingLife/time.Second))

	dialog := url.Values{
		"client_id":     {settings.ClientID},
		"redirect_uri":  {gallery.callbackURL(name)},
		"response_type": {"code"},
		"state":         {state},
	}
	if scope := providers[name].scope; scope != "" {
		dialog.Set("scope", scope)
	}
	redirect(writer, providers[name].authorize+"?"+dialog.Encode())
}

func (gallery *Gallery) handleProviderCallback(
	writer http.ResponseWriter, request *http.Request, name string, settings providerConfig,
) {
	cookie, err := request.Cookie(stateCookie)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "The sign-in did not start here")
		return
	}
	gallery.setCookie(writer, stateCookie, "", -1)
	query := request.URL.Query()
	pending, found := gallery.sessions.take(cookie.Value)
	if !found || pending.provider != name || query.Get("state") != cookie.Value {
		writeError(writer, http.StatusBadRequest, "The sign-in expired or did not start here")
		return
	}
	id, err := gallery.fetchIdentity(name, settings, query.Get("code"))
	if err != nil {
		gallery.errorf("Failed to sign in with %s: %s", name, server.ErrorChain(err))
		writeError(writer, http.StatusBadRequest, "The sign-in with the provider failed")
		return
	}
	if pending.invite != "" {
		if err := gallery.bindInvite(pending.invite, name, id); err != nil {
			gallery.errorf("Failed to bind a %s account: %s", name, server.ErrorChain(err))
			gallery.refuseInvite(writer, request)
			return
		}
	}
	users := gallery.access().users
	index := slices.IndexFunc(users, func(user userConfig) bool {
		return *user.link(name) == id
	})
	if index < 0 {
		data := pages.NoUserData{
			AssetBase: gallery.publicBase(),
			Provider:  providers[name].label, ID: id, SignIn: gallery.publicBase() + "auth/sign-in",
		}
		if err := pages.NoUser(writer, http.StatusForbidden, data); err != nil {
			gallery.errorf("Failed to serve the no-user page: %s", server.ErrorChain(err))
			writeError(writer, http.StatusInternalServerError,
				"Failed to serve the no-user page. Please see server logs for details")
		}
		return
	}
	gallery.startSession(writer, users[index].Username)
	redirect(writer, pending.returnTo)
}

func (gallery *Gallery) refuseInvite(writer http.ResponseWriter, request *http.Request) {
	const title = "This invite link is not valid"
	if strings.Contains(request.Header.Get("Accept"), "text/html") {
		err := pages.Denied(writer, http.StatusBadRequest, pages.DeniedData{
			AssetBase: gallery.publicBase(),
			Title:     title,
			Hint:      "Ask your gallery admin for a new invite link.",
		})
		if err == nil {
			return
		}
	}
	writeError(writer, http.StatusBadRequest, title)
}

func (gallery *Gallery) fetchIdentity(name string, settings providerConfig, code string) (string, error) {
	if code == "" {
		return "", errors.New("the provider sent no code")
	}
	spec := providers[name]
	form := url.Values{
		"client_id":     {settings.ClientID},
		"client_secret": {settings.ClientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {gallery.callbackURL(name)},
	}
	tokenRequest, err := http.NewRequest(http.MethodPost, spec.token, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	tokenRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	granted, err := fetchJSON(tokenRequest)
	if err != nil {
		return "", err
	}
	token, _ := granted["access_token"].(string)
	if token == "" {
		return "", errors.New("the token answer has no access_token")
	}

	identity, err := url.Parse(spec.identity)
	if err != nil {
		return "", err
	}
	if spec.proof {
		mac := hmac.New(sha256.New, []byte(settings.ClientSecret))
		mac.Write([]byte(token))
		query := identity.Query()
		query.Set("appsecret_proof", hex.EncodeToString(mac.Sum(nil)))
		identity.RawQuery = query.Encode()
	}
	identityRequest, err := http.NewRequest(http.MethodGet, identity.String(), nil)
	if err != nil {
		return "", err
	}
	identityRequest.Header.Set("Authorization", "Bearer "+token)
	account, err := fetchJSON(identityRequest)
	if err != nil {
		return "", err
	}
	id, _ := account[spec.idField].(string)
	if id == "" {
		return "", fmt.Errorf("the identity answer has no %s string", spec.idField)
	}
	return id, nil
}

func fetchJSON(request *http.Request) (map[string]any, error) {
	response, err := providerClient.Do(request)
	if err != nil {
		return nil, err
	}
	// close error unactionable
	defer response.Body.Close() //nolint:errcheck
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", request.URL.Host, response.StatusCode)
	}
	var body map[string]any
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body)
	return body, err
}

func (gallery *Gallery) bindInvite(token, name, id string) error {
	return gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := inviteIndex(users, token)
		if index < 0 {
			return nil, errors.New("the invite is gone or has expired")
		}
		*users[index].link(name) = id
		users[index].Invite, users[index].Invited = "", ""
		return users, nil
	})
}

func inviteIndex(users []userConfig, token string) int {
	return slices.IndexFunc(users, func(user userConfig) bool {
		invited, err := time.Parse(time.RFC3339, user.Invited)
		return user.Invite != "" && user.Invite == token &&
			err == nil && time.Now().Before(invited.Add(inviteLife))
	})
}

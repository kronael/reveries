package main

import (
	"context"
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

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const stateCookie = "reveries_state"

var providers = map[string]string{"facebook": "Facebook", "google": "Google", "oidc": ""}

var (
	googleIssuer     = "https://accounts.google.com"
	facebookEndpoint = oauth2.Endpoint{
		AuthURL:   "https://www.facebook.com/v25.0/dialog/oauth",
		TokenURL:  "https://graph.facebook.com/v25.0/oauth/access_token",
		AuthStyle: oauth2.AuthStyleInParams,
	}
	facebookIdentity = "https://graph.facebook.com/v25.0/me"
)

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
			Name: name, Label: gallery.config.Server.Auth.label(name), Linked: *user.link(name) != "",
		})
	}
	if gallery.passkeys != nil || len(user.Passkeys) > 0 {
		links = append(links, pages.Link{Name: "passkey", Label: "Passkey", Linked: len(user.Passkeys) > 0})
	}
	return links
}

func (gallery *Gallery) callbackURL(name string) string {
	return strings.TrimSuffix(gallery.config.Server.PublicURL, "/") + "/auth/" + name + "/callback"
}

func (gallery *Gallery) handleProviderStart(
	writer http.ResponseWriter, request *http.Request, name string, settings providerConfig,
) {
	query := request.URL.Query()
	invite := query.Get("invite")
	if query.Has("invite") {
		setInviteHeaders(writer)
		if !gallery.isInviteActive(invite) {
			gallery.refuseInvite(writer, false)
			return
		}
	}
	client, _, err := gallery.oauthClient(name, settings)
	if err != nil {
		gallery.failedSignIn(fmt.Sprintf("Failed to reach %s: %s", name, server.ErrorChain(err)))
		writeError(writer, http.StatusBadGateway, "The sign-in service does not answer. Try again later")
		return
	}
	returnTo := safeReturn(gallery.publicBase(), query.Get("return"))
	state, held := gallery.sessions.begin(name, returnTo, invite)
	gallery.setCookie(writer, stateCookie, held, int(pendingLife/time.Second))
	redirect(writer, client.AuthCodeURL(state, oidc.Nonce(state)))
}

// oauthClient reads the addresses of an OIDC issuer on first use, so the
// gallery starts while the issuer is down.
func (gallery *Gallery) oauthClient(name string, settings providerConfig) (*oauth2.Config, *oidc.Provider, error) {
	client := &oauth2.Config{
		ClientID: settings.ClientID, ClientSecret: settings.ClientSecret,
		RedirectURL: gallery.callbackURL(name),
	}
	if name == "facebook" {
		client.Endpoint = facebookEndpoint
		return client, nil, nil
	}
	found, known := gallery.issuers.Load(name)
	if !known {
		issuer, err := oidc.NewProvider(oidc.ClientContext(context.Background(), providerClient), settings.Issuer)
		if err != nil {
			return nil, nil, err
		}
		found, _ = gallery.issuers.LoadOrStore(name, issuer)
	}
	issuer := found.(*oidc.Provider)
	client.Endpoint = issuer.Endpoint()
	client.Scopes = []string{oidc.ScopeOpenID}
	return client, issuer, nil
}

func (gallery *Gallery) handleProviderCallback(
	writer http.ResponseWriter, request *http.Request, name string, settings providerConfig,
) {
	setInviteHeaders(writer)
	cookie, err := request.Cookie(stateCookie)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "The sign-in did not start here")
		return
	}
	gallery.setCookie(writer, stateCookie, "", -1)
	query := request.URL.Query()
	pending, found := gallery.sessions.pending(cookie.Value, name, query.Get("state"))
	if !found {
		writeError(writer, http.StatusBadRequest, "The sign-in expired or did not start here")
		return
	}
	id, err := gallery.fetchIdentity(request.Context(), name, settings, query.Get("code"), query.Get("state"))
	if err != nil {
		line := fmt.Sprintf("Failed to sign in with %s: %s", name, server.ErrorChain(err))
		if isOutage(err) {
			gallery.failedSignIn(line)
		} else {
			gallery.refusedSignIn(request, line)
		}
		writeError(writer, http.StatusBadRequest, "The sign-in with the provider failed")
		return
	}
	if users := gallery.access().users; pending.invite != "" && !gallery.isSignInLink(pending.invite) &&
		slices.ContainsFunc(users, func(user userConfig) bool { return *user.link(name) == id }) {
		// Somebody who has an account signs in to it and gets the access there.
		pending = pendingSignIn{returnTo: gallery.publicBase() + "join/" + url.PathEscape(pending.invite)}
	}
	if pending.invite != "" {
		username, err := gallery.linkInvited(pending.invite, name, id)
		switch {
		case errors.Is(err, errInviteUnavailable), errors.Is(err, errInviteLinked):
			gallery.refuseInvite(writer, errors.Is(err, errInviteLinked))
		case err != nil:
			gallery.errorf("Failed to save an invited account: %s", server.ErrorChain(err))
			writeError(writer, http.StatusInternalServerError, "Failed to save the invited account")
		default:
			gallery.usersMutex.Lock()
			users := gallery.access().users
			index := userIndex(users, username)
			if index < 0 || *users[index].link(name) != id {
				gallery.usersMutex.Unlock()
				gallery.refuseInvite(writer, false)
				return
			}
			gallery.startSession(writer, username)
			gallery.usersMutex.Unlock()
			redirect(writer, gallery.publicBase()+"photos")
		}
		return
	}
	gallery.usersMutex.Lock()
	defer gallery.usersMutex.Unlock()
	users := gallery.access().users
	index := slices.IndexFunc(users, func(user userConfig) bool {
		return *user.link(name) == id
	})
	if index < 0 {
		data := pages.NoUserData{
			AssetBase: gallery.publicBase(),
			Provider:  gallery.config.Server.Auth.label(name), ID: id, SignIn: gallery.publicBase() + "auth/sign-in",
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

// providerDown is the answer of a provider that cannot serve.
type providerDown string

func (down providerDown) Error() string { return string(down) }

// isOutage says that the provider could not answer, as opposed to refusing.
func isOutage(err error) bool {
	if answer, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
		return answer.Response.StatusCode >= http.StatusInternalServerError
	}
	_, unreachable := errors.AsType[*url.Error](err)
	_, down := errors.AsType[providerDown](err)
	// go-oidc drops the cause of a failed fetch of the keys
	return unreachable || down || strings.Contains(err.Error(), "fetching keys ")
}

func (gallery *Gallery) linkInvited(token, name, id string) (string, error) {
	current := gallery.access()
	if slices.ContainsFunc(current.users, func(user userConfig) bool { return *user.link(name) == id }) {
		return "", errInviteLinked
	}
	username := newUsername()
	if index := inviteIndex(current.invites, token); index >= 0 && current.invites[index].User != "" {
		username = current.invites[index].User
	}
	return username, gallery.redeemInvite(token, username, func(user *userConfig) error {
		*user.link(name) = id
		return nil
	})
}

func setInviteHeaders(writer http.ResponseWriter) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Referrer-Policy", "no-referrer")
}

func (gallery *Gallery) refuseInvite(writer http.ResponseWriter, linked bool) {
	setInviteHeaders(writer)
	data := pages.DeniedData{
		AssetBase: gallery.publicBase(),
		Title:     "This invite is used up or has ended",
		Hint:      "If you joined already, go to the gallery and sign in. If not, ask the person who sent it for a new one.",
		Back:      gallery.publicBase(),
	}
	if linked {
		data.Title = "You can sign in with this account already"
		data.Hint = "You do not need the link. Go to the gallery and sign in."
		data.Back = gallery.publicBase() + "auth/sign-in"
	}
	if err := pages.Denied(writer, http.StatusBadRequest, data); err != nil {
		writeError(writer, http.StatusBadRequest, data.Title)
	}
}

func (gallery *Gallery) fetchIdentity(
	ctx context.Context, name string, settings providerConfig, code, state string,
) (string, error) {
	client, issuer, err := gallery.oauthClient(name, settings)
	if err != nil {
		return "", err
	}
	ctx = oidc.ClientContext(ctx, providerClient)
	token, err := client.Exchange(ctx, code)
	if err != nil {
		return "", err
	}
	if issuer == nil {
		return fetchFacebookID(ctx, settings, token.AccessToken)
	}
	signed, _ := token.Extra("id_token").(string)
	identity, err := issuer.Verifier(&oidc.Config{ClientID: settings.ClientID}).Verify(ctx, signed)
	if err != nil {
		return "", err
	}
	if identity.Nonce != state || identity.Subject == "" {
		return "", errors.New("the identity is not the answer to this sign-in")
	}
	if name == "oidc" {
		return settings.Issuer + " " + identity.Subject, nil
	}
	return identity.Subject, nil
}

func fetchFacebookID(ctx context.Context, settings providerConfig, token string) (string, error) {
	mac := hmac.New(sha256.New, []byte(settings.ClientSecret))
	mac.Write([]byte(token))
	query := url.Values{"fields": {"id"}, "appsecret_proof": {hex.EncodeToString(mac.Sum(nil))}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, facebookIdentity+"?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := providerClient.Do(request)
	if err != nil {
		return "", err
	}
	// close error unactionable
	defer response.Body.Close() //nolint:errcheck
	if response.StatusCode >= http.StatusInternalServerError {
		return "", providerDown(fmt.Sprintf("%s answered %d", request.URL.Host, response.StatusCode))
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answered %d", request.URL.Host, response.StatusCode)
	}
	var account struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&account); err != nil {
		return "", err
	}
	if account.ID == "" {
		return "", errors.New("the identity answer has no id")
	}
	return account.ID, nil
}

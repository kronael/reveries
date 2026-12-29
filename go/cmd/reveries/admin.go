package main

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const (
	formSize = 1 << 16
)

func (gallery *Gallery) adminRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"/admin": methods(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			redirect(writer, "admin/")
		}), http.MethodGet, http.MethodHead),
		"/admin/{$}":             gallery.adminPage("users"),
		"/admin/users/{name}":    gallery.adminPage("user"),
		"/admin/create-user":     gallery.adminPage("create-user"),
		"/admin/invites/{token}": gallery.adminPage("invite"),
		"/admin/create-invite":   gallery.adminPage("create-invite"),
		"/admin/links":           gallery.adminPage("links"),
		"/admin/links/{link}":    gallery.adminPage("link"),
		"/admin/links/{link}/stop": methods(
			http.HandlerFunc(gallery.handleAdminLinkStop), http.MethodPost,
		),
		"/admin/access": gallery.adminPage("access"),
		"/admin/users": methods(
			http.HandlerFunc(gallery.handleAdminSave), http.MethodPost,
		),
		"/admin/users/{name}/delete": methods(
			http.HandlerFunc(gallery.handleAdminDelete), http.MethodPost,
		),
		"/admin/invites": methods(
			http.HandlerFunc(gallery.handleAdminInvites), http.MethodGet, http.MethodHead, http.MethodPost,
		),
		"/admin/invites/{token}/revoke": methods(
			http.HandlerFunc(gallery.handleAdminInviteRevoke), http.MethodPost,
		),
		"/admin/users/{name}/sign-in-link": methods(
			http.HandlerFunc(gallery.handleAdminSignInLink), http.MethodPost,
		),
		"/admin/users/{name}/share": methods(
			http.HandlerFunc(gallery.handleAdminShare), http.MethodPost,
		),
		"/admin/users/{name}/cancel-share": methods(
			http.HandlerFunc(gallery.handleAdminCancelShare), http.MethodPost,
		),
		"/admin/users/{name}/unlink/{provider}": methods(
			http.HandlerFunc(gallery.handleAdminUnlink), http.MethodPost,
		),
		"/admin/": http.NotFoundHandler(),
	}
}

func (gallery *Gallery) admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !gallery.isAdmin(request) {
			if err := pages.Denied(writer, http.StatusForbidden, pages.DeniedData{
				AssetBase: gallery.publicBase(),
				Title:     "Only an admin may open this page", Back: gallery.publicBase()}); err != nil {
				writeError(writer, http.StatusForbidden, "Only an admin may open this page")
			}
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func (gallery *Gallery) isAdmin(request *http.Request) bool {
	username := server.RequestUser(request.Context())
	if username == "" {
		return false
	}
	return slices.ContainsFunc(gallery.accessFor(request).users, func(user userConfig) bool {
		return user.Username == username && user.Admin
	})
}

func userIndex(users []userConfig, username string) int {
	return slices.IndexFunc(users, func(user userConfig) bool {
		return user.Username == username
	})
}

func redirect(writer http.ResponseWriter, location string) {
	writer.Header().Set("Location", location)
	writer.WriteHeader(http.StatusSeeOther)
}

func (gallery *Gallery) adminPage(view string) http.Handler {
	return methods(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gallery.renderAdmin(writer, request, http.StatusOK, "", view, request.PathValue("name")+request.PathValue("token")+request.PathValue("link"))
	}), http.MethodGet, http.MethodHead)
}

// adminBase is the relative path from the request to the admin pages. It holds
// behind a proxy that strips a prefix the server does not know.
func adminBase(request *http.Request) string {
	_, inside, _ := strings.Cut(request.URL.EscapedPath(), "/admin/")
	if depth := strings.Count(inside, "/"); depth > 0 {
		return strings.Repeat("../", depth)
	}
	return "./"
}

func userPage(request *http.Request, username string) string {
	return adminBase(request) + "users/" + url.PathEscape(username)
}

func parseForm(writer http.ResponseWriter, request *http.Request) error {
	request.Body = http.MaxBytesReader(writer, request.Body, formSize)
	return request.ParseForm()
}

func parsePhotoChoice(form url.Values) (*string, error) {
	all := form.Get("all") != ""
	filter := strings.TrimSpace(form.Get("filter"))
	if all && filter != "" {
		return nil, errors.New("either tick All photos or enter a photo filter, not both")
	}
	if !all && filter == "" {
		return nil, errors.New("tick All photos or enter a photo filter")
	}
	if all {
		return nil, nil
	}
	return &filter, nil
}

func (gallery *Gallery) handleAdminSave(writer http.ResponseWriter, request *http.Request) {
	if err := parseForm(writer, request); err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "users", "")
		return
	}
	username := request.PostFormValue("username")
	adding := request.PostFormValue("new") != ""
	admin := request.PostFormValue("admin") != ""
	secret := request.PostFormValue("password")
	view, result := "user", "saved"
	if adding {
		view = "create-user"
	}
	filter, err := parsePhotoChoice(request.PostForm)
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), view, username)
		return
	}
	err = gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, username)
		if adding && index >= 0 {
			return nil, fmt.Errorf("there is a user %s already. Change them on their own page", username)
		}
		if index < 0 {
			users = append(users, userConfig{Username: username})
			index = len(users) - 1
			result = "added"
		}
		user := &users[index]
		user.Filter = filter
		user.Admin = admin
		if secret != "" {
			user.Password = server.HashPassword(secret)
		}
		return users, nil
	})
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), view, username)
		return
	}
	redirect(writer, userPage(request, username)+"?"+result+"="+url.QueryEscape(username))
}

func (gallery *Gallery) handleAdminDelete(writer http.ResponseWriter, request *http.Request) {
	username := request.PathValue("name")
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, username)
		if index < 0 {
			return nil, fmt.Errorf("no user %q", username)
		}
		return slices.Delete(users, index, index+1), nil
	})
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "user", username)
		return
	}
	redirect(writer, adminBase(request)+"?deleted="+url.QueryEscape(username))
}

func (gallery *Gallery) editAdminUser(
	writer http.ResponseWriter, request *http.Request, result string,
	change func(user *userConfig) error,
) {
	username := request.PathValue("name")
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, username)
		if index < 0 {
			return nil, fmt.Errorf("no user %q", username)
		}
		return users, change(&users[index])
	})
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "user", username)
		return
	}
	page := userPage(request, username)
	if result != "" {
		page += "?" + result + "=" + url.QueryEscape(username)
	}
	redirect(writer, page)
}

func (gallery *Gallery) handleAdminInvites(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		gallery.renderAdmin(writer, request, http.StatusOK, "", "invites", "")
		return
	}
	setInviteHeaders(writer)
	if err := parseForm(writer, request); err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "create-invite", "")
		return
	}
	expires, ok := linkEnd(request.PostFormValue("days"), time.Now().UTC().Truncate(time.Minute))
	maxUses, countErr := strconv.Atoi(request.PostFormValue("maxUses"))
	if !ok || countErr != nil || maxUses < 1 {
		gallery.renderAdmin(writer, request, http.StatusBadRequest,
			"Choose how long the invite works and a positive number of uses.", "create-invite", "")
		return
	}
	if !gallery.canJoin() {
		gallery.renderAdmin(writer, request, http.StatusBadRequest,
			"To create invites, set server.publicUrl to the https address of the gallery.", "create-invite", "")
		return
	}
	filter, err := parsePhotoChoice(request.PostForm)
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "create-invite", "")
		return
	}
	invite := inviteConfig{Expires: expires, MaxUses: maxUses, Filter: filter, Admin: request.PostFormValue("admin") != ""}
	if invite.Filter != nil {
		if err := cmp.Or(gallery.validateInviteFilter(invite.Filter), checkJoins(*invite.Filter)); err != nil {
			gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "create-invite", "")
			return
		}
	}
	invite.Token, err = secretName(strings.TrimSpace(request.PostFormValue("name")))
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "create-invite", "")
		return
	}
	page := adminBase(request) + "invites/" + url.PathEscape(invite.Token)
	gallery.editAdminInvites(writer, request, "create-invite", page, func(invites []inviteConfig) []inviteConfig {
		return append(invites, invite)
	})
}

func (gallery *Gallery) handleAdminSignInLink(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	username := request.PathValue("name")
	users := gallery.accessFor(request).users
	if index := userIndex(users, username); index < 0 || users[index].Share != "" || !gallery.canJoin() {
		gallery.renderAdmin(writer, request, http.StatusBadRequest,
			"This user cannot get a sign-in link.", "user", username)
		return
	}
	invite := inviteConfig{
		Token: rand.Text(), User: username, MaxUses: 1,
		Expires: time.Now().Add(signInLinkLife).UTC().Truncate(time.Minute),
	}
	page := adminBase(request) + "invites/" + invite.Token
	gallery.editAdminInvites(writer, request, "user", page, func(invites []inviteConfig) []inviteConfig {
		return append(slices.DeleteFunc(invites, func(old inviteConfig) bool { return old.User == username }), invite)
	})
}

func (gallery *Gallery) handleAdminInviteRevoke(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	token := request.PathValue("token")
	page := adminBase(request) + "invites"
	gallery.editAdminInvites(writer, request, "invites", page, func(invites []inviteConfig) []inviteConfig {
		return slices.DeleteFunc(invites, func(invite inviteConfig) bool {
			return invite.Token == token
		})
	})
}

func (gallery *Gallery) editAdminInvites(
	writer http.ResponseWriter, request *http.Request, view, page string,
	edit func([]inviteConfig) []inviteConfig,
) {
	username := server.RequestUser(request.Context())
	demoted := false
	err := gallery.editUsersFile(func(snapshot *usersFile) error {
		index := userIndex(snapshot.Users, username)
		if index < 0 || !snapshot.Users[index].Admin {
			demoted = true
			return fmt.Errorf("only an admin may manage invites")
		}
		snapshot.Invites = edit(snapshot.Invites)
		return nil
	})
	if demoted {
		writeError(writer, http.StatusForbidden, err.Error())
		return
	}
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), view, "")
		return
	}
	redirect(writer, page)
}

func (gallery *Gallery) handleAdminLinkStop(writer http.ResponseWriter, request *http.Request) {
	name := request.PathValue("link")
	err := gallery.stopPhotoLink(name, func(photoLinkConfig) bool { return true })
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "link", name)
		return
	}
	redirect(writer, adminBase(request)+"links")
}

func (gallery *Gallery) handleAdminShare(writer http.ResponseWriter, request *http.Request) {
	gallery.editAdminUser(writer, request, "shared", func(user *userConfig) error {
		user.Share = rand.Text()
		return nil
	})
}

func (gallery *Gallery) handleAdminCancelShare(writer http.ResponseWriter, request *http.Request) {
	gallery.editAdminUser(writer, request, "unshared", func(user *userConfig) error {
		user.Share = ""
		return nil
	})
}

func (gallery *Gallery) handleAdminUnlink(writer http.ResponseWriter, request *http.Request) {
	name := request.PathValue("provider")
	gallery.editAdminUser(writer, request, "", func(user *userConfig) error {
		if name == "passkey" {
			user.Passkeys = nil
			return nil
		}
		if _, known := providers[name]; !known {
			return fmt.Errorf("no sign-in provider %q", name)
		}
		if *user.link(name) == "" {
			return fmt.Errorf("%s is not linked to %s", user.Username, name)
		}
		*user.link(name) = ""
		return nil
	})
}

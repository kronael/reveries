package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const (
	adminRowLimit = 200
	formSize      = 1 << 16
)

func (gallery *Gallery) adminRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"/admin": methods(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			redirect(writer, "admin/")
		}), http.MethodGet, http.MethodHead),
		"/admin/{$}": methods(
			http.HandlerFunc(gallery.handleAdmin), http.MethodGet, http.MethodHead,
		),
		"/admin/users": methods(
			http.HandlerFunc(gallery.handleAdminSave), http.MethodPost,
		),
		"/admin/users/{name}/delete": methods(
			http.HandlerFunc(gallery.handleAdminDelete), http.MethodPost,
		),
		"/admin/invites": methods(
			http.HandlerFunc(gallery.handleAdminInviteCreate), http.MethodPost,
		),
		"/admin/invites/revoke": methods(
			http.HandlerFunc(gallery.handleAdminInviteRevoke), http.MethodPost,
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
	username, _ := server.RequestUser(request.Context())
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

func (gallery *Gallery) handleAdmin(writer http.ResponseWriter, request *http.Request) {
	gallery.renderAdmin(writer, request, http.StatusOK, "", "./")
}

// notice words the result of the last change; the redirect carries it in its
// query as one of these keys with the user's name. A deleted user has no row,
// so the page shows that result alone. Otherwise it names the user the notice
// belongs in the row of, and what they see now. A result the current users
// contradict, such as a deleted user who exists again, is not shown. access is
// what each user sees and shared says who has a share link.
func notice(query url.Values, access map[string]string, shared map[string]bool) (user, text string) {
	if name := query.Get("deleted"); name != "" {
		if _, exists := access[name]; !exists {
			return "", "Deleted " + name + ". They can no longer sign in or see photos."
		}
		return "", ""
	}
	for key, done := range map[string]string{
		"added": "added", "saved": "saved",
		"shared": "got a share link", "unshared": "lost the share link",
	} {
		name := query.Get(key)
		seen, found := access[name]
		if !found || key == "shared" && !shared[name] || key == "unshared" && shared[name] {
			continue
		}
		return name, fmt.Sprintf("%s %s. Sees %s.", name, done, seen)
	}
	return "", ""
}

// accessText counts what a user sees, naming the media only when it is one kind.
func accessText(generation *galleryGeneration, entries []*query.Entry) string {
	noun := "item"
	if len(entries) == 0 {
		noun = "photo"
	}
	kinds := map[string]bool{}
	for _, entry := range entries {
		kinds[generation.metadata[entry].item.Type] = true
	}
	if len(kinds) == 1 {
		switch {
		case kinds["video"]:
			noun = "video"
		case kinds["image"]:
			noun = "photo"
		}
	}
	if len(entries) != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", len(entries), noun)
}

// rowOf is the redirect to a user's row with the result key.
func rowOf(back, key, username string) string {
	return back + "?" + key + "=" + url.QueryEscape(username) + "#user-" + url.PathEscape(username)
}

func parseForm(writer http.ResponseWriter, request *http.Request) error {
	request.Body = http.MaxBytesReader(writer, request.Body, formSize)
	return request.ParseForm()
}

func (gallery *Gallery) handleAdminSave(writer http.ResponseWriter, request *http.Request) {
	if err := parseForm(writer, request); err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "./")
		return
	}
	username := request.PostFormValue("username")
	adding := request.PostFormValue("new") != ""
	filter := strings.TrimSpace(request.PostFormValue("filter"))
	admin := request.PostFormValue("admin") != ""
	secret := request.PostFormValue("password")
	added := false
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		index := userIndex(users, username)
		if adding && index >= 0 {
			return nil, fmt.Errorf("%s already exists: change them in their own row", username)
		}
		if index < 0 {
			users = append(users, userConfig{Username: username})
			index = len(users) - 1
			added = true
		}
		user := &users[index]
		user.Filter = nil
		if filter != "" {
			user.Filter = &filter
		}
		user.Admin = admin
		if secret != "" {
			user.Password = server.HashPassword(secret)
		}
		return users, nil
	})
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "./")
		return
	}
	if added {
		redirect(writer, rowOf("./", "added", username))
		return
	}
	redirect(writer, rowOf("./", "saved", username))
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
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "../../")
		return
	}
	redirect(writer, "../../?deleted="+url.QueryEscape(username))
}

func (gallery *Gallery) editAdminUser(
	writer http.ResponseWriter, request *http.Request, back, result string,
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
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), back)
		return
	}
	if result != "" {
		back = rowOf(back, result, username)
	}
	redirect(writer, back)
}

func (gallery *Gallery) handleAdminInviteCreate(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	if err := parseForm(writer, request); err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "./")
		return
	}
	expires, timeErr := time.Parse(inviteExpiryLayout, request.PostFormValue("expires"))
	maxUses, countErr := strconv.Atoi(request.PostFormValue("maxUses"))
	if timeErr != nil || !time.Now().Before(expires) || countErr != nil || maxUses < 1 {
		gallery.renderAdmin(writer, request, http.StatusBadRequest,
			"Choose a future expiry in UTC and a positive number of uses.", "./")
		return
	}
	if len(gallery.providerNames()) == 0 {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, "Configure a sign-in provider to create invites.", "./")
		return
	}
	invite := inviteConfig{Expires: expires, MaxUses: maxUses, Admin: request.PostFormValue("admin") != ""}
	if filter := strings.TrimSpace(request.PostFormValue("filter")); filter != "" {
		invite.Filter = &filter
		if err := gallery.validateInviteFilter(invite.Filter); err != nil {
			gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "./")
			return
		}
	}
	invite.Token = strings.TrimSpace(request.PostFormValue("name"))
	switch {
	case invite.Token == "":
		invite.Token = rand.Text()
	case invite.Admin:
		gallery.renderAdmin(writer, request, http.StatusBadRequest,
			"Leave the link name blank for an admin invite. A name can be guessed.", "./")
		return
	case !inviteName.MatchString(invite.Token):
		gallery.renderAdmin(writer, request, http.StatusBadRequest,
			"Use lowercase letters, digits and single hyphens in the link name.", "./")
		return
	}
	gallery.editAdminInvites(writer, request, "./", func(invites []inviteConfig) ([]inviteConfig, error) {
		if inviteIndex(invites, invite.Token) >= 0 {
			return nil, fmt.Errorf("an invite named %s exists; revoke it to use the name again", invite.Token)
		}
		return append(invites, invite), nil
	})
}

func (gallery *Gallery) handleAdminInviteRevoke(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	if err := parseForm(writer, request); err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), "../")
		return
	}
	token := request.PostFormValue("token")
	gallery.editAdminInvites(writer, request, "../", func(invites []inviteConfig) ([]inviteConfig, error) {
		return slices.DeleteFunc(invites, func(invite inviteConfig) bool {
			return invite.Token == token
		}), nil
	})
}

func (gallery *Gallery) editAdminInvites(
	writer http.ResponseWriter, request *http.Request, back string,
	edit func([]inviteConfig) ([]inviteConfig, error),
) {
	username, _ := server.RequestUser(request.Context())
	demoted := false
	err := gallery.editUsersFile(func(snapshot *usersFile) error {
		index := userIndex(snapshot.Users, username)
		if index < 0 || !snapshot.Users[index].Admin {
			demoted = true
			return fmt.Errorf("only an admin may manage invites")
		}
		invites, err := edit(snapshot.Invites)
		if err != nil {
			return err
		}
		snapshot.Invites = invites
		return nil
	})
	if demoted {
		writeError(writer, http.StatusForbidden, err.Error())
		return
	}
	if err != nil {
		gallery.renderAdmin(writer, request, http.StatusBadRequest, err.Error(), back)
		return
	}
	redirect(writer, back+"#invites")
}

func (gallery *Gallery) handleAdminShare(writer http.ResponseWriter, request *http.Request) {
	gallery.editAdminUser(writer, request, "../../", "shared", func(user *userConfig) error {
		user.Share = rand.Text()
		return nil
	})
}

func (gallery *Gallery) handleAdminCancelShare(writer http.ResponseWriter, request *http.Request) {
	gallery.editAdminUser(writer, request, "../../", "unshared", func(user *userConfig) error {
		user.Share = ""
		return nil
	})
}

func (gallery *Gallery) handleAdminUnlink(writer http.ResponseWriter, request *http.Request) {
	name := request.PathValue("provider")
	gallery.editAdminUser(writer, request, "../../../", "", func(user *userConfig) error {
		if _, known := providers[name]; !known {
			return fmt.Errorf("no sign-in provider %q", name)
		}
		if *user.link(name) == "" {
			return fmt.Errorf("%s is not linked to %s", user.Username, providers[name].label)
		}
		*user.link(name) = ""
		return nil
	})
}

func (gallery *Gallery) renderAdmin(
	writer http.ResponseWriter, request *http.Request, status int, message, base string,
) {
	setInviteHeaders(writer)
	data, err := gallery.adminData(request)
	if err == nil {
		data.Error = message
		data.Base = base
		err = pages.Admin(writer, status, data)
	}
	if err != nil {
		gallery.errorf("Failed to render the admin page: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError,
			"Failed to render the admin page. Please see server logs for details")
	}
}

func (gallery *Gallery) adminData(request *http.Request) (pages.AdminData, error) {
	current := gallery.accessFor(request)
	columns := make([]string, 0, len(current.users)+1)
	for _, user := range current.users {
		columns = append(columns, user.Username)
	}
	columns = append(columns, server.AnonymousUsername)

	var entries []*query.Entry
	generation := gallery.snapshot()
	if generation != nil {
		entries = generation.entries
	}
	seen := make([][]*query.Entry, len(columns))
	for column, name := range columns {
		username := name
		if name == server.AnonymousUsername {
			username = ""
		}
		result, err := gallery.queryAs(
			request.Context(), current,
			server.RequestInfo{
				Method: http.MethodGet, IgnoreAuth: username == "", Username: username,
			},
			entries, "", true,
		)
		if err != nil {
			return pages.AdminData{}, fmt.Errorf("count what %s sees: %w", name, err)
		}
		seen[column] = result.Entries
	}

	access := map[string]string{}
	shared := map[string]bool{}
	for column, user := range current.users {
		access[user.Username] = accessText(generation, seen[column])
		shared[user.Username] = user.Share != ""
	}
	noticeUser, noticeText := notice(request.URL.Query(), access, shared)
	data := pages.AdminData{
		AssetBase: gallery.publicBase(),
		Notice:    noticeText,
		Editable:  gallery.config.usersFile() != "",
		Columns:   columns,
		Span:      len(columns) + 1,
		Groups:    whoSeesWhat(generation, seen),
	}
	now := time.Now().UTC()
	data.CanCreateInvite = data.Editable && len(gallery.providerNames()) > 0
	data.JoinURL = gallery.joinURL()
	data.InviteExpiry = now.AddDate(0, 0, 7).Format(inviteExpiryLayout)
	for _, invite := range current.invites {
		shown := pages.AdminInvite{
			Token: invite.Token, Expires: invite.Expires.UTC().Format("2006-01-02 15:04 UTC"),
			Admin: invite.Admin, Filter: "All photos",
		}
		if invite.Filter != nil && *invite.Filter != "" {
			shown.Filter = *invite.Filter
		}
		switch {
		case !now.Before(invite.Expires):
			shown.Status = "Expired"
		case invite.Used == invite.MaxUses:
			shown.Status = "Exhausted"
		default:
			shown.Status = "Active"
			shown.UsesLeft = invite.MaxUses - invite.Used
			shown.Link = gallery.joinURL() + url.PathEscape(invite.Token)
			shown.Email = gallery.inviteEmail(invite)
		}
		data.Invites = append(data.Invites, shown)
	}
	for _, user := range current.users {
		filter := ""
		if user.Filter != nil {
			filter = *user.Filter
		}
		links := gallery.links(user)
		shown := pages.AdminUser{
			Username: user.Username,
			Name:     user.Name,
			Filter:   filter,
			Admin:    user.Admin,
			Access:   access[user.Username],
			CanShare: !user.Admin && strings.TrimSpace(filter) != "",
			Links:    links,
		}
		var signIn []string
		if user.Password != "" {
			signIn = append(signIn, "Password")
		}
		for _, link := range links {
			if link.Linked {
				signIn = append(signIn, link.Label)
			}
		}
		if user.Share != "" {
			shown.ShareLink = strings.TrimSuffix(server.PublicURL(gallery.metaRequest(request)), "/") +
				"/auth/share/" + user.Share
			signIn = append(signIn, "Share link")
		}
		if len(signIn) == 0 {
			shown.SignIn = "No sign-in"
		} else {
			shown.SignIn = strings.Join(signIn, " · ")
		}
		if user.Username == noticeUser {
			shown.Notice, data.Notice = noticeText, ""
		}
		data.Users = append(data.Users, shown)
	}
	return data, nil
}

func whoSeesWhat(generation *galleryGeneration, seen [][]*query.Entry) []pages.AdminGroup {
	sources := map[string][]int{}
	directories := map[string][]int{}
	tags := map[string][]int{}
	for column, entries := range seen {
		for _, entry := range entries {
			metadata := generation.metadata[entry]
			for _, source := range entrySources(entry) {
				addCount(sources, source, column, len(seen))
			}
			for _, directory := range metadata.directories {
				addCount(directories, directory.name, column, len(seen))
			}
			for _, tag := range metadata.tags {
				addCount(tags, tag.name, column, len(seen))
			}
		}
	}
	return []pages.AdminGroup{
		adminGroup("Sources", sources),
		adminGroup("Directories", directories),
		adminGroup("Tags", tags),
	}
}

func entrySources(entry *query.Entry) []string {
	files, _ := entry.Fields["files"].([]any)
	names := []string{}
	for _, value := range files {
		file, _ := value.(map[string]any)
		name := stringValue(file["index"], "")
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func addCount(rows map[string][]int, label string, column, width int) {
	if rows[label] == nil {
		rows[label] = make([]int, width)
	}
	rows[label][column]++
}

func adminGroup(title string, counts map[string][]int) pages.AdminGroup {
	rows := make([]pages.AdminRow, 0, len(counts))
	totals := make(map[string]int, len(counts))
	for label, perColumn := range counts {
		rows = append(rows, pages.AdminRow{Label: label, Counts: perColumn})
		for _, count := range perColumn {
			totals[label] += count
		}
	}
	slices.SortFunc(rows, func(left, right pages.AdminRow) int {
		if totals[left.Label] != totals[right.Label] {
			return totals[right.Label] - totals[left.Label]
		}
		return strings.Compare(left.Label, right.Label)
	})
	group := pages.AdminGroup{Title: title, Rows: rows}
	if len(rows) > adminRowLimit {
		group.Omitted = len(rows) - adminRowLimit
		group.Rows = rows[:adminRowLimit]
	}
	return group
}

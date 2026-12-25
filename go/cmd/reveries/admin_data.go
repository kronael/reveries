package main

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const adminRowLimit = 200

// notice words the result of the last change; the redirect carries it in its
// query as one of these keys with the user's name. Except for a deletion, the
// text says what the user sees now. A result the current users contradict, such
// as a deleted user who exists again, is not shown. access is what each user
// sees and shared says who has a share link.
func notice(query url.Values, access map[string]string, shared map[string]bool) string {
	if name := query.Get("deleted"); name != "" {
		if _, exists := access[name]; !exists {
			return "Deleted " + name + ". They can no longer sign in or see photos."
		}
		return ""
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
		return fmt.Sprintf("%s %s. Sees %s.", name, done, seen)
	}
	return ""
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

func (gallery *Gallery) renderAdmin(
	writer http.ResponseWriter, request *http.Request, status int, message, view, name string,
) {
	setInviteHeaders(writer)
	data, err := gallery.adminData(request)
	if err == nil {
		data.Error, data.Form = message, request.PostForm
		if !data.Show(view, name) {
			data.Error = fmt.Sprintf("No %s %q.", view, name)
			if status == http.StatusOK {
				status = http.StatusNotFound
			} else {
				data.Error = message
			}
			data.Show(view+"s", "")
		}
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
	var entries []*query.Entry
	generation := gallery.snapshot()
	if generation != nil {
		entries = generation.entries
	}
	columns, seen, err := gallery.adminVisibleEntries(request, current, entries)
	if err != nil {
		return pages.AdminData{}, err
	}

	access := map[string]string{}
	shared := map[string]bool{}
	for column, user := range current.users {
		access[user.Username] = accessText(generation, seen[column])
		shared[user.Username] = user.Share != ""
	}
	result := notice(request.URL.Query(), access, shared)
	data := pages.AdminData{
		AssetBase: gallery.publicBase(),
		Base:      adminBase(request),
		Notice:    result,
		Editable:  gallery.config.usersFile() != "",
		Columns:   columns,
		Span:      len(columns) + 1,
		Groups:    whoSeesWhat(generation, seen),
	}
	now := time.Now().UTC()
	data.CanCreateInvite = data.Editable && gallery.canJoin()
	data.JoinURL = gallery.joinURL()
	data.InviteExpiry = now.AddDate(0, 0, 7).Format(inviteExpiryLayout)
	data.Invites = gallery.adminInvites(current.invites, now)
	data.Links = gallery.adminPhotoLinks(request, current.links, now)
	for _, user := range current.users {
		data.Users = append(data.Users, gallery.adminUser(request, user, access[user.Username]))
	}
	return data, nil
}

func (gallery *Gallery) adminVisibleEntries(request *http.Request, current *access,
	entries []*query.Entry,
) ([]string, [][]*query.Entry, error) {
	columns := make([]string, 0, len(current.users)+1)
	for _, user := range current.users {
		columns = append(columns, user.Username)
	}
	columns = append(columns, server.AnonymousUsername)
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
			return nil, nil, fmt.Errorf("count what %s sees: %w", name, err)
		}
		seen[column] = result.Entries
	}
	return columns, seen, nil
}

func (gallery *Gallery) adminInvites(invites []inviteConfig, now time.Time) []pages.AdminInvite {
	var rows []pages.AdminInvite
	for _, invite := range invites {
		shown := pages.AdminInvite{
			Token: invite.Token, Path: url.PathEscape(invite.Token),
			Uses:    fmt.Sprintf("%d of %d used", invite.Used, invite.MaxUses),
			Expires: invite.Expires.UTC().Format("2006-01-02 15:04 UTC"),
			Admin:   invite.Admin, Filter: "All photos",
		}
		if invite.Filter != nil && *invite.Filter != "" {
			shown.Filter = *invite.Filter
		}
		if invite.User != "" {
			shown.User, shown.Filter = invite.User, "The account of "+invite.User
		}
		switch {
		case !now.Before(invite.Expires):
			shown.Status = "Expired"
		case invite.Used == invite.MaxUses:
			shown.Status = "Exhausted"
		default:
			shown.Status = "Active"
			shown.Link = gallery.joinURL() + url.PathEscape(invite.Token)
			shown.Email = gallery.inviteEmail(invite)
		}
		rows = append(rows, shown)
	}
	return rows
}

func (gallery *Gallery) adminPhotoLinks(request *http.Request,
	links []photoLinkConfig, now time.Time,
) []pages.AdminPhotoLink {
	var rows []pages.AdminPhotoLink
	for _, link := range links {
		status := "Active"
		if !now.Before(link.Expires) {
			status = "Expired"
		}
		rows = append(rows, pages.AdminPhotoLink{
			Name: link.Name, Path: url.PathEscape(link.Name), URL: gallery.photoLinkURL(request, link.Name),
			Photo: link.Photo, User: link.User, Status: status,
			Expires: link.Expires.UTC().Format("2006-01-02 15:04 UTC"),
		})
	}
	return rows
}

func (gallery *Gallery) adminUser(request *http.Request, user userConfig, access string) pages.AdminUser {
	filter := ""
	if user.Filter != nil {
		filter = *user.Filter
	}
	links := gallery.links(user)
	shown := pages.AdminUser{
		Username: user.Username,
		Path:     url.PathEscape(user.Username),
		Name:     user.Name,
		Filter:   filter,
		Admin:    user.Admin,
		Access:   access,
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
	return shown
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
	names := []string{}
	for name := range entryFiles(entry) {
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

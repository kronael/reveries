package main

import (
	"cmp"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
	"github.com/kronael/reveries/go/internal/stories"
)

const adminRowLimit = 200

// notice words the result of the last change; the redirect carries it in its
// query as one of these keys with the username. Except for a deletion, the
// text says what the user of the page sees now. A result the current users contradict, such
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
		"added": "User added", "saved": "Saved",
		"shared": "Share link created", "unshared": "Share link stopped",
	} {
		name := query.Get(key)
		seen, found := access[name]
		if !found || key == "shared" && !shared[name] || key == "unshared" && shared[name] {
			continue
		}
		return fmt.Sprintf("%s. This user sees %s.", done, seen)
	}
	return ""
}

// accessText counts what a user sees in the words of the gallery: photos, or
// videos where there is nothing else.
func accessText(generation *galleryGeneration, entries []*query.Entry) string {
	noun := "video"
	if len(entries) == 0 || slices.ContainsFunc(entries, func(entry *query.Entry) bool {
		return generation.metadata[entry].item.Type != "video"
	}) {
		noun = "photo"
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
		data.Error, data.Form = sentence(message), request.PostForm
		if request.Method != http.MethodPost && view == "create-invite" {
			if filter := request.URL.Query().Get("filter"); filter != "" {
				data.Form = url.Values{"filter": {filter}}
			}
		}
		if !data.Show(view, name) {
			data.Error = fmt.Sprintf("No %s %q.", view, name)
			if status == http.StatusOK {
				status = http.StatusNotFound
			} else {
				data.Error = sentence(message)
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
	names := map[string]string{}
	for column, user := range current.users {
		names[user.Username] = cmp.Or(user.Name, user.Username)
		columns[column] = names[user.Username]
	}
	columns[len(columns)-1] = "guest"
	data := pages.AdminData{
		AssetBase: gallery.publicBase(),
		Base:      adminBase(request),
		Notice:    result,
		Columns:   columns,
		Span:      len(columns) + 1,
		Groups:    whoSeesWhat(generation, seen),
	}
	now := time.Now().UTC()
	data.CanCreateInvite = gallery.canJoin()
	data.JoinURL = gallery.joinURL()
	data.Invites = gallery.adminInvites(current.invites, names, now)
	data.Links = gallery.adminPhotoLinks(request, current.links, generation, names, now)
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
			request.Context(), current, username, entries, "", true,
		)
		if err != nil {
			return nil, nil, fmt.Errorf("count what %s sees: %w", name, err)
		}
		seen[column] = result.Entries
	}
	return columns, seen, nil
}

func (gallery *Gallery) adminInvites(invites []inviteConfig, names map[string]string, now time.Time) []pages.AdminInvite {
	var rows []pages.AdminInvite
	for _, invite := range invites {
		shown := pages.AdminInvite{
			Token: invite.Token, Path: url.PathEscape(invite.Token),
			Uses:    fmt.Sprintf("%d of %d used", invite.Used, invite.MaxUses),
			Expires: shownEnd(invite.Expires),
			Admin:   invite.Admin,
		}
		if invite.Filter != nil {
			shown.Filter = *invite.Filter
		}
		shown.Photos, _, _ = listName(shown.Filter)
		if invite.User != "" {
			shown.User, shown.Photos = invite.User, "The account of "+names[invite.User]
		}
		switch {
		case !now.Before(invite.Expires):
			shown.Status = "Expired"
		case invite.Used == invite.MaxUses:
			shown.Status = "Used up"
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
	links []photoLinkConfig, generation *galleryGeneration, names map[string]string, now time.Time,
) []pages.AdminPhotoLink {
	var rows []pages.AdminPhotoLink
	for _, link := range links {
		status := "Active"
		if !now.Before(link.Expires) {
			status = "Expired"
		}
		rows = append(rows, pages.AdminPhotoLink{
			Name: link.Name, Path: url.PathEscape(link.Name), URL: gallery.photoLinkURL(request, link.Name),
			Title: photoTitle(generation, link.Photo),
			Photo: link.Photo, User: names[link.User], Status: status,
			Expires: shownEnd(link.Expires),
		})
	}
	return rows
}

// photoTitle tells a photo by its folder and its file.
func photoTitle(generation *galleryGeneration, id string) string {
	if generation != nil && generation.byID[id] != nil {
		for _, file := range entryFiles(generation.byID[id]) {
			if folder := query.Dirname(file); folder != "" {
				return stories.FolderName(folder) + " / " + path.Base(file)
			}
			return file
		}
	}
	return "A photo that is no longer in the gallery"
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
		shown.SignIn = "Cannot sign in"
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
		adminGroup("Folders", directories),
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

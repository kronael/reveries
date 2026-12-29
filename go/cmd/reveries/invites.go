package main

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const (
	shownTimeLayout = "2 January 2006, 15:04 UTC"
	signInLinkLife  = 7 * 24 * time.Hour
)

var linkName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// secretName ends a chosen link name with random characters, because a
// stranger who guesses a link gets in.
func secretName(name string) (string, error) {
	if name == "" {
		return strings.ToLower(rand.Text()[:16]), nil
	}
	if !linkName.MatchString(name) {
		return "", errors.New("use lowercase letters, digits and single hyphens in the link name")
	}
	return name + "-" + strings.ToLower(rand.Text()[:8]), nil
}

var (
	errInviteUnavailable = errors.New("this invite no longer works, ask the person who sent it for a new one")
	errInviteLinked      = errors.New("this account is already linked")
)

type inviteConfig struct {
	Token   string    `json:"token" yaml:"token"`
	Expires time.Time `json:"expires" yaml:"expires"`
	MaxUses int       `json:"maxUses" yaml:"maxUses"`
	Used    int       `json:"used" yaml:"used"`
	Filter  *string   `json:"filter" yaml:"filter,omitempty"`
	Admin   bool      `json:"admin" yaml:"admin,omitempty"`

	// User is set on a sign-in link: it adds a sign-in to that user.
	User string `json:"user" yaml:"user,omitempty"`
}

func (invite *inviteConfig) UnmarshalJSON(data []byte) error {
	type record inviteConfig
	var decoded struct {
		record
		Used *int `json:"used"`
	}
	if err := decodeStrict(data, &decoded); err != nil {
		return err
	}
	if decoded.Used == nil {
		return errors.New("invite record needs a use count")
	}
	*invite = inviteConfig(decoded.record)
	invite.Used = *decoded.Used
	invite.Expires = invite.Expires.UTC()
	return nil
}

func validateInvites(invites []inviteConfig) error {
	seen := map[string]bool{}
	for index, invite := range invites {
		if invite.Token == "" || seen[invite.Token] || invite.Expires.IsZero() ||
			invite.MaxUses < 1 || invite.Used < 0 || invite.Used > invite.MaxUses {
			return fmt.Errorf("invalid invite record %d", index+1)
		}
		seen[invite.Token] = true
	}
	return nil
}

func inviteIndex(invites []inviteConfig, token string) int {
	return slices.IndexFunc(invites, func(invite inviteConfig) bool {
		return invite.Token == token
	})
}

func (invite inviteConfig) isActive(now time.Time) bool {
	return now.Before(invite.Expires) && invite.Used < invite.MaxUses
}

func (gallery *Gallery) isInviteActive(token string) bool {
	invites := gallery.access().invites
	index := inviteIndex(invites, token)
	return index >= 0 && invites[index].isActive(time.Now())
}

// adds says whether the invite gives the user something they do not have.
func (invite inviteConfig) adds(user userConfig) bool {
	return invite.Admin && !user.Admin || invite.addsPhotos(user)
}

func (invite inviteConfig) addsPhotos(user userConfig) bool {
	if !user.isLimited() {
		return false
	}
	if invite.Filter == nil {
		return true
	}
	held, part := *user.Filter, "("+*invite.Filter+")"
	return held != *invite.Filter && !strings.Contains(held, part+" or (") && !strings.Contains(held, ") or "+part)
}

// checkJoins refuses a filter that would change inside "(a) or (b)": an order
// does not parse there, and a quote that nothing closes pairs with a quote of
// the other filter.
func checkJoins(filter string) error {
	if _, err := query.Parse("(" + filter + ")"); err != nil || query.HasLoneQuote(filter) {
		return fmt.Errorf("photo filter %s: leave out the order, and write a value with an apostrophe in double quotes", filter)
	}
	return nil
}

// extend gives the user what the invite allows on top of what they have.
func (invite inviteConfig) extend(user *userConfig) error {
	switch {
	case !invite.addsPhotos(*user):
	case invite.Filter == nil:
		user.Filter = nil
	default:
		if err := cmp.Or(checkJoins(*user.Filter), checkJoins(*invite.Filter)); err != nil {
			return err
		}
		// "a b or c" means a and (b or c), so both sides need their own parentheses.
		both := "(" + *user.Filter + ") or (" + *invite.Filter + ")"
		user.Filter = &both
	}
	user.Admin = user.Admin || invite.Admin
	return nil
}

// openInvite answers a member who follows an invite: it asks before it adds
// the access, and shows the photos to one who has it already. It reports false
// where the invite makes or opens another account.
func (gallery *Gallery) openInvite(writer http.ResponseWriter, request *http.Request, token string) bool {
	current := gallery.access()
	index := inviteIndex(current.invites, token)
	member := userIndex(current.users, gallery.sessionUser(request))
	if index < 0 || member < 0 || current.invites[index].User != "" || current.users[member].Share != "" ||
		request.URL.Query().Has("new") {
		return false
	}
	invite, user := current.invites[index], current.users[member]
	setInviteHeaders(writer)
	if !invite.adds(user) {
		redirect(writer, gallery.invitedPhotos(invite))
		return true
	}
	if !invite.isActive(time.Now()) {
		return false
	}
	// Without a referrer an old Safari sends the form as if from another site.
	writer.Header().Set("Referrer-Policy", "same-origin")
	data := pages.InviteData{
		AssetBase: gallery.publicBase(), Invite: token, Name: cmp.Or(user.Name, user.Username),
		Admin: invite.Admin && !user.Admin,
	}
	if invite.addsPhotos(user) {
		filter := ""
		if invite.Filter != nil {
			filter = *invite.Filter
		}
		data.Photos, _, _ = listName(filter)
	}
	if err := pages.Invite(writer, http.StatusOK, data); err != nil {
		writeError(writer, http.StatusInternalServerError, "Failed to serve the invite page")
	}
	return true
}

func (gallery *Gallery) invitedPhotos(invite inviteConfig) string {
	if invite.Filter == nil || strings.TrimSpace(*invite.Filter) == "" {
		return gallery.publicBase() + "photos"
	}
	return gallery.publicBase() + "photos?q=" + url.QueryEscape(*invite.Filter)
}

// handleInvite adds the access of an invite to the signed-in user.
func (gallery *Gallery) handleInvite(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	if err := parseForm(writer, request); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	var invite inviteConfig
	err := gallery.editUsersFile(func(snapshot *usersFile) error {
		index := inviteIndex(snapshot.Invites, request.PostFormValue("invite"))
		member := userIndex(snapshot.Users, gallery.sessionUser(request))
		if index < 0 || member < 0 || snapshot.Invites[index].User != "" || snapshot.Users[member].Share != "" {
			return errInviteUnavailable
		}
		invite = snapshot.Invites[index]
		if !invite.adds(snapshot.Users[member]) {
			return nil
		}
		if !invite.isActive(time.Now()) {
			return errInviteUnavailable
		}
		snapshot.Invites[index].Used++
		return invite.extend(&snapshot.Users[member])
	})
	if errors.Is(err, errInviteUnavailable) {
		gallery.refuseInvite(writer, false)
		return
	}
	if err != nil {
		gallery.errorf("Failed to add the access of an invite: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError, "Failed to add the access of the invite")
		return
	}
	redirect(writer, gallery.invitedPhotos(invite))
}

func (gallery *Gallery) isSignInLink(token string) bool {
	invites := gallery.access().invites
	index := inviteIndex(invites, token)
	return index >= 0 && invites[index].User != ""
}

func (gallery *Gallery) canJoin() bool {
	return gallery.passkeys != nil || len(gallery.providerNames()) > 0
}

func (gallery *Gallery) joinURL() string {
	return strings.TrimSuffix(gallery.config.Server.PublicURL, "/") + "/join/"
}

func (gallery *Gallery) inviteEmail(invite inviteConfig) string {
	labels := []string{}
	for _, name := range gallery.providerNames() {
		labels = append(labels, gallery.config.Server.Auth.label(name))
	}
	slices.Sort(labels)
	slices.Reverse(labels)
	if gallery.passkeys != nil {
		labels = append([]string{"a passkey"}, labels...)
	}
	subject, greeting := "Join Reveries", "You are invited to Reveries, a private family photo and video gallery."
	if invite.User != "" {
		subject, greeting = "Sign in to Reveries", "This link opens your Reveries account on a new device. It works once."
	}
	until := "The link has no end date."
	if !isForEver(invite.Expires) {
		until = "The link works until " + invite.Expires.UTC().Format(shownTimeLayout) + "."
	}
	body := fmt.Sprintf("%s\r\n\r\n"+
		"Open this link and sign in with %s:\r\n%s\r\n\r\n%s\r\n",
		greeting, strings.Join(labels, " or "), gallery.joinURL()+url.PathEscape(invite.Token), until)
	query := url.Values{"subject": {subject}, "body": {body}}
	return "mailto:?" + strings.ReplaceAll(query.Encode(), "+", "%20")
}

func (gallery *Gallery) handleJoin(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	redirect(writer, "../auth/sign-in?invite="+url.QueryEscape(request.PathValue("token")))
}

func newUsername() string { return "u-" + strings.ToLower(rand.Text()) }

// redeemInvite spends one use and lets link add the sign-in to the invited
// user: the one the invite names, or else a new one called username.
func (gallery *Gallery) redeemInvite(token, username string, link func(user *userConfig) error) error {
	return gallery.editUsersFile(func(snapshot *usersFile) error {
		index := inviteIndex(snapshot.Invites, token)
		if index < 0 || !snapshot.Invites[index].isActive(time.Now()) ||
			snapshot.Invites[index].User != "" &&
				(snapshot.Invites[index].User != username || userIndex(snapshot.Users, username) < 0) {
			return errInviteUnavailable
		}
		invite := &snapshot.Invites[index]
		if invite.User == "" {
			snapshot.Users = append(snapshot.Users, userConfig{Username: username, Filter: invite.Filter, Admin: invite.Admin})
		}
		invite.Used++
		return link(&snapshot.Users[userIndex(snapshot.Users, username)])
	})
}

func (gallery *Gallery) validateInviteFilter(filter *string) error {
	apiServerURL, apiServerTimeout := gallery.config.apiServer()
	_, err := server.NewQueryExecutor(server.QuerySettings{
		Users:            serverUsers([]userConfig{{Username: "invite", Filter: filter}}),
		APIServerURL:     apiServerURL,
		APIServerTimeout: apiServerTimeout,
	}, gallery.logger.Printf)
	return err
}

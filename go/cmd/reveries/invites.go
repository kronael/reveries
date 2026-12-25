package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/server"
)

const inviteExpiryLayout = "2006-01-02T15:04"

var linkName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// secretName ends a chosen link name with random characters, because a
// stranger who guesses a link gets in.
func secretName(name string) (string, error) {
	if name == "" {
		return rand.Text(), nil
	}
	if !linkName.MatchString(name) {
		return "", errors.New("use lowercase letters, digits and single hyphens in the link name")
	}
	return name + "-" + strings.ToLower(rand.Text()[:8]), nil
}

var (
	errInviteUnavailable = errors.New("this invite link is not valid")
	errInviteLinked      = errors.New("this account is already linked")
)

type inviteConfig struct {
	Token   string    `json:"token" yaml:"token"`
	Expires time.Time `json:"expires" yaml:"expires"`
	MaxUses int       `json:"maxUses" yaml:"maxUses"`
	Used    int       `json:"used" yaml:"used"`
	Filter  *string   `json:"filter" yaml:"filter,omitempty"`
	Admin   bool      `json:"admin" yaml:"admin,omitempty"`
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
	body := fmt.Sprintf("You are invited to Reveries, a private photo and video gallery.\r\n\r\n"+
		"Open this link and sign in with %s:\r\n%s\r\n\r\nThe link works until %s.\r\n",
		strings.Join(labels, " or "), gallery.joinURL()+url.PathEscape(invite.Token),
		invite.Expires.UTC().Format("2 January 2006, 15:04 UTC"))
	query := url.Values{"subject": {"Join Reveries"}, "body": {body}}
	return "mailto:?" + strings.ReplaceAll(query.Encode(), "+", "%20")
}

func (gallery *Gallery) handleJoin(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	redirect(writer, "../auth/sign-in?invite="+url.QueryEscape(request.PathValue("token")))
}

func (gallery *Gallery) redeemInvite(token, provider, id string) (string, error) {
	var username string
	err := gallery.editUsersFile(func(snapshot *usersFile) error {
		index := inviteIndex(snapshot.Invites, token)
		if index < 0 || !snapshot.Invites[index].isActive(time.Now()) {
			return errInviteUnavailable
		}
		for _, user := range snapshot.Users {
			if *user.link(provider) == id {
				return errInviteLinked
			}
		}
		for {
			username = "u-" + strings.ToLower(rand.Text())
			if !slices.ContainsFunc(snapshot.Users, func(user userConfig) bool {
				return strings.EqualFold(user.Username, username)
			}) {
				break
			}
		}
		invite := &snapshot.Invites[index]
		user := userConfig{Username: username, Filter: invite.Filter, Admin: invite.Admin}
		*user.link(provider) = id
		snapshot.Users = append(snapshot.Users, user)
		invite.Used++
		return nil
	})
	if err != nil {
		return "", err
	}
	return username, nil
}

func (gallery *Gallery) validateInviteFilter(filter *string) error {
	apiServerURL, apiServerTimeout := gallery.config.apiServer()
	_, err := server.NewQueryExecutor(server.QuerySettings{
		Registry:         gallery.plugins,
		Users:            serverUsers([]userConfig{{Username: "invite", Filter: filter}}),
		APIServerURL:     apiServerURL,
		APIServerTimeout: apiServerTimeout,
	}, gallery.logger.Printf)
	return err
}

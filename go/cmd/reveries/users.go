package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/atomicfile"
	gallerycli "github.com/kronael/reveries/go/internal/cli"
	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/server"
	"gopkg.in/yaml.v3"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func tagOwner(name string) string {
	if !strings.HasPrefix(name, "@") {
		return ""
	}
	owner, _, found := strings.Cut(name[1:], "/")
	if !found || !usernamePattern.MatchString(owner) {
		return ""
	}
	return owner
}

// isLimited says whether a filter hides photos from the user.
func (user *userConfig) isLimited() bool {
	return user != nil && user.Filter != nil && strings.TrimSpace(*user.Filter) != ""
}

// canShowTag hides the personal tags of others. It hides trips from a limited
// user, because the photos they may not see also give a trip its name.
func (user *userConfig) canShowTag(name string) bool {
	if kind, _ := browseTag(name); kind == "journey" && user.isLimited() {
		return false
	}
	owner := tagOwner(name)
	return owner == "" || user != nil &&
		(owner == user.Username || slices.Contains(user.Follows, owner))
}

// canShowEvent keeps from a limited user the events of tags they may not see.
func (user *userConfig) canShowEvent(event events.Event) bool {
	return !user.isLimited() || !slices.ContainsFunc(event.Actions, func(action events.Action) bool {
		return (action.Action == "addTag" || action.Action == "removeTag") && !user.canShowTag(action.Value)
	})
}

type usersFile struct {
	Users   []userConfig   `json:"users" yaml:"users"`
	Invites []inviteConfig `json:"invites" yaml:"invites"`

	Links []photoLinkConfig `json:"links" yaml:"links,omitempty"`
}

type access struct {
	auth    *server.Auth
	queries *plugins.QueryExecutor
	users   []userConfig
	invites []inviteConfig
	links   []photoLinkConfig
	gated   bool
	built   int64
}

type accessKey struct{}

func (gallery *Gallery) newAccess(users []userConfig) (*access, error) {
	config := gallery.config
	list := serverUsers(users)
	auth := server.NewAuth(
		list, config.authRules(), gallery.trusted, config.publicFilter(), gallery.guesses,
		gallery.logger, gallery.errorLogger,
	)
	apiServerURL, apiServerTimeout := config.apiServer()
	queries, err := server.NewQueryExecutor(server.QuerySettings{
		Users:            list,
		PublicFilter:     config.publicFilter(),
		APIServerURL:     apiServerURL,
		APIServerTimeout: apiServerTimeout,
	}, gallery.logger.Printf)
	if err != nil {
		return nil, err
	}
	return &access{
		auth:    auth,
		queries: queries,
		users:   users,
		gated:   auth != nil || config.publicFilter() != nil,
		built:   time.Now().UnixMilli(),
	}, nil
}

func (gallery *Gallery) access() *access {
	gallery.stateMutex.RLock()
	defer gallery.stateMutex.RUnlock()
	return gallery.accessState
}

func (gallery *Gallery) accessFor(request *http.Request) *access {
	if current, ok := request.Context().Value(accessKey{}).(*access); ok {
		return current
	}
	return gallery.access()
}

func (gallery *Gallery) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		current := gallery.access()
		allowed, ok := current.auth.Allow(
			writer, request, gallery.sessionUser(request), http.HandlerFunc(gallery.refuse),
		)
		if !ok {
			return
		}
		// Without accounts every request is a person's. An open tab reconnects
		// its event stream by itself, so that says nothing.
		person := current.auth == nil || server.RequestUser(allowed.Context()) != ""
		if person && request.URL.Path != "/api/events/stream" {
			gallery.presence.Seen()
		}
		ctx := context.WithValue(allowed.Context(), accessKey{}, current)
		next.ServeHTTP(writer, allowed.WithContext(ctx))
	})
}

func loadUsers(config *galleryConfig) (usersFile, error) {
	file := config.usersFile()
	if file == "" {
		return usersFile{}, nil
	}
	snapshot, err := readUsersFile(file)
	if err != nil {
		return usersFile{}, fmt.Errorf("server.auth.usersFile: %w", err)
	}
	if err := snapshot.validate(); err != nil {
		return usersFile{}, fmt.Errorf("server.auth.usersFile %s: %w", file, err)
	}
	return snapshot, nil
}

func readUsersFile(file string) (usersFile, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return usersFile{}, err
	}
	var parsed any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		return usersFile{}, fmt.Errorf("parse %s: %w", file, gallerycli.HideValue(err))
	}
	if err := gallerycli.CheckColons(parsed); err != nil {
		return usersFile{}, fmt.Errorf("parse %s: %w", file, err)
	}
	asJSON, err := json.Marshal(parsed)
	if err != nil {
		return usersFile{}, fmt.Errorf("parse %s: %w", file, err)
	}
	var snapshot usersFile
	switch parsed.(type) {
	case []any:
		err = decodeStrict(asJSON, &snapshot.Users)
	case map[string]any:
		err = decodeStrict(asJSON, &snapshot)
	default:
		err = errors.New("expected a users sequence or mapping")
	}
	if err != nil {
		return usersFile{}, fmt.Errorf("parse %s: %w", file, err)
	}
	// A photo link without an end works for ever. It is kept and written with
	// a far date.
	for index, link := range snapshot.Links {
		if link.Expires.IsZero() {
			snapshot.Links[index].Expires, _ = linkEnd(forEver, time.Now().UTC().Truncate(time.Second))
		}
	}
	return snapshot, nil
}

func (snapshot usersFile) validate() error {
	if err := validateUsers(snapshot.Users); err != nil {
		return err
	}
	if err := validateInvites(snapshot.Invites); err != nil {
		return err
	}
	return validatePhotoLinks(snapshot.Links)
}

func validateUniqueUsernames(users []userConfig) error {
	seen := map[string]string{}
	for _, user := range users {
		name := strings.ToLower(user.Username)
		if previous, found := seen[name]; found {
			return fmt.Errorf("user %q collides with %q ignoring case",
				user.Username, previous)
		}
		seen[name] = user.Username
	}
	return nil
}

func validateUsers(users []userConfig) error {
	if len(users) == 0 {
		return errors.New("no user: an empty list would open the gallery")
	}
	if err := validateUniqueUsernames(users); err != nil {
		return err
	}
	linked := map[string]string{}
	admin := false
	for _, user := range users {
		name := user.Username
		if !usernamePattern.MatchString(name) || name == server.AnonymousUsername {
			return fmt.Errorf(
				"user name %q: use 1 to 64 of A-Z a-z 0-9 . _ - and not %q",
				name, server.AnonymousUsername,
			)
		}
		for _, followed := range user.Follows {
			if !usernamePattern.MatchString(followed) {
				return fmt.Errorf("user %q follows invalid username %q", name, followed)
			}
		}
		if user.Share != "" {
			if user.Admin {
				return fmt.Errorf("share user %q cannot be an admin", name)
			}
			if user.Filter == nil || strings.TrimSpace(*user.Filter) == "" {
				return fmt.Errorf("share user %q needs a filter", name)
			}
		}
		admin = admin || user.Admin
		for provider := range providers {
			id := *user.link(provider)
			if id == "" {
				continue
			}
			key := provider + " " + id
			if owner, taken := linked[key]; taken {
				return fmt.Errorf("the %s id is on both %q and %q", provider, owner, name)
			}
			linked[key] = name
		}
	}
	if !admin {
		return errors.New("the gallery needs an admin, and no user is one")
	}
	return nil
}

func writeUsersFile(file string, snapshot usersFile) error {
	var contents any = snapshot.Users
	if len(snapshot.Invites)+len(snapshot.Links) != 0 {
		contents = snapshot
	}
	data, err := yaml.Marshal(contents)
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(file, data, 0o600)
}

func (gallery *Gallery) editUsers(
	edit func(users []userConfig) ([]userConfig, error),
) error {
	return gallery.editUsersFile(func(snapshot *usersFile) error {
		users, err := edit(snapshot.Users)
		snapshot.Users = users
		return err
	})
}

func (gallery *Gallery) editUsersFile(edit func(*usersFile) error) error {
	file := gallery.config.usersFile()
	gallery.usersMutex.Lock()
	defer gallery.usersMutex.Unlock()
	before := gallery.access()
	next := usersFile{
		Users: slices.Clone(before.users), Invites: slices.Clone(before.invites), Links: slices.Clone(before.links),
	}
	if err := edit(&next); err != nil {
		return err
	}
	next.Links = slices.DeleteFunc(next.Links, func(link photoLinkConfig) bool {
		return userIndex(next.Users, link.User) < 0
	})
	next.Invites = slices.DeleteFunc(next.Invites, func(invite inviteConfig) bool {
		return invite.User != "" && userIndex(next.Users, invite.User) < 0
	})
	if err := next.validate(); err != nil {
		return err
	}
	built, err := gallery.newAccess(next.Users)
	if err != nil {
		return err
	}
	built.invites, built.links = next.Invites, next.Links
	if err := writeUsersFile(file, next); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}
	for _, user := range before.users {
		if lostCredential(user, next.Users) {
			gallery.sessions.endUser(user.Username)
		}
	}
	gallery.stateMutex.Lock()
	gallery.accessState = built
	gallery.stateMutex.Unlock()
	return nil
}

func lostCredential(before userConfig, users []userConfig) bool {
	index := userIndex(users, before.Username)
	if index < 0 {
		return true
	}
	after := users[index]
	return replaced(before.Password, after.Password) ||
		replaced(before.Google, after.Google) ||
		replaced(before.Facebook, after.Facebook) ||
		replaced(before.OIDC, after.OIDC) ||
		slices.ContainsFunc(before.Passkeys, func(passkey passkeyConfig) bool {
			return !slices.Contains(after.Passkeys, passkey)
		}) ||
		replaced(before.Share, after.Share)
}

func replaced(before, after string) bool {
	return before != "" && before != after
}

func (user *userConfig) link(provider string) *string {
	switch provider {
	case "google":
		return &user.Google
	case "facebook":
		return &user.Facebook
	case "oidc":
		return &user.OIDC
	}
	panic("unknown sign-in provider " + provider)
}

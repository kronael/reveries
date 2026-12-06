package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/server"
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

func (user *userConfig) canShowTag(name string) bool {
	owner := tagOwner(name)
	return owner == "" || user != nil &&
		(owner == user.Username || slices.Contains(user.Follows, owner))
}

var errUsersInline = errors.New(
	"users live in the configuration file: set server.auth.usersFile to edit them",
)

type access struct {
	auth    *server.Auth
	queries *plugins.QueryExecutor
	users   []userConfig
	gated   bool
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
		Registry:         gallery.plugins,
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
		ctx := context.WithValue(allowed.Context(), accessKey{}, current)
		next.ServeHTTP(writer, allowed.WithContext(ctx))
	})
}

func loadUsers(config *galleryConfig) ([]userConfig, error) {
	file := config.usersFile()
	if file == "" {
		users := config.inlineUsers()
		return users, validateUniqueUsernames(users)
	}
	users, err := readUsersFile(file)
	if err != nil {
		return nil, fmt.Errorf("server.auth.usersFile: %w", err)
	}
	if err := validateUsers(users); err != nil {
		return nil, fmt.Errorf("server.auth.usersFile %s: %w", file, err)
	}
	return users, nil
}

func readUsersFile(file string) ([]userConfig, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var parsed any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	asJSON, err := json.Marshal(parsed)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	var users []userConfig
	if err := decodeStrict(asJSON, &users); err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	return users, nil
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
		return errors.New("no admin user")
	}
	return nil
}

func writeUsersFile(file string, users []userConfig) error {
	data, err := yaml.Marshal(users)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(file), ".users-*")
	if err != nil {
		return err
	}
	// gone after the rename
	defer os.Remove(temporary.Name()) //nolint:errcheck
	_, err = temporary.Write(data)
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temporary.Name(), file)
}

func (gallery *Gallery) editUsers(
	edit func(users []userConfig) ([]userConfig, error),
) error {
	file := gallery.config.usersFile()
	if file == "" {
		return errUsersInline
	}
	gallery.usersMutex.Lock()
	defer gallery.usersMutex.Unlock()
	before := gallery.access().users
	next, err := edit(slices.Clone(before))
	if err != nil {
		return err
	}
	if err := validateUsers(next); err != nil {
		return err
	}
	built, err := gallery.newAccess(next)
	if err != nil {
		return err
	}
	if err := writeUsersFile(file, next); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}
	for _, user := range before {
		if lostCredential(user, next) {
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
	}
	panic("unknown sign-in provider " + provider)
}

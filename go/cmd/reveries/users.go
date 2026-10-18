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

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/server"
	"gopkg.in/yaml.v3"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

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

func (gallery *Gallery) newAccess(users []userConfig, saved bool) (*access, error) {
	config := gallery.config
	list := serverUsers(users)
	auth := server.NewAuth(list, config.authRules(), gallery.trusted, gallery.logger)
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
	current := &access{
		auth:    auth,
		queries: queries,
		gated:   auth != nil || config.publicFilter() != nil,
	}
	if saved {
		current.users = users
	}
	return current, nil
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
		allowed, ok := current.auth.Allow(writer, request)
		if !ok {
			return
		}
		ctx := context.WithValue(allowed.Context(), accessKey{}, current)
		next.ServeHTTP(writer, allowed.WithContext(ctx))
	})
}

func loadUsers(config *galleryConfig) (users []userConfig, saved bool, err error) {
	file := config.usersFile()
	if file == "" {
		return config.inlineUsers(), false, nil
	}
	users, err = readUsersFile(file)
	if err != nil {
		return nil, false, fmt.Errorf("server.auth.usersFile: %w", err)
	}
	if err := validateUsers(users); err != nil {
		return nil, false, fmt.Errorf("server.auth.usersFile %s: %w", file, err)
	}
	return users, true, nil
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

func validateUsers(users []userConfig) error {
	if len(users) == 0 {
		return errors.New("no user: an empty list would open the gallery")
	}
	seen := map[string]bool{}
	admin := false
	for _, user := range users {
		name := user.Username
		if !usernamePattern.MatchString(name) || name == server.AnonymousUsername {
			return fmt.Errorf(
				"user name %q: use 1 to 64 of A-Z a-z 0-9 . _ - and not %q",
				name, server.AnonymousUsername,
			)
		}
		if seen[name] {
			return fmt.Errorf("user %q is listed twice", name)
		}
		seen[name] = true
		admin = admin || user.Admin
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
	next, err := edit(slices.Clone(gallery.access().users))
	if err != nil {
		return err
	}
	if err := validateUsers(next); err != nil {
		return err
	}
	built, err := gallery.newAccess(next, true)
	if err != nil {
		return err
	}
	if err := writeUsersFile(file, next); err != nil {
		return fmt.Errorf("write %s: %w", file, err)
	}
	gallery.stateMutex.Lock()
	gallery.accessState = built
	gallery.stateMutex.Unlock()
	return nil
}

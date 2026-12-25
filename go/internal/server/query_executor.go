package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/plugins"
)

// QuerySettings is what the server's query executor is built from.
type QuerySettings struct {
	Users        []User
	PublicFilter *string
	Registry     *plugins.ExtensionRegistry

	// APIServerURL is the inference service semantic terms are embedded by;
	// empty when none is configured. APIServerTimeout is how long it has to
	// answer one request.
	APIServerURL     string
	APIServerTimeout time.Duration
}

// NewQueryExecutor composes the plugins the server queries with: semantic
// search always, and the user filter when a user or the public has one.
//
// Every user filter is run once against no entries, so a filter that names a
// key nothing serves fails here, naming the user, instead of failing on that
// user's first request or being skipped. A filter with a semantic term fails
// before that run, which would ask the inference service.
func NewQueryExecutor(
	settings QuerySettings, logf func(string, ...any),
) (*plugins.QueryExecutor, error) {
	executor := plugins.NewQueryExecutor()
	semantic := NewSemanticQuery(settings.APIServerURL, settings.APIServerTimeout)
	semantic.logf = logf
	executor.AddQueryPlugins([]plugins.QueryPlugin{
		searchQuery{},
		semantic,
		mediaQuery{key: "similar", executor: executor},
		mediaQuery{key: "face", executor: executor},
		storyQuery{},
	})
	if err := executor.AddRegistry(settings.Registry); err != nil {
		return nil, fmt.Errorf("resolve compiled query plugins: %w", err)
	}

	filter, err := NewUserFilter(settings.Users, settings.PublicFilter, logf)
	if err != nil {
		return nil, err
	}
	if filter == nil {
		return executor, nil
	}
	executor.AddQueryPlugins([]plugins.QueryPlugin{filter})

	for _, name := range filter.names {
		if len(findAST(filter.filters[name], isSemanticTerm)) > 0 {
			return nil, fmt.Errorf(
				"server.auth user %q: the filter uses semantic search, "+
					"which would ask the inference service on every query",
				name,
			)
		}
		queryContext := NewQueryContext(&PluginRequest{Username: name}, logf)
		_, err := executor.Execute(context.Background(), nil, "", queryContext)
		if err != nil {
			return nil, fmt.Errorf(
				"server.auth user %q: the filter cannot run: %s",
				name, ErrorChain(err),
			)
		}
	}
	return executor, nil
}

// QueryText reads the q parameter of a request into the text to query and the
// text an error message names it by. An absent parameter queries everything
// and is named undefined, as a template literal names it.
//
// Several values form an array and cannot be parsed as one query; the error
// carries that message, while the display joins the values.
func QueryText(values []string) (text, display string, err error) {
	switch len(values) {
	case 0:
		return "", "undefined", nil
	case 1:
		return values[0], values[0], nil
	}
	display = strings.Join(values, ",")
	return "", display, notTextError(display)
}

// RequestQueryText is QueryText for a request's parameters. The bracket forms
// q[], q[0] and q[x] are an array or an object to Express, so they fail as a
// repeated q does.
func RequestQueryText(params url.Values) (text, display string, err error) {
	values := slices.Clone(params["q"])
	bracketed := false
	for _, key := range slices.Sorted(maps.Keys(params)) {
		if strings.HasPrefix(key, "q[") {
			values = append(values, params[key]...)
			bracketed = true
		}
	}
	if !bracketed {
		return QueryText(values)
	}
	display = strings.Join(values, ",")
	return "", display, notTextError(display)
}

func notTextError(display string) error {
	cause := errors.New("text?.trim is not a function")
	return &plugins.QueryError{
		Message: "Failed to parse query '" + display + "': TypeError: " +
			cause.Error(),
		Cause: cause,
	}
}

// ErrorChain renders an error followed by every error it wraps, so a log
// line names the cause a response body hides. A wrapped error whose text the
// wrapper already ends with is not repeated.
func ErrorChain(err error) string {
	parts := []string{}
	for ; err != nil; err = errors.Unwrap(err) {
		text := err.Error()
		if len(parts) == 0 || !strings.HasSuffix(parts[len(parts)-1], text) {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, ": ")
}

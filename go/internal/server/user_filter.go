package server

import (
	"fmt"
	"slices"

	"github.com/kronael/reveries/go/internal/query"
)

// UserFilter ANDs each user's configured filter onto that user's queries. It
// is a query plugin: it rewrites the root of every query that has a request
// behind it, so the filter holds for every route that queries.
type UserFilter struct {
	names   []string
	filters map[string]*query.Node
}

const (
	matchNothing = "id:0 and not id:0"
	// NotHidden is on every user who is no admin, whatever their own filter says,
	// and on every public photo link.
	NotHidden = "not tag = hidden"
)

// NewUserFilter parses the filter of every user, and the public
// filter as the filter of the anonymous user. With users and no public filter
// the anonymous user gets a filter that matches no entry. It returns nil when
// there are no users and no filter.
//
// A filter that does not parse, or that is only an order, is an error naming
// the user. A configured user named anonymous with a filter keeps the name,
// and a configured public filter is dropped with a log line.
func NewUserFilter(
	users []User, publicFilter *string, logf func(string, ...any),
) (*UserFilter, error) {
	filtered := []User{}
	everything := NotHidden
	for _, user := range users {
		if user.Filter == nil && !user.Admin && user.Username != AnonymousUsername {
			user.Filter = &everything
		}
		if user.Filter != nil {
			filtered = append(filtered, user)
		}
	}
	anonymous := publicFilter
	if anonymous == nil && len(users) > 0 {
		nothing := matchNothing
		anonymous = &nothing
	}
	if anonymous != nil {
		named := func(user User) bool { return user.Username == AnonymousUsername }
		if !slices.ContainsFunc(filtered, named) {
			filtered = append(filtered, User{
				Username: AnonymousUsername, Filter: anonymous,
			})
		} else if publicFilter != nil {
			logf("Can not set public filter to existing user: anonymous. " +
				"Public filter is skipped")
		}
	}
	if len(filtered) == 0 {
		return nil, nil
	}

	filter := &UserFilter{filters: map[string]*query.Node{}}
	// a constant that parses
	parsedHidden, _ := query.Parse(NotHidden)
	hidden, _ := parsedHidden.Value.(*query.Node)
	for _, user := range filtered {
		parsed, err := query.Parse(*user.Filter)
		if err != nil {
			return nil, fmt.Errorf(
				"server.auth user %q: filter %q does not parse: %w",
				user.Username, query.Excerpt(*user.Filter, 100), err,
			)
		}
		value, _ := parsed.Value.(*query.Node)
		if value == nil {
			return nil, fmt.Errorf(
				"server.auth user %q: filter %q has no filter expression, "+
					"only an order",
				user.Username, query.Excerpt(*user.Filter, 100),
			)
		}
		if !user.Admin && *user.Filter != NotHidden {
			value = &query.Node{Type: "and", Value: []*query.Node{value, hidden}, HasValue: true}
		}
		logf("set query filter for user %s: %s", user.Username, *user.Filter)
		if _, known := filter.filters[user.Username]; !known {
			filter.names = append(filter.names, user.Username)
		}
		filter.filters[user.Username] = value
	}
	return filter, nil
}

func (filter *UserFilter) Name() string { return "userFilterQuery" }

func (filter *UserFilter) Order() float64 { return 1 }

// QueryTransformRules reports the one rule that ANDs the filter onto a query.
func (filter *UserFilter) QueryTransformRules() []query.TransformRule {
	return []query.TransformRule{{Transform: filter.transform}}
}

func (filter *UserFilter) transform(
	node *query.Node, context *query.Context,
) *query.Node {
	request, _ := context.Plugin["req"].(*PluginRequest)
	if node.Type != "query" || request == nil {
		return nil
	}
	username := request.Username
	if username == "" {
		username = AnonymousUsername
	}
	value, filtered := filter.filters[username]
	if !filtered {
		return nil
	}

	clone := query.CloneAST(value)
	rewritten := *node
	rewritten.HasValue = true
	existing, _ := node.Value.(*query.Node)
	if existing == nil {
		rewritten.Value = clone
		return &rewritten
	}
	rewritten.Value = &query.Node{
		Type:     "and",
		Value:    []*query.Node{clone, existing},
		HasValue: true,
		Col:      node.Col,
	}
	return &rewritten
}

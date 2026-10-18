package server

import "github.com/reveries-gallery/reveries/go/internal/query"

// QueryContextLogModule is the @home-gallery/logger module name the query
// context logs under.
const QueryContextLogModule = "server.queryContext"

// AnonymousUsername is the name a request without a user carries into a query.
const AnonymousUsername = "anonymous"

// RequestInfo is what a query needs to know about the incoming request.
type RequestInfo struct {
	// Method is empty for an internal query that has no request behind it.
	Method string
	// RemoteAddress is the client address from ClientIP.
	RemoteAddress string
	IgnoreAuth    any
	Username      string
}

// PluginRequest is the request a query plugin sees.
type PluginRequest struct {
	RemoteAddress string
	IgnoreAuth    any
	Username      string
}

// QueryContextRequest builds the request a query plugin receives.
//
// A query without a request behind it reports none, which plugins test for. A
// request without a user queries as the anonymous one.
func QueryContextRequest(request RequestInfo) (PluginRequest, bool) {
	if request.Method == "" {
		return PluginRequest{}, false
	}

	username := request.Username
	if username == "" {
		username = AnonymousUsername
	}
	return PluginRequest{
		RemoteAddress: request.RemoteAddress,
		IgnoreAuth:    request.IgnoreAuth,
		Username:      username,
	}, true
}

// NewQueryContext builds the context the server runs a query with. Matching a
// bare word reads StringifyEntry's text.
//
// A comparison nothing serves ends the query with a *query.UnknownKeyError and
// a list, exists or count expression nothing serves with a
// *query.UnservedExpressionError, so a typo, disabled feature, or plugin that
// did not load cannot look like a full-library match. An unknown ordering is
// logged through logf and does not stop the query.
func NewQueryContext(
	request *PluginRequest, logf func(format string, args ...any),
) *query.Context {
	plugin := map[string]any{}
	if request != nil {
		plugin["req"] = request
	}
	return &query.Context{
		Text: func(entry *query.Entry) (string, error) {
			return query.StringifyEntry(entry.Fields)
		},
		HandleError: func(
			node *query.Node, _ *query.Context, reason string,
		) (bool, error) {
			switch node.Type {
			case "cmp":
				return false, &query.UnknownKeyError{Key: node.Key, Op: node.Operation}
			case "keyValue":
				return false, &query.UnknownKeyError{Key: node.Key, Op: ":"}
			case "orderKey", "orderFn":
				logf("Query error occured: %s", reason)
				return false, nil
			}
			return false, &query.UnservedExpressionError{Type: node.Type, Reason: reason}
		},
		Plugin: plugin,
	}
}

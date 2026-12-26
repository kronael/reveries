package server

import "github.com/kronael/reveries/go/internal/query"

// AnonymousUsername is the name a request without a user carries into a query.
const AnonymousUsername = "anonymous"

// PluginRequest is the request a query plugin sees.
type PluginRequest struct {
	Username string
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

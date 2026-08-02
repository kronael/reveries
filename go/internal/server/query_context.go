package server

// QueryContextLogModule is the @home-gallery/logger module name the query
// context logs under.
const QueryContextLogModule = "server.queryContext"

// AnonymousUsername is the name a request without a user carries into a query.
const AnonymousUsername = "anonymous"

// RequestInfo is what a query needs to know about the incoming request.
type RequestInfo struct {
	// Method is empty for an internal query that has no request behind it.
	Method        string
	ForwardedFor  string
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
// forwarded address wins over the socket address so a proxied client is named,
// and a request without a user queries as the anonymous one.
func QueryContextRequest(request RequestInfo) (PluginRequest, bool) {
	if request.Method == "" {
		return PluginRequest{}, false
	}

	remote := request.ForwardedFor
	if remote == "" {
		remote = request.RemoteAddress
	}
	username := request.Username
	if username == "" {
		username = AnonymousUsername
	}
	return PluginRequest{
		RemoteAddress: remote,
		IgnoreAuth:    request.IgnoreAuth,
		Username:      username,
	}, true
}

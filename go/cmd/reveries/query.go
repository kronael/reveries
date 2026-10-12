package main

import (
	"net"
	"net/http"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

// query selects from entries what text asks for, as the user behind request
// sees it: the user's filter is part of every query.
func (gallery *Gallery) query(
	request *http.Request, entries []*query.Entry, text string,
) ([]*query.Entry, error) {
	result, err := gallery.executeQuery(request, entries, text, false)
	if err != nil {
		return nil, err
	}
	return result.Entries, nil
}

func (gallery *Gallery) executeQuery(
	request *http.Request, entries []*query.Entry, text string, search bool,
) (*plugins.QueryResult, error) {
	username, ignoreAuth := server.RequestUser(request.Context())
	peer, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		peer = request.RemoteAddr
	}
	pluginRequest, _ := server.QueryContextRequest(server.RequestInfo{
		Method:        request.Method,
		ForwardedFor:  strings.Join(request.Header.Values("X-Forwarded-For"), ", "),
		RemoteAddress: peer,
		IgnoreAuth:    ignoreAuth,
		Username:      username,
	})

	queryContext := server.NewQueryContext(&pluginRequest, gallery.logf)
	queryContext.Plugin["search"] = search
	result, err := gallery.queries.Execute(
		request.Context(), entries, text, queryContext,
	)
	if err != nil {
		return nil, err
	}
	return result, nil
}

// firstEntries reports the entries the index page carries, as the requesting
// user sees them. A failing query yields none, so the page still renders.
func (gallery *Gallery) firstEntries(
	request *http.Request, entries []*query.Entry,
) []any {
	first := server.FirstEntries(
		entries, initialEntryCount,
		func(all []*query.Entry) ([]*query.Entry, error) {
			selected, err := gallery.query(request, all, "")
			if err != nil {
				gallery.logf(
					"Failed to query database for first entries. "+
						"Return empty list: %s", server.ErrorChain(err),
				)
			}
			return selected, err
		},
	)
	return rawEntries(first)
}

func rawEntries(entries []*query.Entry) []any {
	raws := make([]any, len(entries))
	for index, entry := range entries {
		raws[index] = entry.Raw
	}
	return raws
}

// sharedPage is what a /view or /share path changes about the index page.
type sharedPage struct {
	// shared is false for a path that addresses no entry; the page then
	// carries the first entries.
	shared          bool
	entries         []any
	metaTags        string
	disableFeatures bool
}

// sharePage looks up the entry a /view/<id> or /share/<id> path addresses
// among what the requesting user may see. An id that names no visible entry
// leaves the page with none, and never reveals why.
func (gallery *Gallery) sharePage(
	request *http.Request, entries []*query.Entry,
) (sharedPage, error) {
	kind, id := server.SharePath(request.URL.EscapedPath())
	if kind == "" {
		return sharedPage{}, nil
	}
	page := sharedPage{
		shared:          true,
		entries:         []any{},
		disableFeatures: kind == "share",
	}
	if !server.IsShareID(id) {
		return page, nil
	}

	found, err := gallery.query(request, entries, "id:"+id)
	if err != nil {
		return sharedPage{}, err
	}
	if len(found) == 0 {
		return page, nil
	}
	page.entries = rawEntries(found[:1])
	page.metaTags = server.SocialMetaTags(
		server.MetaEntryOf(found[0].Fields), gallery.metaRequest(request),
	)
	return page, nil
}

// metaRequest names the address a share page's meta tags point at. The
// protocol follows X-Forwarded-Proto, because the gallery is served behind
// proxies that terminate TLS.
func (gallery *Gallery) metaRequest(request *http.Request) server.MetaRequest {
	protocol := "http"
	if request.TLS != nil {
		protocol = "https"
	}
	if forwarded := request.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		protocol = forwarded
	}
	protocol, _, _ = strings.Cut(protocol, ",")
	return server.MetaRequest{
		Protocol:  strings.TrimSpace(protocol),
		Host:      request.Host,
		BasePath:  gallery.config.Server.BasePath,
		PublicURL: gallery.config.Server.PublicURL,
	}
}

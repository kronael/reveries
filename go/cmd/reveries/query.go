package main

import (
	"context"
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
	clientIP := server.ClientIP(
		request.RemoteAddr, request.Header.Values("X-Forwarded-For"), gallery.trusted,
	)
	return gallery.queryAs(
		request.Context(), gallery.accessFor(request),
		server.RequestInfo{
			Method:        request.Method,
			RemoteAddress: clientIP,
			IgnoreAuth:    ignoreAuth,
			Username:      username,
		},
		entries, text, search,
	)
}

func (gallery *Gallery) queryAs(
	ctx context.Context, current *access, info server.RequestInfo,
	entries []*query.Entry, text string, search bool,
) (*plugins.QueryResult, error) {
	pluginRequest, _ := server.QueryContextRequest(info)
	queryContext := server.NewQueryContext(&pluginRequest, gallery.logf)
	queryContext.Plugin["search"] = search
	return current.queries.Execute(ctx, entries, text, queryContext)
}

// visibility runs the requesting user's filter over the entries ids name, in
// one query, and answers which ids that user may see. A gated gallery shows an
// id that names no entry to nobody.
func (gallery *Gallery) visibility(
	request *http.Request, generation *galleryGeneration, ids []string,
) (func(id string) bool, error) {
	if !gallery.accessFor(request).gated {
		return func(string) bool { return true }, nil
	}
	if generation == nil {
		return func(string) bool { return false }, nil
	}
	entries := make([]*query.Entry, 0, len(ids))
	for _, id := range ids {
		if entry := generation.byID[id]; entry != nil {
			entries = append(entries, entry)
		}
	}
	shown, err := gallery.query(request, entries, "")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(shown))
	for _, entry := range shown {
		seen[entryID(entry)] = true
	}
	return func(id string) bool { return seen[id] }, nil
}

// everyShown is true when shown accepts every id: an event is visible only
// when all its targets are.
func everyShown(shown func(string) bool, ids []string) bool {
	for _, id := range ids {
		if !shown(id) {
			return false
		}
	}
	return true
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
	entries         []*query.Entry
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
		entries:         []*query.Entry{},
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
	page.entries = found[:1]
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

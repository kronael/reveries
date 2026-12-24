package main

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/kronael/reveries/go/internal/server"
)

func (gallery *Gallery) bootstrapPage(request *http.Request, generation *galleryGeneration, share sharedPage) (searchPage, string, int, error) {
	text, _, err := server.RequestQueryText(request.URL.Query())
	if err != nil {
		return searchPage{}, "", http.StatusBadRequest, err
	}
	page := searchPage{Items: []searchItem{}, Limit: 200}
	id := server.ViewID(request.URL.EscapedPath())
	if share.shared && len(share.entries) == 0 {
		return page, text, http.StatusOK, nil
	}
	params := url.Values{"q": {text}, "limit": {"200"}}
	if id != "" {
		params.Set("around", id)
	}
	if strings.EqualFold(strings.Trim(request.URL.EscapedPath(), "/"), "play") {
		params.Set("slideshow", "1")
	}
	cloned := request.Clone(request.Context())
	cloned.URL.RawQuery = params.Encode()
	page, status, err := gallery.searchGenerationPage(cloned, generation)
	return page, text, status, err
}

package main

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

func (gallery *Gallery) bootstrapPage(request *http.Request, generation *galleryGeneration, share sharedPage) (searchPage, string, int, error) {
	text, _, err := server.RequestQueryText(request.URL.Query())
	if err != nil {
		return searchPage{}, "", http.StatusBadRequest, err
	}
	page := searchPage{Items: []searchItem{}, Limit: 200}
	kind, id := server.SharePath(request.URL.EscapedPath())
	if kind == "share" || share.shared && len(share.entries) == 0 {
		for _, entry := range share.entries {
			page.Items = append(page.Items, generation.metadata[entry].item)
		}
		page.Total = len(page.Items)
		return page, text, http.StatusOK, nil
	}
	params := url.Values{"q": {text}, "limit": {"200"}}
	if kind == "view" {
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

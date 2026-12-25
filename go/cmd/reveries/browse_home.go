package main

import (
	"net/http"

	"github.com/kronael/reveries/go/internal/query"
)

var browseCategories = []browseRow{
	{Key: "years", Title: "Years"},
	{Key: "people", Title: "People"},
	{Key: "stories", Title: "Stories"},
	{Key: "trips", Title: "Trips"},
	{Key: "albums", Title: "Albums"},
	{Key: "users", Title: "Users"},
	{Key: "places", Title: "Places"},
	{Key: "all", Title: "All photos"},
}

func (gallery *Gallery) browseHome(request *http.Request, browse browseRequest,
	generation *galleryGeneration, entries []*query.Entry, user userConfig, merges mergeView,
) ([]browseRow, int) {
	categories := []browseRow{}
	for _, row := range browseCategories {
		if gallery.isBrowseDisabled(request, row.Key) {
			continue
		}
		if row.Key == "users" {
			row.Count = len(gallery.listedUsers(request))
		}
		categories = append(categories, row)
	}
	seenIDs := make(map[string]bool, len(entries))
	tagsEnabled := !gallery.browseFlag("tag")
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		id := metadata.item.ID
		if seenIDs[id] {
			continue
		}
		seenIDs[id] = true
		mergedPerson := len(merges.byEntry[id]) != 0
		for index := range categories {
			if browseEligible(metadata, categories[index].Key, tagsEnabled, user, mergedPerson) {
				categories[index].Count++
			}
		}
	}
	rows := []browseRow{}
	for _, row := range categories {
		hasUndo := row.Key == "people" && user.Username != "" && user.Share == "" &&
			len(merges.history) > 0 && !gallery.personMergeEditingDisabled()
		if row.Count == 0 && !hasUndo {
			continue
		}
		if row.Key == "all" {
			row.Query = browseQuery(browse.scope, browse.order)
		}
		rows = append(rows, row)
	}
	return rows, len(seenIDs)
}

package main

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/stories"
)

// browseStories answers browse=stories with one row per story, and with a
// section, which is a story's key, the pictures of that row.
func (gallery *Gallery) browseStories(request *http.Request,
	generation *galleryGeneration, limit int,
) (browsePage, int, error) {
	params := request.URL.Query()
	if err := singleBrowseParameters(params); err != nil {
		return browsePage{}, 400, err
	}
	browse, err := gallery.parseBrowseRequest(request, params, "stories", "", limit)
	if err != nil {
		return browsePage{}, 400, err
	}
	list, err := gallery.storyList(request, generation)
	if err != nil {
		return browsePage{}, 500, err
	}
	page := browsePage{Level: "sections", Category: "stories", Offset: browse.offset, Limit: browse.limit,
		Categories: []browseRow{}, Sections: []browseRow{}, Groups: []browseGroup{}}
	if params.Has("section") {
		index := slices.IndexFunc(list, func(story stories.Story) bool { return story.Key == browse.section })
		if index < 0 {
			return browsePage{}, 404, errors.New("story not found")
		}
		return storyPictures(page, params, generation, list[index])
	}
	rows := []browseRow{}
	for _, story := range newestFirst(list) {
		row := browseRow{Key: story.Key, Title: stories.Title(story.Key)}
		for _, episode := range story.Episodes {
			row.Count += len(episode)
		}
		page.Count += row.Count
		rows = append(rows, row)
	}
	from, to, err := browseWindow(&page, params, rows)
	if err != nil {
		return browsePage{}, 404, err
	}
	page.Sections = rows[from:to]
	// Only the rows sent get a query: writing one costs a parse.
	for index := range page.Sections {
		page.Sections[index].Query, err = storyQuery(page.Sections[index].Key)
		if err != nil {
			return browsePage{}, 500, err
		}
	}
	return page, 200, nil
}

// newestFirst turns around the dated stories, which come oldest first. The
// folder stories of undated photos stay after them.
func newestFirst(list []stories.Story) []stories.Story {
	ordered := slices.Clone(list)
	dated := slices.IndexFunc(ordered, func(story stories.Story) bool {
		return strings.HasPrefix(story.Key, "folder/")
	})
	if dated < 0 {
		dated = len(ordered)
	}
	slices.Reverse(ordered[:dated])
	return ordered
}

// storyPictures fills page with the pictures of every episode of story, each a
// card that opens its photo inside the story.
func storyPictures(page browsePage, params url.Values,
	generation *galleryGeneration, story stories.Story,
) (browsePage, int, error) {
	text, err := storyQuery(story.Key)
	if err != nil {
		return browsePage{}, 500, err
	}
	score := func(entry *query.Entry) float64 { return generation.metadata[entry].score }
	rows := []browseRow{}
	cards := []browseGroup{}
	for _, episode := range story.Episodes {
		for _, photo := range stories.Pictures(episode, score) {
			item := generation.metadata[photo].item
			row := browseRow{Key: item.ID, Title: stories.Title(story.Key), Count: 1, Query: text}
			rows = append(rows, row)
			cards = append(cards, browseGroup{browseRow: row, Kind: "photo", Covers: browseCoverOf(item)})
		}
	}
	page.Level, page.Count = "groups", len(rows)
	from, to, err := browseWindow(&page, params, rows)
	if err != nil {
		return browsePage{}, 404, err
	}
	page.Groups = cards[from:to]
	return page, 200, nil
}

package main

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/stories"
)

// browseStories answers browse=stories with one row per story that the search
// of the query text matches, and browse=after with the rows that follow the
// story of the query text. With a section, which is a story's key, it answers
// the pictures of that row.
func (gallery *Gallery) browseStories(request *http.Request,
	generation *galleryGeneration, text string, limit int,
) (browsePage, int, error) {
	params := request.URL.Query()
	if err := singleBrowseParameters(params); err != nil {
		return browsePage{}, 400, err
	}
	browse, err := gallery.parseBrowseRequest(request, params, "stories", "", limit)
	if err != nil {
		return browsePage{}, 400, err
	}
	page := browsePage{Level: "sections", Category: params.Get("browse"), Offset: browse.offset, Limit: browse.limit,
		Categories: []browseRow{}, Sections: []browseRow{}, Groups: []browseGroup{}}
	key, search := "", storySearch(text)
	if page.Category == "after" {
		key, search = splitStory(text)
	}
	list, notice, err := gallery.storyList(request, generation, search)
	if err != nil {
		return browsePage{}, 400, errors.New(searchError(err))
	}
	page.Notice = notice
	if params.Has("section") {
		index := slices.IndexFunc(list, func(story stories.Story) bool { return story.Key == browse.section })
		if index < 0 {
			return browsePage{}, 404, errors.New("story not found")
		}
		return storyPictures(page, params, generation, list[index], search)
	}
	rows := []browseRow{}
	if page.Category == "after" {
		current := slices.IndexFunc(list, func(story stories.Story) bool { return story.Key == key })
		if current < 0 {
			page.Note = "This story has no photos any more."
			return page, 200, nil
		}
		related, err := gallery.relatedStories(request, generation, list, current)
		if err != nil {
			return browsePage{}, 500, err
		}
		for _, next := range related {
			row := storyRow(next.Story)
			row.Title = next.Reason + " · " + row.Title
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			page.Note = "There is no other story to go on to."
			if search != "" {
				page.Note = "No more matching stories."
			}
		}
	} else {
		page.Search = searchLabel(search)
		for _, story := range newestFirst(list) {
			rows = append(rows, storyRow(story))
		}
		if len(rows) == 0 && search != "" {
			page.Note = "No photos found."
		}
	}
	for _, row := range rows {
		page.Count += row.Count
	}
	from, to, err := browseWindow(&page, params, rows)
	if err != nil {
		return browsePage{}, 404, err
	}
	page.Sections = rows[from:to]
	// Only the rows sent get a query: writing one costs a parse.
	for index := range page.Sections {
		page.Sections[index].Query, err = storyQuery(page.Sections[index].Key, search)
		if err != nil {
			return browsePage{}, 500, err
		}
	}
	return page, 200, nil
}

func storyRow(story stories.Story) browseRow {
	row := browseRow{Key: story.Key, Title: stories.Title(story.Key)}
	for _, episode := range story.Episodes {
		row.Count += len(episode)
	}
	return row
}

func isFolderStory(story stories.Story) bool {
	return strings.HasPrefix(story.Key, "folder/")
}

// newestFirst turns around the dated stories, which come oldest first. The
// folder stories of undated photos stay after them.
func newestFirst(list []stories.Story) []stories.Story {
	ordered := slices.Clone(list)
	dated := slices.IndexFunc(ordered, isFolderStory)
	if dated < 0 {
		dated = len(ordered)
	}
	slices.Reverse(ordered[:dated])
	return ordered
}

// storyPictures fills page with the pictures of story, each a
// card that opens its photo inside the story.
func storyPictures(page browsePage, params url.Values,
	generation *galleryGeneration, story stories.Story, search string,
) (browsePage, int, error) {
	text, err := storyQuery(story.Key, search)
	if err != nil {
		return browsePage{}, 500, err
	}
	rows := []browseRow{}
	cards := []browseGroup{}
	for _, photo := range story.Pictures {
		item := generation.metadata[photo].item
		row := browseRow{Key: item.ID, Title: stories.Title(story.Key), Count: 1, Query: text}
		rows = append(rows, row)
		cards = append(cards, browseGroup{browseRow: row, Kind: "photo", Covers: browseCoverOf(item)})
	}
	page.Level, page.Count = "groups", len(rows)
	from, to, err := browseWindow(&page, params, rows)
	if err != nil {
		return browsePage{}, 404, err
	}
	page.Groups = cards[from:to]
	return page, 200, nil
}

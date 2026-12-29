package main

import (
	"net/http"
	"slices"
	"sync"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/stories"
)

const storyListLimit = 8

// storyListKey is what a story list depends on besides the generation: as in
// answerKey the access state and the user, and the search that narrows it.
type storyListKey struct {
	access           *access
	username, search string
}

// storyLists keeps the stories built for each viewer and search. It lives and
// dies with its generation; a list past the limit clears it.
type storyLists struct {
	mutex sync.Mutex
	lists map[storyListKey]foundStories
}

type foundStories struct {
	stories []stories.Story
	notice  string
}

func (kept *storyLists) get(key storyListKey) (foundStories, bool) {
	kept.mutex.Lock()
	defer kept.mutex.Unlock()
	list, found := kept.lists[key]
	return list, found
}

func (kept *storyLists) put(key storyListKey, list foundStories) {
	kept.mutex.Lock()
	defer kept.mutex.Unlock()
	_, found := kept.lists[key]
	if kept.lists == nil || !found && len(kept.lists) == storyListLimit {
		kept.lists = map[storyListKey]foundStories{}
	}
	kept.lists[key] = list
}

// storyList cuts stories from the photos of generation that the user behind
// request may see. A search keeps the stories and photos it matches. A list
// with a notice is kept by its screen and serves only the rows of it; the next
// screen asks the inference service again.
func (gallery *Gallery) storyList(
	request *http.Request, generation *galleryGeneration, search string,
) ([]stories.Story, string, error) {
	username := server.RequestUser(request.Context())
	key := storyListKey{access: gallery.accessFor(request), username: username, search: search}
	isRow := request.URL.Query().Has("section")
	if list, found := generation.stories.get(key); found && (list.notice == "" || isRow) {
		return list.stories, list.notice, nil
	}
	var list []stories.Story
	var notice string
	if search == "" {
		visible, err := gallery.queryAs(request.Context(), key.access, username,
			generation.entries, "order by date asc", false)
		if err != nil {
			return nil, "", err
		}
		user, _ := gallery.requestUser(request)
		list = stories.Build(visible.Entries, user.canShowTag)
	} else {
		all, _, err := gallery.storyList(request, generation, "")
		if err != nil {
			return nil, "", err
		}
		matches, err := gallery.executeQuery(request, generation.entries, search, true)
		if err != nil {
			return nil, "", err
		}
		list, notice = matchingStories(all, matches.Entries), matches.Notice
	}
	choosePictures(list, func(photo *query.Entry) float64 { return generation.metadata[photo].score })
	if notice == "" || !isRow {
		generation.stories.put(key, foundStories{list, notice})
	}
	return list, notice, nil
}

func matchingStories(list []stories.Story, matches []*query.Entry) []stories.Story {
	matched := make(map[*query.Entry]bool, len(matches))
	for _, photo := range matches {
		matched[photo] = true
	}
	isUnmatched := func(photo *query.Entry) bool { return !matched[photo] }
	kept := []stories.Story{}
	for _, story := range list {
		episodes := [][]*query.Entry{}
		for _, episode := range story.Episodes {
			if found := slices.DeleteFunc(slices.Clone(episode), isUnmatched); len(found) > 0 {
				episodes = append(episodes, found)
			}
		}
		if len(episodes) > 0 {
			story.Episodes, story.Pictures = episodes, nil
			kept = append(kept, story)
		}
	}
	return kept
}

func choosePictures(list []stories.Story, score func(*query.Entry) float64) {
	for position, story := range list {
		for _, episode := range story.Episodes {
			list[position].Pictures = append(list[position].Pictures, stories.Pictures(episode, score)...)
		}
	}
}

// requestStories supplies the story: key of one request's query.
type requestStories struct {
	gallery *Gallery
	request *http.Request
	// list is cut on the first story: term and serves the others.
	list []stories.Story
}

// MembersOf names the photos by id, so that a reload between a request's start
// and its query does not empty the story.
func (supplied *requestStories) MembersOf(key string) (map[string]bool, error) {
	if supplied.list == nil {
		list, _, err := supplied.gallery.storyList(supplied.request, supplied.gallery.snapshot(), "")
		if err != nil {
			return nil, err
		}
		supplied.list = list
	}
	members := map[string]bool{}
	for _, story := range supplied.list {
		if story.Key != key {
			continue
		}
		for _, episode := range story.Episodes {
			for _, photo := range episode {
				members[entryID(photo)] = true
			}
		}
	}
	return members, nil
}

package main

import (
	"net/http"
	"slices"
	"sync"
	"unicode/utf16"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/stories"
)

const storyListLimit = 8

// storyViewer is what the photos a request may see depend on besides the
// generation, as in answerKey: the access state it was admitted under and the user.
type storyViewer struct {
	access   *access
	username string
}

// storyLists keeps the stories built for each viewer. It lives and dies with its
// generation; a viewer past the limit clears it.
type storyLists struct {
	mutex sync.Mutex
	lists map[storyViewer][]stories.Story
}

func (kept *storyLists) get(viewer storyViewer) ([]stories.Story, bool) {
	kept.mutex.Lock()
	defer kept.mutex.Unlock()
	list, found := kept.lists[viewer]
	return list, found
}

func (kept *storyLists) put(viewer storyViewer, list []stories.Story) {
	kept.mutex.Lock()
	defer kept.mutex.Unlock()
	_, found := kept.lists[viewer]
	if kept.lists == nil || !found && len(kept.lists) == storyListLimit {
		kept.lists = map[storyViewer][]stories.Story{}
	}
	kept.lists[viewer] = list
}

// storyList cuts stories from the photos of generation that the user behind
// request may see.
func (gallery *Gallery) storyList(
	request *http.Request, generation *galleryGeneration,
) ([]stories.Story, error) {
	username, _ := server.RequestUser(request.Context())
	viewer := storyViewer{access: gallery.accessFor(request), username: username}
	if list, found := generation.stories.get(viewer); found {
		return list, nil
	}
	visible, err := gallery.queryAs(request.Context(), viewer.access, gallery.requestInfo(request),
		generation.entries, "order by date asc", false)
	if err != nil {
		return nil, err
	}
	list := compactStories(stories.Build(visible.Entries), len(visible.Entries),
		func(photo *query.Entry) float64 { return generation.metadata[photo].score })
	generation.stories.put(viewer, list)
	return list, nil
}

// compactStories drops the spare room that building left, so a kept list holds
// each photo once in one array. It also chooses the pictures of each story.
func compactStories(list []stories.Story, photoCount int,
	score func(*query.Entry) float64,
) []stories.Story {
	photos := make([]*query.Entry, 0, photoCount)
	for position, story := range list {
		episodes := make([][]*query.Entry, len(story.Episodes))
		var pictures []*query.Entry
		for index, episode := range story.Episodes {
			start := len(photos)
			photos = append(photos, episode...)
			episodes[index] = photos[start:len(photos):len(photos)]
			pictures = append(pictures, stories.Pictures(episode, score)...)
		}
		list[position].Episodes, list[position].Pictures = episodes, slices.Clone(pictures)
	}
	return slices.Clone(list)
}

// storyQuery is what the viewer steps through for the story of key.
func storyQuery(key string) (string, error) {
	term, err := suggestionQuery("story:", key)
	if err != nil {
		return "", err
	}
	return browseQuery("", "order by date asc", term), nil
}

func splitStory(text string) (key, search string) {
	scope, _, err := browseScope(text)
	if err != nil {
		return "", ""
	}
	parsed, err := query.Parse(scope)
	if err != nil {
		return "", ""
	}
	root, _ := parsed.Value.(*query.Node)
	terms := []*query.Node{root}
	if root.Type == "terms" {
		terms = root.Value.([]*query.Node)
	}
	first := terms[0]
	if first.Type == "paren" {
		first, _ = first.Value.(*query.Node)
	}
	if first == nil || first.Type != "keyValue" || first.Key != "story" {
		return "", ""
	}
	value, _ := first.Value.(*query.Node)
	key, _ = value.Value.(string)
	if len(terms) > 1 {
		search = string(utf16.Decode(utf16.Encode([]rune(scope))[terms[1].Col-1:]))
		if len(terms) == 2 && terms[1].Type == "paren" {
			search = search[1 : len(search)-1]
		}
	}
	return key, search
}

// requestStories supplies the story: key of one request's query.
type requestStories struct {
	gallery *Gallery
	request *http.Request
}

// MembersOf names the photos by id, so that a reload between a request's start
// and its query does not empty the story.
func (supplied requestStories) MembersOf(key string) (map[string]bool, error) {
	list, err := supplied.gallery.storyList(supplied.request, supplied.gallery.snapshot())
	if err != nil {
		return nil, err
	}
	members := map[string]bool{}
	for _, story := range list {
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

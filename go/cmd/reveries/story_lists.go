package main

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/kronael/reveries/go/internal/plugins"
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

// foundStories is a story list and the notice of the search that narrowed it.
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
	username, _ := server.RequestUser(request.Context())
	key := storyListKey{access: gallery.accessFor(request), username: username, search: search}
	isRow := request.URL.Query().Has("section")
	if list, found := generation.stories.get(key); found && (list.notice == "" || isRow) {
		return list.stories, list.notice, nil
	}
	var list []stories.Story
	var photoCount int
	var notice string
	if search == "" {
		visible, err := gallery.queryAs(request.Context(), key.access, gallery.requestInfo(request),
			generation.entries, "order by date asc", false)
		if err != nil {
			return nil, "", err
		}
		list, photoCount = stories.Build(visible.Entries), len(visible.Entries)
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
		photoCount = len(matches.Entries)
	}
	list = compactStories(list, photoCount,
		func(photo *query.Entry) float64 { return generation.metadata[photo].score })
	if notice == "" || !isRow {
		generation.stories.put(key, foundStories{list, notice})
	}
	return list, notice, nil
}

// matchingStories keeps the matched photos of list, without moving a cut.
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
			story.Episodes = episodes
			kept = append(kept, story)
		}
	}
	return kept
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

// storySearch is the search text asks for, without its order.
func storySearch(text string) string {
	if _, _, order := listName(text); order != nil {
		text = string(utf16.Decode(utf16.Encode([]rune(text))[:*order]))
	}
	return strings.TrimSpace(text)
}

// storyQuery is what the viewer steps through for the story of key, narrowed by
// a written search.
func storyQuery(key, search string) string {
	term := `story:"` + strings.ReplaceAll(key, `"`, `\"`) + `"`
	return browseQuery("", "order by date asc", term, search)
}

// writtenSearch is search as a part of a longer query: plain words that only
// Search can read are quoted. A backslash in them only separates words.
func writtenSearch(search string) string {
	if _, err := query.Parse(search); err != nil {
		return `"` + strings.NewReplacer(`"`, `\"`, `\`, " ").Replace(search) + `"`
	}
	return search
}

// searchLabel names a search on a story: a tag, person or the like by its
// title, plain words by themselves.
func searchLabel(search string) string {
	if parsed, err := plugins.ParseSearch(search); err == nil {
		if root, _ := parsed.Value.(*query.Node); root != nil {
			if label := termLabel(root); label != "" {
				return label
			}
		}
	}
	return search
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
			// writtenSearch quotes the words that only Search can read.
			if inner, _ := terms[1].Value.(*query.Node); inner != nil && inner.Type == "text" {
				words, _ := inner.Value.(string)
				if _, err := query.Parse(words); err != nil {
					search = words
				}
			}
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
	list, _, err := supplied.gallery.storyList(supplied.request, supplied.gallery.snapshot(), "")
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

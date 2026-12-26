package main

import (
	"strings"
	"unicode/utf16"

	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/query"
)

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

// splitStory returns the story key that a query opens with and the search that
// narrows it, both empty for any other query.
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

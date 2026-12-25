package server

import (
	"github.com/kronael/reveries/go/internal/query"
)

const storyKey = "story"

// StoryMembers answers which photos, by id, make up the story of a key for the
// viewer of one request.
type StoryMembers interface {
	MembersOf(key string) (map[string]bool, error)
}

// storyQuery serves story: from the StoryMembers a request supplies. A query
// without them, such as the run that checks a user filter, does not know the key.
type storyQuery struct{}

func (storyQuery) Name() string   { return storyKey }
func (storyQuery) Order() float64 { return 11 }

func (storyQuery) HandleQuery(node *query.Node, current *query.Context, _ string) (bool, error) {
	stories, supplied := current.Plugin[storyKey].(StoryMembers)
	if node.Type != "keyValue" || node.Key != storyKey || !supplied {
		return false, nil
	}
	members, err := stories.MembersOf(semanticText(node.Value))
	if err != nil {
		return false, err
	}
	node.Filter = func(entry *query.Entry) (bool, error) {
		id, _ := entry.Fields["id"].(string)
		return members[id], nil
	}
	return true, nil
}

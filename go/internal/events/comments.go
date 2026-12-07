package events

import "slices"

const MaxCommentLength = 2000

type Comment struct {
	ID   string
	User string
	Date string
	Text string
}

// IsComment is true for a comment or a removeComment event.
func (event Event) IsComment() bool {
	if len(event.Actions) == 0 {
		return false
	}
	action := event.Actions[0].Action
	return action == "comment" || action == "removeComment"
}

// Comments lists the comments of each target, oldest first, without the removed ones.
func Comments(source []Event) map[string][]Comment {
	comments := map[string][]Comment{}
	for _, event := range source {
		if event.Type != "userAction" || len(event.TargetIDs) != 1 || len(event.Actions) != 1 {
			continue
		}
		target, action := event.TargetIDs[0], event.Actions[0]
		switch action.Action {
		case "comment":
			comment := Comment{ID: event.ID, User: event.User, Text: action.Value}
			if event.Date != nil {
				comment.Date = *event.Date
			}
			comments[target] = append(comments[target], comment)
		case "removeComment":
			comments[target] = slices.DeleteFunc(comments[target], func(comment Comment) bool {
				return comment.ID == action.Value
			})
		}
	}
	return comments
}

package events

const HeaderType = "home-gallery/events@1.0"

type Action struct {
	Action     string      `json:"action"`
	Value      string      `json:"value"`
	Collection *Collection `json:"-"`
}

type Event struct {
	Type      string   `json:"type"`
	ID        string   `json:"id"`
	Date      *string  `json:"date,omitempty"`
	TargetIDs []string `json:"targetIds"`
	Actions   []Action `json:"actions"`
	dateSet   bool
	raw       *jsonValue
	original  eventSnapshot
}

type Taggable struct {
	ID              string    `json:"id"`
	Updated         *string   `json:"updated,omitempty"`
	Tags            *[]string `json:"tags,omitempty"`
	AppliedEventIDs *[]string `json:"appliedEventIds,omitempty"`
	updatedSet      bool
	tagsSet         bool
	appliedSet      bool
}

type Database struct {
	Type           string  `json:"type"`
	Created        string  `json:"created"`
	Data           []Event `json:"data"`
	header         *jsonValue
	originalHeader Header
}

func IsEventTypeCompatible(value string) bool {
	return len(value) >= len("home-gallery/events@1.") &&
		value[:len("home-gallery/events@1.")] == "home-gallery/events@1."
}

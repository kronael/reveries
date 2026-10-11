package events

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type Collection struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	EntryIDs []string `json:"entryIds"`
}

func (collection Collection) Validate() error {
	if !validCollectionID(collection.ID) {
		return fmt.Errorf("%w: invalid collection id", ErrInvalidEvent)
	}
	if strings.TrimSpace(collection.Name) == "" || len(collection.Name) > 256 {
		return fmt.Errorf("%w: invalid collection name", ErrInvalidEvent)
	}
	if collection.Kind != "album" && collection.Kind != "slideshow" {
		return fmt.Errorf("%w: kind must be album or slideshow", ErrInvalidEvent)
	}
	if collection.EntryIDs == nil || len(collection.EntryIDs) > 10000 {
		return fmt.Errorf("%w: entryIds must be a bounded array", ErrInvalidEvent)
	}
	seen := make(map[string]bool, len(collection.EntryIDs))
	for _, id := range collection.EntryIDs {
		if len(id) != 40 || strings.Trim(id, "0123456789abcdef") != "" || seen[id] {
			return fmt.Errorf("%w: invalid or duplicate entry id", ErrInvalidEvent)
		}
		seen[id] = true
	}
	return nil
}

func validCollectionID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, char := range id {
		valid := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || char == '-' || char == '_'
		if !valid {
			return false
		}
	}
	return true
}

func (action *Action) UnmarshalJSON(data []byte) error {
	var wire struct {
		Action string          `json:"action"`
		Value  json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*action = Action{Action: wire.Action}
	if wire.Action != "putCollection" {
		return json.Unmarshal(wire.Value, &action.Value)
	}
	var collection Collection
	decoder := json.NewDecoder(bytes.NewReader(wire.Value))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&collection); err != nil {
		return err
	}
	action.Collection = &collection
	return nil
}

func (action Action) MarshalJSON() ([]byte, error) {
	if action.Action == "putCollection" {
		return marshalJSON(struct {
			Action string      `json:"action"`
			Value  *Collection `json:"value"`
		}{action.Action, action.Collection})
	}
	return marshalJSON(struct {
		Action string `json:"action"`
		Value  string `json:"value"`
	}{action.Action, action.Value})
}

func isCollectionEvent(event Event) bool {
	for _, action := range event.Actions {
		if action.Action == "putCollection" || action.Action == "deleteCollection" {
			return true
		}
	}
	return false
}

func validateCollectionAction(event Event, action Action) error {
	if len(event.Actions) != 1 || len(event.TargetIDs) != 1 {
		return fmt.Errorf("%w: collection mutation needs one action and target", ErrInvalidEvent)
	}
	if action.Action == "deleteCollection" {
		if !validCollectionID(action.Value) || event.TargetIDs[0] != action.Value {
			return fmt.Errorf("%w: collection target differs from id", ErrInvalidEvent)
		}
		return nil
	}
	if action.Collection == nil || action.Value != "" {
		return fmt.Errorf("%w: collection value must be an object", ErrInvalidEvent)
	}
	if err := action.Collection.Validate(); err != nil {
		return err
	}
	if event.TargetIDs[0] != action.Collection.ID {
		return fmt.Errorf("%w: collection target differs from id", ErrInvalidEvent)
	}
	return nil
}

func ProjectCollections(source []Event) ([]Collection, error) {
	collections := make([]Collection, 0)
	seen := make(map[string]Event)
	for _, event := range source {
		if !isCollectionEvent(event) {
			continue
		}
		if err := Validate(event); err != nil {
			return nil, fmt.Errorf("project collection event %q: %w", event.ID, err)
		}
		if stored, found := seen[event.ID]; found {
			if !sameEvent(stored, event) {
				return nil, fmt.Errorf("%w: %q", ErrEventIDConflict, event.ID)
			}
			continue
		}
		seen[event.ID] = event
		action := event.Actions[0]
		index := slices.IndexFunc(collections, func(collection Collection) bool {
			return collection.ID == event.TargetIDs[0]
		})
		if action.Action == "deleteCollection" {
			if index >= 0 {
				collections = slices.Delete(collections, index, index+1)
			}
			continue
		}
		collection := *action.Collection
		collection.EntryIDs = cloneStrings(collection.EntryIDs)
		if index < 0 {
			collections = append(collections, collection)
		} else {
			collections[index] = collection
		}
	}
	return collections, nil
}

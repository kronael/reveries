package events

import (
	"bytes"
	"encoding/json"
	"reflect"
)

type eventSnapshot struct {
	Type      string
	ID        string
	Date      *string
	TargetIDs []string
	Actions   []Action
	User      string
}

func (event *Event) UnmarshalJSON(data []byte) error {
	value, err := decodeJSJSON(data)
	if err != nil {
		return err
	}
	*event = Event{raw: value}
	if value.kind != jsonObject {
		event.original = snapshotEvent(*event)
		return nil
	}
	decodeValueProperty(value, "type", &event.Type)
	decodeValueProperty(value, "id", &event.ID)
	decodeValueProperty(value, "targetIds", &event.TargetIDs)
	decodeValueProperty(value, "actions", &event.Actions)
	decodeValueProperty(value, "user", &event.User)
	_, event.dateSet = value.property("date")
	decodeValueProperty(value, "date", &event.Date)
	event.original = snapshotEvent(*event)
	return nil
}

func (event Event) MarshalJSON() ([]byte, error) {
	if event.raw != nil {
		value := event.raw.clone()
		current := snapshotEvent(event)
		if value.kind != jsonObject && !reflect.DeepEqual(current, event.original) {
			value = &jsonValue{kind: jsonObject}
		}
		if value.kind == jsonObject {
			if current.Type != event.original.Type {
				if err := setJSONProperty(value, "type", current.Type); err != nil {
					return nil, err
				}
			}
			if current.ID != event.original.ID {
				if err := setJSONProperty(value, "id", current.ID); err != nil {
					return nil, err
				}
			}
			if !reflect.DeepEqual(current.Date, event.original.Date) {
				if err := setJSONProperty(value, "date", current.Date); err != nil {
					return nil, err
				}
			}
			if !reflect.DeepEqual(current.TargetIDs, event.original.TargetIDs) {
				if err := setJSONProperty(value, "targetIds", current.TargetIDs); err != nil {
					return nil, err
				}
			}
			if !reflect.DeepEqual(current.Actions, event.original.Actions) {
				if err := setJSONProperty(value, "actions", current.Actions); err != nil {
					return nil, err
				}
			}
			if current.User != event.original.User {
				if err := setJSONProperty(value, "user", current.User); err != nil {
					return nil, err
				}
			}
		}
		return value.marshal(), nil
	}
	type wireEvent struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Date      json.RawMessage `json:"date,omitempty"`
		TargetIDs []string        `json:"targetIds"`
		Actions   []Action        `json:"actions"`
		User      string          `json:"user,omitempty"`
	}
	date, err := optionalJSON(event.Date, event.dateSet)
	if err != nil {
		return nil, err
	}
	return marshalJSON(wireEvent{
		Type: event.Type, ID: event.ID, Date: date,
		TargetIDs: event.TargetIDs, Actions: event.Actions, User: event.User,
	})
}

func (database Database) MarshalJSON() ([]byte, error) {
	type wireDatabase struct {
		Type    string  `json:"type"`
		Created string  `json:"created"`
		Data    []Event `json:"data"`
	}
	if database.header == nil {
		return marshalJSON(wireDatabase{
			Type: database.Type, Created: database.Created, Data: database.Data,
		})
	}
	header := database.header.clone()
	if database.Type != database.originalHeader.Type {
		if err := setJSONProperty(header, "type", database.Type); err != nil {
			return nil, err
		}
	}
	if database.Created != database.originalHeader.Created {
		if err := setJSONProperty(header, "created", database.Created); err != nil {
			return nil, err
		}
	}
	data, err := jsonValueOf(database.Data)
	if err != nil {
		return nil, err
	}
	header.set("data", data)
	return header.marshal(), nil
}

func (entry *Taggable) UnmarshalJSON(data []byte) error {
	type plainTaggable Taggable
	var value plainTaggable
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*entry = Taggable(value)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, entry.updatedSet = fields["updated"]
	_, entry.tagsSet = fields["tags"]
	_, entry.appliedSet = fields["appliedEventIds"]
	return nil
}

func (entry Taggable) MarshalJSON() ([]byte, error) {
	type wireTaggable struct {
		ID              string          `json:"id"`
		Updated         json.RawMessage `json:"updated,omitempty"`
		Tags            json.RawMessage `json:"tags,omitempty"`
		AppliedEventIDs json.RawMessage `json:"appliedEventIds,omitempty"`
	}
	updated, err := optionalJSON(entry.Updated, entry.updatedSet)
	if err != nil {
		return nil, err
	}
	tags, err := optionalJSON(entry.Tags, entry.tagsSet)
	if err != nil {
		return nil, err
	}
	applied, err := optionalJSON(entry.AppliedEventIDs, entry.appliedSet)
	if err != nil {
		return nil, err
	}
	return marshalJSON(wireTaggable{
		ID: entry.ID, Updated: updated, Tags: tags, AppliedEventIDs: applied,
	})
}

func optionalJSON[T any](value *T, present bool) (json.RawMessage, error) {
	if value == nil {
		if present {
			return json.RawMessage("null"), nil
		}
		return nil, nil
	}
	data, err := marshalJSON(*value)
	return json.RawMessage(data), err
}

func snapshotEvent(event Event) eventSnapshot {
	result := eventSnapshot{
		Type: event.Type, ID: event.ID, TargetIDs: cloneStrings(event.TargetIDs),
		Actions: cloneActions(event.Actions), User: event.User,
	}
	if event.Date != nil {
		date := *event.Date
		result.Date = &date
	}
	return result
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	return append(make([]string, 0, len(values)), values...)
}

func cloneActions(values []Action) []Action {
	if values == nil {
		return nil
	}
	return append(make([]Action, 0, len(values)), values...)
}

func decodeValueProperty(value *jsonValue, name string, target any) {
	child, ok := value.property(name)
	if !ok {
		return
	}
	_ = json.Unmarshal(child.marshal(), target)
}

func setJSONProperty(value *jsonValue, name string, field any) error {
	child, err := jsonValueOf(field)
	if err != nil {
		return err
	}
	value.set(name, child)
	return nil
}

func (event Event) idValue() *jsonValue {
	if event.raw != nil {
		if event.raw.kind != jsonObject {
			return nil
		}
		if event.ID == event.original.ID {
			value, _ := event.raw.property("id")
			return value
		}
	}
	value, _ := jsonValueOf(event.ID)
	return value
}

func (event Event) isNull() bool {
	return event.raw != nil && event.raw.kind == jsonNull
}

func (event Event) dateValue() *jsonValue {
	if event.raw != nil {
		if event.raw.kind != jsonObject {
			return nil
		}
		if reflect.DeepEqual(event.Date, event.original.Date) {
			value, _ := event.raw.property("date")
			return value
		}
	}
	if event.Date == nil && !event.dateSet {
		return nil
	}
	value, _ := jsonValueOf(event.Date)
	return value
}

func marshalJSON(value any) ([]byte, error) {
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(data.Bytes(), []byte{'\n'}), nil
}

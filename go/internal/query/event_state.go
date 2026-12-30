package query

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/events"
)

// ProjectEvents returns an immutable entry generation with all events applied.
func ProjectEvents(entries []*Entry, source []events.Event) ([]*Entry, error) {
	targetIDs := make(map[string]bool)
	for _, event := range source {
		for _, id := range event.TargetIDs {
			targetIDs[id] = true
		}
	}
	var indexes []int
	var taggables []*events.Taggable
	var before [][]byte
	for index, entry := range entries {
		id, _ := entry.Fields["id"].(string)
		if !targetIDs[id] {
			continue
		}
		var taggable events.Taggable
		if err := json.Unmarshal(entry.text, &taggable); err != nil {
			return nil, fmt.Errorf("decode event fields for entry %d: %w", index, err)
		}
		data, err := json.Marshal(taggable)
		if err != nil {
			return nil, fmt.Errorf("encode event fields for entry %d: %w", index, err)
		}
		indexes = append(indexes, index)
		taggables = append(taggables, &taggable)
		before = append(before, data)
	}

	changed := events.Apply(taggables, source)
	changedSet := make(map[*events.Taggable]bool, len(changed))
	for _, entry := range changed {
		changedSet[entry] = true
	}
	projected := append([]*Entry(nil), entries...)
	for position, taggable := range taggables {
		index := indexes[position]
		data, err := json.Marshal(taggable)
		if err != nil {
			return nil, fmt.Errorf("encode projected entry %d: %w", index, err)
		}
		if bytes.Equal(data, before[position]) {
			continue
		}
		text, err := mergeEventFields(entries[index].text, data)
		if err != nil {
			return nil, fmt.Errorf("project entry %d: %w", index, err)
		}
		var changes map[string]any
		if err := json.Unmarshal(data, &changes); err != nil {
			return nil, fmt.Errorf("decode projected entry %d: %w", index, err)
		}
		fields := maps.Clone(entries[index].Fields)
		maps.Copy(fields, changes)
		projected[index] = &Entry{Fields: fields, text: text, vectors: entries[index].vectors}
		if !changedSet[taggable] {
			continue
		}
		serialized, err := common.Serialize(
			projected[index].Fields, []string{"hash", "appliedEventIds"},
		)
		if err != nil {
			return nil, fmt.Errorf("hash projected entry %d: %w", index, err)
		}
		hash := common.CreateHash(serialized)
		data, err = json.Marshal(map[string]string{"hash": hash})
		if err != nil {
			return nil, err
		}
		projected[index].text, err = mergeEventFields(text, data)
		if err != nil {
			return nil, err
		}
		projected[index].Fields["hash"] = hash
	}
	return projected, nil
}

// WithFiles is the entry with other files, in its fields and its raw bytes.
func (entry *Entry) WithFiles(files []any) (*Entry, error) {
	data, err := json.Marshal(map[string]any{"files": files})
	if err != nil {
		return nil, err
	}
	text, err := mergeEventFields(entry.text, data)
	if err != nil {
		return nil, err
	}
	fields := maps.Clone(entry.Fields)
	fields["files"] = files
	return &Entry{Fields: fields, text: text, vectors: entry.vectors}, nil
}

// RawWith is the raw entry with the fields of set and without those of drop.
func (entry *Entry) RawWith(set map[string]any, drop ...string) (json.RawMessage, error) {
	raw := entry.Raw()
	if len(set) > 0 {
		data, err := json.Marshal(set)
		if err != nil {
			return nil, err
		}
		if raw, err = mergeEventFields(raw, data); err != nil {
			return nil, err
		}
	}
	if len(drop) == 0 {
		return raw, nil
	}
	object, err := decodeOrderedObject(raw)
	if err != nil {
		return nil, err
	}
	object.Properties = slices.DeleteFunc(object.Properties, func(property common.Property) bool {
		return slices.Contains(drop, property.Name)
	})
	return json.Marshal(object)
}

func mergeEventFields(raw json.RawMessage, projected []byte) (json.RawMessage, error) {
	object, err := decodeOrderedObject(raw)
	if err != nil {
		return nil, err
	}
	fields, err := decodeOrderedObject(projected)
	if err != nil {
		return nil, err
	}
	values := make(map[string]any, len(fields.Properties))
	for _, property := range fields.Properties {
		values[property.Name] = property.Value
	}
	seen := make(map[string]bool, len(values))
	for index, property := range object.Properties {
		value, found := values[property.Name]
		if !found {
			continue
		}
		object.Properties[index].Value = value
		seen[property.Name] = true
	}
	for _, property := range fields.Properties {
		if seen[property.Name] {
			continue
		}
		object.Properties = append(object.Properties, property)
	}
	data, err := json.Marshal(object)
	return json.RawMessage(data), err
}

func decodeOrderedObject(raw []byte) (*common.JSObject, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, errors.New("entry is not an object")
	}
	object := &common.JSObject{}
	for decoder.More() {
		nameToken, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := nameToken.(string)
		if !ok {
			return nil, errors.New("entry property name is not a string")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		object.Properties = append(object.Properties, common.Property{
			Name: name, Value: value,
		})
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, errors.New("entry object is not complete")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("entry has trailing JSON")
		}
		return nil, err
	}
	return object, nil
}

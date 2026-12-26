package query

import (
	"encoding/json"
	"errors"

	"github.com/kronael/reveries/go/internal/common"
)

// Entry is one database entry: the bytes it was stored as, which a response
// sends unchanged, and the decoded fields queries read.
type Entry struct {
	PersonMerges []string       `json:"-"`
	FaceGroups   map[string]int `json:"-"` // face group seed, then the face of this photo in it
	Raw          json.RawMessage
	Fields       map[string]any
	metadata     *entryMetadata
}

// DecodeEntry decodes raw entry bytes. semanticEmbedding.data and each face
// descriptor are decoded to []float64 when every element is a number, which
// keeps a 768 dimension embedding at 6KB instead of the 18KB a []any takes.
func DecodeEntry(raw json.RawMessage) (*Entry, error) {
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("entry is not an object")
	}
	if embedding, ok := fields["semanticEmbedding"].(map[string]any); ok {
		embedding["data"] = floatsOf(embedding["data"])
	}
	faces, _ := fields["faces"].([]any)
	for _, value := range faces {
		if face, _ := value.(map[string]any); face["descriptor"] != nil {
			face["descriptor"] = floatsOf(face["descriptor"])
		}
	}
	return &Entry{Raw: raw, Fields: fields}, nil
}

func floatsOf(value any) any {
	items, ok := value.([]any)
	if !ok {
		return value
	}
	floats := make([]float64, len(items))
	for index, item := range items {
		number, ok := item.(float64)
		if !ok {
			return value
		}
		floats[index] = number
	}
	return floats
}

func (entry *Entry) field(key string) any {
	value, exists := entry.Fields[key]
	if !exists {
		return common.Undefined{}
	}
	return value
}

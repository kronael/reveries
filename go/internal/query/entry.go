package query

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/kronael/reveries/go/internal/common"
)

// Entry is one database entry: the bytes it was stored as, which a response
// sends unchanged, and the decoded fields queries read.
type Entry struct {
	PersonMerges []string       `json:"-"`
	FaceGroups   map[string]int `json:"-"` // face group seed, then the face of this photo in it
	Fields       map[string]any
	text         json.RawMessage // the stored bytes, with a mark for each of vectors
	vectors      [][]float64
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
	entry := &Entry{Fields: fields, text: raw}
	if embedding, ok := fields["semanticEmbedding"].(map[string]any); ok {
		embedding["data"] = floatsOf(embedding["data"])
		entry.cut(embedding["data"])
	}
	faces, _ := fields["faces"].([]any)
	for _, value := range faces {
		if face, _ := value.(map[string]any); face["descriptor"] != nil {
			face["descriptor"] = floatsOf(face["descriptor"])
			entry.cut(face["descriptor"])
		}
	}
	return entry, nil
}

// cut puts a mark in place of the text of a vector, which is most of the bytes
// of an analysed photo. A vector written with other digits than Go writes stays
// as text.
func (entry *Entry) cut(value any) {
	vector, _ := value.([]float64)
	if len(vector) == 0 {
		return
	}
	written := vectorText(vector)
	before, after, found := bytes.Cut(entry.text, written)
	if !found {
		return
	}
	entry.text = slices.Concat(before, vectorMark(len(entry.vectors)), after)
	entry.vectors = append(entry.vectors, vector)
}

// Raw is the bytes the entry was stored as.
func (entry *Entry) Raw() json.RawMessage {
	raw := entry.text
	for index, vector := range entry.vectors {
		raw = bytes.Replace(raw, vectorMark(index), vectorText(vector), 1)
	}
	return raw
}

func vectorMark(index int) []byte { return fmt.Appendf(nil, `"\u0000%d"`, index) }

func vectorText(vector []float64) []byte {
	// Numbers read from JSON are finite, which is all Marshal asks of them.
	text, _ := json.Marshal(vector)
	return text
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

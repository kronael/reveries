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
	vectors      []storedVector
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
		entry.cut("data", embedding["data"])
	}
	faces, _ := fields["faces"].([]any)
	for _, value := range slices.Concat(faces, PluginFaces(fields)) {
		if face, _ := value.(map[string]any); face["descriptor"] != nil {
			face["descriptor"] = floatsOf(face["descriptor"])
			entry.cut("descriptor", face["descriptor"])
		}
	}
	return entry, nil
}

// PluginFaces are the faces as the vision service found them. The database
// keeps them beside the faces of the entry, each with its descriptor.
func PluginFaces(fields map[string]any) []any {
	plugin, _ := fields["plugin"].(map[string]any)
	vision, _ := plugin["inferenceVision"].(map[string]any)
	found, _ := vision["faces"].(map[string]any)
	faces, _ := found["data"].([]any)
	return faces
}

// storedVector is a vector and the name of its property.
type storedVector struct {
	name string
	data []float64
}

// cut puts a mark in place of the text of a vector, which is most of the bytes
// of an analysed photo. A vector written with other digits than Go writes stays
// as text, and so does one in an entry that may hold a mark of its own.
func (entry *Entry) cut(name string, value any) {
	data, _ := value.([]float64)
	if len(data) == 0 || len(entry.vectors) == 0 && bytes.Contains(entry.text, []byte(`"\u0000`)) {
		return
	}
	vector := storedVector{name: name, data: data}
	before, after, found := bytes.Cut(entry.text, vector.text())
	if !found {
		return
	}
	entry.text = slices.Concat(before, vector.mark(len(entry.vectors)), after)
	entry.vectors = append(entry.vectors, vector)
}

// Raw is the bytes the entry was stored as.
func (entry *Entry) Raw() json.RawMessage {
	raw := entry.text
	for index, vector := range entry.vectors {
		raw = bytes.Replace(raw, vector.mark(index), vector.text(), 1)
	}
	return raw
}

// text and mark start with the name, because no string in the entry can hold
// its bare quotes.
func (vector storedVector) text() []byte {
	// Numbers read from JSON are finite, which is all Marshal asks of them.
	data, _ := json.Marshal(vector.data)
	return fmt.Appendf(nil, `"%s":%s`, vector.name, data)
}

func (vector storedVector) mark(index int) []byte {
	return fmt.Appendf(nil, `"%s":"\u0000%d"`, vector.name, index)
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

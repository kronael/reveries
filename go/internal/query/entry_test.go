package query

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDecodeEntryKeepsTheStoredBytes(t *testing.T) {
	raw := json.RawMessage(`{"width": 1,   "id":"x"}`)
	entry, err := DecodeEntry(raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(entry.Raw()) != string(raw) {
		t.Errorf("raw = %s", entry.Raw())
	}
	if entry.Fields["width"] != float64(1) {
		t.Errorf("width = %v", entry.Fields["width"])
	}
}

func TestDecodeEntryHoldsAVectorOnlyAsNumbers(t *testing.T) {
	for name, test := range map[string]struct {
		raw     string
		vectors int
	}{
		"faces before the embedding":  {`{"faces":[{"descriptor":[0.1234,-2]},{"x":1,"descriptor":[0.1234,-2]}],"semanticEmbedding":{"data":[0.0123,1e-7],"dimensions":2},"id":"x"}`, 3},
		"embedding before the faces":  {`{"semanticEmbedding":{"data":[0.5]},"faces":[{"descriptor":[0.25]}]}`, 2},
		"faces of the vision service": {`{"plugin":{"inferenceVision":{"faces":{"data":[{"descriptor":[0.12344,-2]}]}}},"faces":[{"descriptor":[0.1234,-2]}]}`, 2},
		"their text in a description": {`{"description":"[0.5] \"data\":[0.5]","semanticEmbedding":{"data":[0.5]}}`, 1},
		"a mark in a description":     {`{"description":"\u00000","semanticEmbedding":{"data":[0.5]}}`, 0},
		"a mark in a plugin field":    {`{"plugin":{"data" : "\u00000"},"semanticEmbedding":{"data":[0.5]}}`, 0},
		"other digits":                {`{"semanticEmbedding":{"data":[0.50, 1]}}`, 0},
		"no numbers":                  {`{"semanticEmbedding":{"data":[]},"faces":[{"descriptor":[]}]}`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			entry, err := DecodeEntry(json.RawMessage(test.raw))
			if err != nil {
				t.Fatal(err)
			}
			if string(entry.Raw()) != test.raw {
				t.Errorf("raw = %s, want %s", entry.Raw(), test.raw)
			}
			if !json.Valid(entry.text) {
				t.Errorf("text = %s, not JSON", entry.text)
			}
			if len(entry.vectors) != test.vectors {
				t.Errorf("%d vectors left the text %s, want %d", len(entry.vectors), entry.text, test.vectors)
			}
		})
	}
}

func TestDecodeEntryReadsTheEmbeddingAsFloats(t *testing.T) {
	entry, err := DecodeEntry(json.RawMessage(
		`{"semanticEmbedding":{"model":"siglip","data":[0.5,-1,2]}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	embedding := entry.Fields["semanticEmbedding"].(map[string]any)
	if !reflect.DeepEqual(embedding["data"], []float64{0.5, -1, 2}) {
		t.Errorf("data = %#v", embedding["data"])
	}

	mixed, err := DecodeEntry(json.RawMessage(
		`{"semanticEmbedding":{"data":[0.5,"x"]}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mixed.Fields["semanticEmbedding"].(map[string]any)["data"].([]any); !ok {
		t.Error("a mixed list was converted")
	}
}

func TestDecodeEntryRejectsWhatIsNotAnObject(t *testing.T) {
	for _, raw := range []string{`null`, `[1]`, `"x"`, `{`} {
		if _, err := DecodeEntry(json.RawMessage(raw)); err == nil {
			t.Errorf("%s: no error", raw)
		}
	}
}

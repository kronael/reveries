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
	if string(entry.Raw) != string(raw) {
		t.Errorf("raw = %s", entry.Raw)
	}
	if entry.Fields["width"] != float64(1) {
		t.Errorf("width = %v", entry.Fields["width"])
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

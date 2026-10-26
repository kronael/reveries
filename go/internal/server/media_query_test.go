package server

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

func TestCompareFaces(t *testing.T) {
	for _, test := range []struct {
		name        string
		leftModel   string
		rightModel  string
		left, right []float64
		want        float64
	}{
		{"identical", "face-api", "face-api", []float64{1, 2}, []float64{1, 2}, 0},
		{"euclidean", "face-api", "face-api", []float64{1, -1}, []float64{4, 3}, 5},
		{"fraction", "face-api", "face-api", []float64{0.25}, []float64{1.5}, 1.25},
		{
			"root", "face-api", "face-api",
			[]float64{0, 0}, []float64{1, 1}, 1.4142135623730951,
		},
		{"empty", "face-api", "face-api", nil, nil, 0},
		{
			"model", "face-api", "opencv/face_recognition_sface",
			[]float64{0}, []float64{0}, math.Inf(1),
		},
		{
			"revision", "face-api@r1", "face-api@r2",
			[]float64{0}, []float64{0}, math.Inf(1),
		},
		{
			"missing revision", "face-api@r1", "face-api",
			[]float64{0}, []float64{0}, math.Inf(1),
		},
		{
			"shorter", "face-api", "face-api",
			[]float64{0}, []float64{0, 0}, math.Inf(1),
		},
		{
			"longer", "face-api", "face-api",
			[]float64{0, 0}, []float64{0}, math.Inf(1),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			left := query.Face{
				Model: test.leftModel, Vector: query.Vector{Data: test.left},
			}
			right := query.Face{
				Model: test.rightModel, Vector: query.Vector{Data: test.right},
			}
			if got := CompareFaces(left, right); got != test.want {
				t.Errorf("distance = %g, want %g", got, test.want)
			}
		})
	}
}

func TestMediaSeedsCannotDependOnUserFilterSeeds(t *testing.T) {
	for _, text := range []string{"similar:aaaaaaaaaaaa", "face:aaaaaaaaaaaa.0"} {
		_, err := NewQueryExecutor(QuerySettings{PublicFilter: &text}, silent)
		if err == nil || !strings.Contains(ErrorChain(err), "user filter") {
			t.Fatalf("filter %q = %v", text, err)
		}
	}
}

func TestSemanticPreparedEntriesPreserveValidationAndRevision(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"plain":    vectorAnswer("v1", 1, 0),
		"revision": {200, `{"model":"siglip","version":"v1","revision":"r1","data":[1,0]}`},
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	for _, fields := range []string{
		stored("v1", 2, "[1,0]"), stored("v1", 2, "[0,0]"),
		stored("v2", 2, "[1,0]"), stored("v1", 3, "[1,0]"),
		stored("v1", 2, `[1,"bad"]`),
		strings.Replace(stored("v1", 2, "[1,0]"), `"schema":1`, `"schema":2`, 1),
		strings.Replace(stored("v1", 2, "[1,0]"), `"version":"v1"`, `"version":"v1","revision":"r1"`, 1),
	} {
		entry := embeddedEntry(t, "one", fields)
		for _, term := range []string{"plain", "revision"} {
			original, originalErr := run(executor, []*query.Entry{entry}, "semantic:"+term)
			prepared, preparedErr := run(executor, []*query.Entry{query.PrepareEntry(entry)}, "semantic:"+term)
			if !reflect.DeepEqual(original, prepared) || ErrorChain(originalErr) != ErrorChain(preparedErr) {
				t.Fatalf("%s/%s differs: %v %v vs %v %v", fields, term, original, originalErr, prepared, preparedErr)
			}
			if strings.Contains(fields, `"revision":"r1"`) && term == "plain" && (originalErr == nil || !strings.Contains(ErrorChain(originalErr), "revision")) {
				t.Fatal("missing query revision accepted")
			}
		}
	}
}

func TestSimilarPreparedAndUnpreparedEntriesAgree(t *testing.T) {
	executor, err := NewQueryExecutor(QuerySettings{}, silent)
	if err != nil {
		t.Fatal(err)
	}
	var entries []*query.Entry
	for _, raw := range []string{
		`{"id":"aaaaaaaaaaaa","similarityHash":"//"}`,
		`{"id":"bbbbbbbbbbbb","similarityHash":"//"}`,
		`{"id":"cccccccccccc","similarityHash":"AA"}`,
		`{"id":"dddddddddddd","similarityHash":"__"}`,
		`{"id":"eeeeeeeeeeee","similarityHash":"A/"}`,
	} {
		entry, err := query.DecodeEntry(json.RawMessage(raw))
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	original, err := run(executor, entries, "similar:aaaaaaaaaaaa order by similar desc")
	if err != nil {
		t.Fatal(err)
	}
	for index, entry := range entries {
		entries[index] = query.PrepareEntry(entry)
	}
	prepared, err := run(executor, entries, "similar:aaaaaaaaaaaa order by similar desc")
	if err != nil || !reflect.DeepEqual(prepared, original) || len(prepared) != 3 {
		t.Fatalf("prepared = %v %v, original = %v", prepared, err, original)
	}
}

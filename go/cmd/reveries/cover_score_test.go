package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/kronael/reveries/go/internal/query"
)

// coverEmbedding stores a unit vector along the weights: +1 scores far above
// an unscored photo, -1 far below it.
func coverEmbedding(t *testing.T, direction float64) string {
	t.Helper()
	data := make([]float64, len(coverWeights)/4-1)
	for index := range data {
		data[index] = coverWeight(index)
	}
	vector, _ := query.ParseVector(data)
	for index := range data {
		data[index] *= direction / vector.Norm
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return mediaEmbedding("siglip", coverVersion, string(encoded), len(data))
}

func coverIDs(t *testing.T, entries ...string) []string {
	t.Helper()
	var page browsePage
	searchResponse(t, browseCoverGallery(t, entries...), "/api/suggest.json?browse=albums&section=2024", &page)
	ids := []string{}
	for _, cover := range page.Groups[0].Covers {
		ids = append(ids, cover.ID)
	}
	return ids
}

func coverEntry(day int, fields string) string {
	return fmt.Sprintf(`"date":"2024-06-%02d","tags":["cars"],"previews":["%d-image-preview-128.jpg"]%s`, day, day, fields)
}

func TestBrowseCoversLeadWithTheBetterOlderPhoto(t *testing.T) {
	ids := coverIDs(t,
		coverEntry(1, ","+coverEmbedding(t, 1)),
		coverEntry(2, ""),
		coverEntry(3, ","+coverEmbedding(t, -1)))
	want := []string{fmt.Sprintf("%040x", 1), fmt.Sprintf("%040x", 2), fmt.Sprintf("%040x", 3)}
	if !slices.Equal(ids, want) {
		t.Fatalf("covers = %v, want %v", ids, want)
	}
}

func TestBrowseCoversWithEqualScoresFallToTheNewest(t *testing.T) {
	good := "," + coverEmbedding(t, 1)
	ids := coverIDs(t, coverEntry(1, good), coverEntry(2, good))
	want := []string{fmt.Sprintf("%040x", 2), fmt.Sprintf("%040x", 1)}
	if !slices.Equal(ids, want) {
		t.Fatalf("covers = %v, want %v", ids, want)
	}
}

func TestBrowseCoversSkipANearIdenticalShot(t *testing.T) {
	good := "," + coverEmbedding(t, 1)
	ids := coverIDs(t,
		coverEntry(1, ""), coverEntry(2, ""), coverEntry(3, ""),
		coverEntry(4, good), coverEntry(5, good))
	want := []string{fmt.Sprintf("%040x", 5), fmt.Sprintf("%040x", 3),
		fmt.Sprintf("%040x", 2), fmt.Sprintf("%040x", 1)}
	if !slices.Equal(ids, want) {
		t.Fatalf("covers = %v, want %v", ids, want)
	}
}

func TestCoverScoreAppliesTheEmbeddedWeights(t *testing.T) {
	data := make([]float64, 768)
	for index := range data {
		data[index] = 1.0 / 32
	}
	vector, _ := query.ParseVector(data)
	score := coverScore(&query.Embedding{Model: "siglip", Version: coverVersion, Vector: vector})
	if len(coverWeights) != 4*769 || math.Abs(score - -0.03580564758431137) > 1e-9 {
		t.Fatalf("%d bytes, score = %v", len(coverWeights), score)
	}
}

func TestCoverScoreIsZeroWithoutAMatchingEmbedding(t *testing.T) {
	full, _ := query.ParseVector(slices.Repeat([]float64{1}, 768))
	short, _ := query.ParseVector([]float64{1, 0})
	for name, embedding := range map[string]*query.Embedding{
		"none":             nil,
		"other model":      {Model: "siglip", Version: "google/siglip-so400m-patch14-384@1", Vector: full},
		"other revision":   {Model: "siglip", Version: coverVersion, Revision: "2", Vector: full},
		"other dimensions": {Model: "siglip", Version: coverVersion, Vector: short},
	} {
		if score := coverScore(embedding); score != 0 {
			t.Errorf("%s: score = %v", name, score)
		}
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

// A face card holds after its face is no longer the seed, and after the
// face is gone: the list is the person's, or empty for the web to explain.
func TestAFaceCardFindsItsPersonFromAnyFace(t *testing.T) {
	var raw []json.RawMessage
	// Four photos of one person, the first the largest and so the seed.
	raw = append(raw, peoplePhotos(t, 1, 0.3, 0)...)
	raw = append(raw, peoplePhotos(t, 2, 0.1, 0.5, 1, 1.25)...)
	// Two faces: a stranger, then the same person far from the first face.
	raw = append(raw, crowdPhoto(t, 5, "2024-05-01", 9, 1.3))
	gallery := stateTestGallery(t, raw)
	person := []string{}
	for _, id := range []int{1, 2, 3, 4, 5} {
		person = append(person, fmt.Sprintf("%040x", id))
	}
	for _, seed := range []string{
		fmt.Sprintf("%040x.0", 1), // the seed
		fmt.Sprintf("%040x.0", 4), // a member too far from the seed to match it
		fmt.Sprintf("%040x.1", 5), // the second face of a photo
		fmt.Sprintf("%040x.7", 1), // gone: the photo's only known face answers
	} {
		got := searchIDs(t, gallery, "face:"+seed)
		slices.Sort(got)
		if !slices.Equal(got, person) {
			t.Errorf("face:%s opens %v, want the whole group", seed, got)
		}
	}
	// The stranger's face is in no group: it opens no other person of its photo.
	if got := searchIDs(t, gallery, fmt.Sprintf("face:%040x.0", 5)); !slices.Equal(got, person[4:]) {
		t.Errorf("the ungrouped face opens %v", got)
	}
	if got := searchIDs(t, gallery, fmt.Sprintf("face:%040x.0", 99)); len(got) != 0 {
		t.Errorf("a gone photo opens %v", got)
	}
}

func TestAnEntryTellsWhichFacesBelongToAPerson(t *testing.T) {
	var raw []json.RawMessage
	raw = append(raw, peoplePhotos(t, 1, 0.3, 0, 0.1, 0.2)...)
	raw = append(raw, crowdPhoto(t, 5, "2024-05-01", 9, 0.1)) // a stranger, then that person
	var entry struct {
		PersonFaces []int `json:"personFaces"`
	}
	searchResponse(t, stateTestGallery(t, raw), fmt.Sprintf("/api/entry/%040x", 5), &entry)
	if !slices.Equal(entry.PersonFaces, []int{1}) {
		t.Fatalf("faces of persons = %v, want the second", entry.PersonFaces)
	}
}

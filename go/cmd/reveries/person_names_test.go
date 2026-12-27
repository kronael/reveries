package main

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/kronael/reveries/go/internal/query"
)

// namedGroups builds one face group for each list of photo numbers. A photo
// shows one face for each group it is in, and tags[n] are the names on photo n.
func namedGroups(t *testing.T, members [][]int, tags map[int][]string) ([]*faceGroup, []*query.Entry) {
	t.Helper()
	faces := map[int]int{}
	for _, photos := range members {
		for _, photo := range photos {
			faces[photo]++
		}
	}
	byPhoto := map[int]*query.Entry{}
	var entries []*query.Entry
	for _, photo := range slices.Sorted(maps.Keys(faces)) {
		shown := make([]map[string]any, faces[photo])
		for index := range shown {
			shown[index] = peopleFace(peopleModel, 0, 0.1, 0.1)
		}
		entry := peopleEntry(t, photo, shown...)
		values := []any{}
		for _, name := range tags[photo] {
			values = append(values, "person/"+name)
		}
		entry.Fields["tags"] = values
		byPhoto[photo], entries = entry, append(entries, entry)
	}
	var groups []*faceGroup
	for _, photos := range members {
		group := &faceGroup{members: map[*query.Entry]int{}}
		for _, photo := range photos {
			group.members[byPhoto[photo]] = 0
		}
		groups = append(groups, group)
	}
	return groups, entries
}

func tagPhotos(name string, photos ...int) map[int][]string {
	tags := map[int][]string{}
	for _, photo := range photos {
		tags[photo] = []string{name}
	}
	return tags
}

func TestAPersonNameGoesOnlyToThePersonItMeans(t *testing.T) {
	girl := []int{1, 2, 3, 4, 5, 6}
	mother := []int{1, 2, 3, 7, 8, 9, 10, 11}
	for _, test := range []struct {
		name    string
		members [][]int
		tags    map[int][]string
		want    []string
	}{
		{"given on a person's page", [][]int{girl, mother, {6, 12, 13}},
			tagPhotos("Ada", girl...), []string{"Ada", "", ""}},
		{"given to the larger of two who share photos", [][]int{girl, mother},
			tagPhotos("Mia", mother...), []string{"", "Mia"}},
		{"given to a person who is always with another", [][]int{{1, 2, 3}, mother},
			tagPhotos("Bea", 1, 2, 3), []string{"Bea", ""}},
		{"a second name for that person", [][]int{{1, 2, 3}, mother},
			map[int][]string{1: {"Mia", "Bea"}, 2: {"Mia", "Bea"}, 3: {"Mia", "Bea"},
				7: {"Mia"}, 8: {"Mia"}, 9: {"Mia"}, 10: {"Mia"}, 11: {"Mia"}},
			[]string{"Bea", "Mia"}},
		{"two persons always together", [][]int{{1, 2, 3}, {1, 2, 3}},
			tagPhotos("Ada", 1, 2, 3), []string{"", ""}},
		{"a split person with half of the second tagged", [][]int{girl, {20, 21, 22, 23}},
			tagPhotos("Ada", 1, 2, 3, 4, 5, 6, 20, 21), []string{"Ada", "Ada"}},
		{"one chance photo of a second group", [][]int{girl, {20, 21, 22, 23}},
			tagPhotos("Ada", 1, 2, 3, 4, 5, 6, 20), []string{"Ada", ""}},
		{"one tagged photo with one face", [][]int{mother},
			tagPhotos("Mia", 7), []string{"Mia"}},
		{"one tagged photo with five faces", [][]int{
			{1, 11, 12}, {1, 21, 22}, {1, 31, 32}, {1, 41, 42}, {1, 51, 52, 53, 54, 55, 56}},
			tagPhotos("Ada", 1), []string{"", "", "", "", ""}},
		{"two tagged photos with the same two faces", [][]int{girl, mother},
			tagPhotos("Ada", 1, 2), []string{"", ""}},
		{"a few photos of one among others", [][]int{mother, {1, 30, 31, 32, 33}, {2, 40, 41, 42, 43}},
			tagPhotos("Mia", 1, 2, 3), []string{"Mia", "", ""}},
		{"a new photo of a named person", [][]int{{1, 2, 3, 4}},
			tagPhotos("Ada", 1, 2, 3), []string{"Ada"}},
		{"tags removed from most photos", [][]int{mother},
			tagPhotos("Mia", 7, 8), []string{"Mia"}},
		{"no tags left", [][]int{mother}, nil, []string{""}},
	} {
		t.Run(test.name, func(t *testing.T) {
			groups, entries := namedGroups(t, test.members, test.tags)
			for range 10 {
				if got := personNames(groups, entries); !reflect.DeepEqual(got, test.want) {
					t.Fatalf("names = %q, want %q", got, test.want)
				}
			}
		})
	}
}

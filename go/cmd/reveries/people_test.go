package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/query"
)

const peopleModel = "opencv/face_recognition_sface@test"

func TestFaceSquare(t *testing.T) {
	for _, test := range []struct {
		name                      string
		x, y, w, h, width, height float64
		want                      image.Rectangle
	}{
		{"center", 0.4, 0.4, 0.2, 0.2, 1000, 1000, image.Rect(350, 350, 650, 650)},
		{"corner", 0, 0, 0.2, 0.2, 1000, 1000, image.Rect(0, 0, 300, 300)},
		{"portrait", 0.25, 0.25, 0.5, 0.5, 600, 1000, image.Rect(0, 200, 600, 800)},
		{"bottom right", 0.8, 0.8, 0.2, 0.2, 1000, 1000, image.Rect(700, 700, 1000, 1000)},
		{"whole image", 0, 0, 1, 1, 1000, 1000, image.Rect(0, 0, 1000, 1000)},
	} {
		t.Run(test.name, func(t *testing.T) {
			face := query.Face{X: test.x, Y: test.y, Width: test.w, Height: test.h}
			if got := faceSquare(face, test.width, test.height); got != test.want {
				t.Fatalf("square = %v, want %v", got, test.want)
			}
		})
	}
}

func TestPersonNamesCountMembersAndResolveSpelling(t *testing.T) {
	for _, test := range []struct {
		name string
		tags [][]string
		want string
	}{
		{"no names", nil, ""},
		{"empty and owned", [][]string{
			{"person/", "person/  ", "@alice/person/Anna"},
		}, ""},
		{"one member", [][]string{{"PERSON/Anna"}}, "Anna"},
		{"folded votes", [][]string{
			{"person/anna"}, {"person/Anna"}, {"person/Bob"},
		}, "Anna"},
		{"spelling majority", [][]string{
			{"person/anna"}, {"person/Anna"}, {"person/anna"},
		}, "anna"},
		{"duplicate votes", [][]string{
			{"person/Anna", "person/anna", "person/Anna"}, {"person/Bob"},
		}, ""},
		{"duplicate spelling", [][]string{
			{"person/anna", "person/anna"}, {"person/Anna"},
		}, "Anna"},
		{"three way tie", [][]string{
			{"person/Anna"}, {"person/Bob"}, {"person/Clara"},
		}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			entries := peopleEntries(t)[:5]
			groups := new(faceMemory).group(entries)
			for i, tags := range test.tags {
				values := make([]any, len(tags))
				for j, tag := range tags {
					values[j] = tag
				}
				entries[i].Fields["tags"] = values
			}
			for range 10 {
				if got := personNames(groups, entries); !reflect.DeepEqual(got, []string{test.want}) {
					t.Fatalf("names = %v, want %q", got, test.want)
				}
			}
		})
	}
}

func TestPersonEventsSkipExistingFoldedNamesAndEmptyGroups(t *testing.T) {
	entries := peopleEntries(t)
	groups := new(faceMemory).group(entries)
	entries[0].Fields["tags"] = []any{"PERSON/anna"}
	derived := personEvents(groups, []string{"Anna", ""}, entries, nil)
	want := []events.Event{{
		Type: "userAction", ID: "person/0000000000000000000000000000000000000002.0",
		TargetIDs: []string{
			"0000000000000000000000000000000000000002",
			"0000000000000000000000000000000000000003",
			"0000000000000000000000000000000000000004",
			"0000000000000000000000000000000000000005",
		},
		Actions: []events.Action{{Action: "addTag", Value: "person/Anna"}},
	}}
	if !reflect.DeepEqual(derived, want) {
		t.Fatalf("events = %+v, want %+v", derived, want)
	}
	for _, entry := range entries[:5] {
		entry.Fields["tags"] = []any{"person/Anna"}
	}
	if got := personEvents(groups, []string{"Anna", ""}, entries, nil); len(got) != 0 {
		t.Fatalf("already tagged group events = %+v", got)
	}
}

func peopleProjection(
	t *testing.T, source []events.Event, applied []any,
) *query.Entry {
	t.Helper()
	entries := peopleEntries(t)[:5]
	for _, entry := range entries[:4] {
		entry.Fields["tags"] = []any{"person/Anna"}
	}
	if applied != nil {
		entries[4].Fields["appliedEventIds"] = applied
		raw, err := json.Marshal(entries[4].Fields)
		if err != nil {
			t.Fatal(err)
		}
		if entries[4], err = query.DecodeEntry(raw); err != nil {
			t.Fatal(err)
		}
	}
	derived := personEvents(new(faceMemory).group(entries), []string{"Anna"}, entries, source)
	projected, err := query.ProjectEvents(entries, append(derived, source...))
	if err != nil {
		t.Fatal(err)
	}
	return projected[4]
}

func TestAMemberKeepsAStoredRemoval(t *testing.T) {
	removal := []events.Event{{
		Type: "userAction", ID: "remove",
		TargetIDs: []string{"0000000000000000000000000000000000000005"},
		Actions:   []events.Action{{Action: "removeTag", Value: "person/Anna"}},
	}}
	for name, applied := range map[string][]any{
		"applied": {"remove"}, "pending": nil,
	} {
		t.Run(name, func(t *testing.T) {
			entry := peopleProjection(t, removal, applied)
			if tags := stringValues(entry.Fields["tags"]); len(tags) != 0 {
				t.Fatalf("tags = %v, want none", tags)
			}
		})
	}
}

func TestAMemberWithoutRemovalGetsTheDerivedName(t *testing.T) {
	entry := peopleProjection(t, nil, nil)
	tags := stringValues(entry.Fields["tags"])
	if !reflect.DeepEqual(tags, []string{"person/Anna"}) {
		t.Fatalf("tags = %v, want person/Anna", tags)
	}
}

func TestPersonRemovalsNormalizeWhitespaceAndCase(t *testing.T) {
	for _, value := range []string{
		"person/ Anna", "PERSON/anna ", "person/\t Anna \t",
	} {
		t.Run(value, func(t *testing.T) {
			source := []events.Event{{
				Type: "userAction", ID: "remove",
				TargetIDs: []string{"0000000000000000000000000000000000000005"},
				Actions:   []events.Action{{Action: "removeTag", Value: value}},
			}}
			for _, applied := range [][]any{nil, {"remove"}} {
				entry := peopleProjection(t, source, applied)
				if tags := stringValues(entry.Fields["tags"]); len(tags) != 0 {
					t.Fatalf("removed %q, applied %v: tags = %v", value, applied, tags)
				}
			}
			source = append(source, events.Event{
				Type: "userAction", ID: "add", TargetIDs: source[0].TargetIDs,
				Actions: []events.Action{{Action: "addTag", Value: "person/Anna"}},
			})
			entry := peopleProjection(t, source, nil)
			if tags := stringValues(entry.Fields["tags"]); !slices.Equal(tags,
				[]string{"person/Anna"}) {
				t.Fatalf("re-added name: tags = %v", tags)
			}
		})
	}
}

func peopleFace(model string, value, width, height float64) map[string]any {
	vector := make([]float64, 128)
	vector[0] = value
	return map[string]any{
		"descriptorModel": model, "descriptor": vector,
		"width": width, "height": height, "clearness": 1.0,
	}
}

func peopleEntry(t *testing.T, id int, faces ...map[string]any) *query.Entry {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id": fmt.Sprintf("%040x", id), "type": "image",
		"width": 1000, "height": 1000, "faces": faces,
	})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := query.DecodeEntry(raw)
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func peopleEntries(t *testing.T) []*query.Entry {
	t.Helper()
	var entries []*query.Entry
	for index := range 9 {
		value := float64(index) / 10
		if index >= 5 {
			value += 3
		}
		width := 0.1
		if index == 1 {
			width = 0.3
		} else if index == 6 {
			width = 0.25
		}
		entries = append(entries, peopleEntry(t, index+1,
			peopleFace(peopleModel, value, width, width)))
	}
	for index, model := range []string{
		"face-api", "face-api", "opencv/face_recognition_sface@other",
		"opencv/face_recognition_sface@other", "unknown",
	} {
		entries = append(entries, peopleEntry(t, index+10,
			peopleFace(model, 0, 0.2, 0.2)))
	}
	short := peopleFace(peopleModel, 0, 0.2, 0.2)
	short["descriptor"] = []float64{0}
	empty := peopleFace(peopleModel, 0, 0.2, 0.2)
	empty["descriptor"] = []float64{}
	return append(entries, peopleEntry(t, 15, short), peopleEntry(t, 16, empty))
}

func TestGroupFacesSeparatesTwoPersonsAndKeepsModelsApart(t *testing.T) {
	entries := peopleEntries(t)
	groups := new(faceMemory).group(entries)
	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(groups))
	}
	for index, want := range []struct {
		seed    int
		members []*query.Entry
	}{{1, entries[:5]}, {6, entries[5:9]}} {
		group := groups[index]
		if group.seed != entries[want.seed] || group.seedIndex != 0 {
			t.Fatalf("group %d seed = %s.%d", index, entryID(group.seed), group.seedIndex)
		}
		expected := map[*query.Entry]int{}
		for _, entry := range want.members {
			expected[entry] = 0
		}
		if !reflect.DeepEqual(group.members, expected) {
			t.Fatalf("group %d members = %v, want %v", index, group.members, expected)
		}
	}
}

func TestGroupFacesListsThreePhotosNotTwo(t *testing.T) {
	entries := peopleEntries(t)[:3]
	if groups := new(faceMemory).group(entries[:2]); len(groups) != 0 {
		t.Fatalf("two photos give %d groups", len(groups))
	}
	if groups := new(faceMemory).group(entries); len(groups) != 1 || len(groups[0].members) != 3 {
		t.Fatalf("three photos give %v", groups)
	}
	if groups := new(faceMemory).group(entries[:1]); len(groups) != 0 {
		t.Fatalf("one photo gives %d groups", len(groups))
	}
}

// Three like faces in each of three photos are three people, not one.
func TestTwoFacesOfOnePhotoAreNeverOnePerson(t *testing.T) {
	var entries []*query.Entry
	for id := range 3 {
		entries = append(entries, peopleEntry(t, id+1,
			peopleFace(peopleModel, 0, 0.3, 0.3),
			peopleFace(peopleModel, 0.1, 0.2, 0.2),
			peopleFace(peopleModel, 0.2, 0.1, 0.1)))
	}
	memory := new(faceMemory)
	groups := memory.group(entries)
	if len(groups) != 3 {
		t.Fatalf("groups = %d, want 3", len(groups))
	}
	for index, group := range groups {
		for _, entry := range entries {
			if got := group.members[entry]; got != index {
				t.Fatalf("group %d holds face %d, want %d", index, got, index)
			}
		}
	}
	for _, face := range memory.faces {
		if face.cluster.sum != nil || face.cluster.photos != nil {
			t.Fatalf("%s keeps its grouping memory", face.key())
		}
	}
}

// Two groups of three photos join, unless one photo holds both.
func TestGroupsSharingAPhotoStayApart(t *testing.T) {
	for _, test := range []struct {
		name   string
		shared bool
		cards  int
	}{{"apart", false, 1}, {"together", true, 2}} {
		t.Run(test.name, func(t *testing.T) {
			var entries []*query.Entry
			for id := range 3 {
				entries = append(entries,
					peopleEntry(t, id+1, peopleFace(peopleModel, 0, 0.3, 0.3)),
					peopleEntry(t, id+11, peopleFace(peopleModel, 0.98, 0.2, 0.2)))
			}
			if test.shared {
				entries = append(entries, peopleEntry(t, 20,
					peopleFace(peopleModel, 0, 0.1, 0.1),
					peopleFace(peopleModel, 0.98, 0.1, 0.1)))
			}
			entries = append(entries,
				peopleEntry(t, 30, peopleFace(peopleModel, 0.49, 0.05, 0.05)))
			if groups := new(faceMemory).group(entries); len(groups) != test.cards {
				t.Fatalf("cards = %d, want %d", len(groups), test.cards)
			}
		})
	}
}

func peopleUnclear(value, width float64) map[string]any {
	face := peopleFace(peopleModel, value, width, width)
	face["clearness"] = 0.9249
	return face
}

func TestAnUnclearFaceIsNoSeedButJoins(t *testing.T) {
	unclear := peopleEntry(t, 20, peopleUnclear(0.1, 0.4))
	entries := append(peopleEntries(t)[:2], unclear)
	groups := new(faceMemory).group(entries)
	if len(groups) != 1 || groups[0].seed == unclear || len(groups[0].members) != 3 {
		t.Fatalf("group with an unclear face = %v", groups)
	}
	if _, found := groups[0].members[unclear]; !found {
		t.Fatal("unclear face did not join")
	}
}

// Returns the seed of each card a gallery of these photos shows.
func cardSeeds(t *testing.T, raw ...[]json.RawMessage) []string {
	t.Helper()
	_, seeds := peopleCards(t, stateTestGallery(t, slices.Concat(raw...)))
	return seeds
}

func peopleRaw(t *testing.T, first int, faces ...map[string]any) []json.RawMessage {
	t.Helper()
	var raw []json.RawMessage
	for index, face := range faces {
		raw = append(raw, peopleEntry(t, first+index, face).Raw())
	}
	return raw
}

func TestOnlyAPersonWithAClearFaceHasACard(t *testing.T) {
	blurred := peopleRaw(t, 1, peopleUnclear(0, 0.4), peopleUnclear(0, 0.4), peopleUnclear(0, 0.4))
	if seeds := cardSeeds(t, blurred); len(seeds) != 0 {
		t.Fatalf("cards = %v, want none without a clear face", seeds)
	}
	clear := peopleFace(peopleModel, 0, 0.02, 0.02)
	clear["clearness"] = minClearness
	want := []string{fmt.Sprintf("%040x.0", 9)}
	if seeds := cardSeeds(t, blurred, peopleRaw(t, 9, clear)); !slices.Equal(seeds, want) {
		t.Fatalf("cards = %v, want one seeded by the clear face %v", seeds, want)
	}
}

// A group of the old model has no clearness and keeps the rule of 5% width.
func TestTheOldFaceModelKeepsTheWidthRule(t *testing.T) {
	for width, cards := range map[float64]int{0.05: 1, 0.04: 0} {
		face := peopleFace("face-api", 0, width, width)
		delete(face, "clearness")
		if seeds := cardSeeds(t, peopleRaw(t, 1, face, face, face)); len(seeds) != cards {
			t.Fatalf("width %v: cards = %v, want %d", width, seeds, cards)
		}
	}
}

func TestANamedPersonKeepsTheirCardWithoutAClearFace(t *testing.T) {
	gallery := stateTestGallery(t, peopleRaw(t, 1,
		peopleUnclear(0, 0.1), peopleUnclear(0, 0.2), peopleUnclear(0, 0.1)))
	if counts, _ := peopleCards(t, gallery); len(counts) != 0 {
		t.Fatalf("unnamed cards = %v", counts)
	}
	first := fmt.Sprintf("%040x", 1)
	name := func(id, action string) {
		t.Helper()
		_, err := gallery.acceptEvent(events.Event{
			Type: "userAction", ID: id, TargetIDs: []string{first},
			Actions: []events.Action{{Action: action, Value: "person/Anna"}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	name("name", "addTag")
	counts, seeds := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{3}) || seeds[0] != fmt.Sprintf("%040x.0", 2) {
		t.Fatalf("named cards = %v %v, want one of 3", counts, seeds)
	}
	name("unname", "removeTag")
	if counts, _ := peopleCards(t, gallery); len(counts) != 0 {
		t.Fatalf("cards after the name is gone = %v", counts)
	}
}

func TestACardKeepsItsSeedWhenAHiddenGroupAbsorbsIt(t *testing.T) {
	card := peoplePhotos(t, 1, 0.1, 0, 0, 0)
	var unclear []map[string]any
	for range 4 {
		unclear = append(unclear, peopleUnclear(1.1, 0.3))
	}
	gallery := stateTestGallery(t, slices.Concat(card, peopleRaw(t, 4, unclear...)))
	_, before := peopleCards(t, gallery)
	reloadPhotos(t, gallery, card, peopleRaw(t, 4, unclear...), peopleRaw(t, 9, peopleUnclear(0.6, 0.3)))
	counts, after := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{8}) || !slices.Equal(after, before) {
		t.Fatalf("cards = %v seeds %v, want 8 photos and seed %v", counts, after, before)
	}
}

func TestGroupMembersEqualTheFaceSearch(t *testing.T) {
	entries := peopleEntries(t)
	entries = append(entries, peopleEntry(t, 20,
		peopleFace(peopleModel, 3.6, 0.04, 0.04),
		peopleFace(peopleModel, 0.3, 0.04, 0.04),
		peopleFace(peopleModel, 0.1, 0.04, 0.04)))
	gallery := stateTestGallery(t, nil)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	groups := new(faceMemory).group(entries)
	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(groups))
	}
	for _, group := range groups {
		text := fmt.Sprintf("face:%s.%d", entryID(group.seed), group.seedIndex)
		found, err := gallery.query(request, entries, text)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != len(group.members) {
			t.Fatalf("%s finds %d entries, group has %d", text, len(found), len(group.members))
		}
		for _, entry := range found {
			if _, ok := group.members[entry]; !ok {
				t.Fatalf("%s finds an entry outside the group: %s", text, entryID(entry))
			}
		}
		wantIndex := 0
		if group.seed == entries[1] {
			wantIndex = 1
		}
		if got := group.members[entries[len(entries)-1]]; got != wantIndex {
			t.Fatalf("member face = %d, want %d", got, wantIndex)
		}
	}
}

func TestGroupFacesIsDeterministic(t *testing.T) {
	entries := peopleEntries(t)
	entries[0].Fields["width"], entries[0].Fields["height"] = float64(2000), float64(2000)
	entries[0].Fields["faces"] = []any{
		peopleFace(peopleModel, 0, 0.125, 0.125),
		peopleFace(peopleModel, 0, 0.125, 0.125),
	}
	entries[1].Fields["faces"] = []any{
		peopleFace(peopleModel, 0.1, 0.25, 0.25),
	}
	want := new(faceMemory).group(entries)
	if len(want) != 2 || want[0].seed != entries[0] || want[0].seedIndex != 0 {
		t.Fatalf("equal-area seeds = %v", want)
	}
	shuffled := slices.Clone(entries)
	random := rand.New(rand.NewPCG(7, 3))
	for range 10 {
		random.Shuffle(len(shuffled), func(i, j int) {
			shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		})
		if got := new(faceMemory).group(shuffled); !reflect.DeepEqual(got, want) {
			t.Fatalf("shuffled groups = %v, want %v", got, want)
		}
	}
}

func TestGroupFacesUsesTheSearchDistanceTable(t *testing.T) {
	for _, test := range []struct {
		model     string
		threshold float64
	}{{peopleModel, 1.128}, {"face-api@revision", 0.55}} {
		t.Run(test.model, func(t *testing.T) {
			for _, limit := range []struct {
				name    string
				scale   float64
				values  []float64
				members int
			}{
				{"join", faceJoinScale, []float64{0, 0, 1}, 3},
				{"merge", faceMergeScale, []float64{0, 0, 1, 1}, 4},
			} {
				for _, step := range []float64{-1e-6, 1e-6} {
					var entries []*query.Entry
					for index, value := range limit.values {
						entries = append(entries, peopleEntry(t, index+1,
							peopleFace(test.model,
								value*(test.threshold*limit.scale+step), 0.1, 0.1)))
					}
					groups := new(faceMemory).group(entries)
					if step < 0 && (len(groups) != 1 ||
						len(groups[0].members) != limit.members) {
						t.Fatalf("under the %s limit: %v", limit.name, groups)
					}
					if step > 0 && limit.name == "merge" && len(groups) != 0 {
						t.Fatalf("over the %s limit: %v", limit.name, groups)
					}
					if step > 0 && limit.name == "join" && len(groups) != 1 {
						t.Fatalf("a face over the join limit still merges: %v", groups)
					}
				}
			}
		})
	}
}

// Each value is one photo of one face; a wider face is a larger one.
func peoplePhotos(t *testing.T, first int, width float64,
	values ...float64,
) []json.RawMessage {
	t.Helper()
	var raw []json.RawMessage
	for index, value := range values {
		raw = append(raw, peopleEntry(t, first+index,
			peopleFace(peopleModel, value, width, width)).Raw())
	}
	return raw
}

// Returns each card's member count, and checks that its search opens as many.
func peopleCards(t *testing.T, gallery *Gallery) (counts []int, seeds []string) {
	t.Helper()
	generation := gallery.snapshot()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, group := range generation.groups {
		seed := fmt.Sprintf("%s.%d", entryID(group.seed), group.seedIndex)
		found, err := gallery.query(request, generation.entries, "face:"+seed)
		if err != nil || len(found) != len(group.members) {
			t.Fatalf("face:%s opens %d photos, %v; card has %d",
				seed, len(found), err, len(group.members))
		}
		counts, seeds = append(counts, len(group.members)), append(seeds, seed)
	}
	return counts, seeds
}

func reloadPhotos(t *testing.T, gallery *Gallery, raw ...[]json.RawMessage) {
	t.Helper()
	mustReplaceDatabase(t, gallery.DatabaseFile, slices.Concat(raw...))
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
}

func TestOnePersonWithAChainOfFacesHasOneCard(t *testing.T) {
	gallery := stateTestGallery(t, slices.Concat(
		peoplePhotos(t, 1, 0.3, 0), peoplePhotos(t, 2, 0.1, 0.5, 1, 1.25, 1.3)))
	if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{5}) {
		t.Fatalf("cards = %v, want one of 5", counts)
	}
}

// The two nearest faces would merge first if a face did not join on arrival.
func TestAFaceJoinsItsNearestCardBeforeCardsMerge(t *testing.T) {
	for model, threshold := range map[string]float64{peopleModel: 1.128, "face-api@revision": 0.55} {
		var entries []*query.Entry
		for index, value := range []float64{0, 1, 1.85, 1.85} {
			width := []float64{0.3, 0.2, 0.1, 0.1}[index]
			entries = append(entries, peopleEntry(t, index+1,
				peopleFace(model, value/1.128*threshold, width, width)))
		}
		groups := new(faceMemory).group(entries)
		if len(groups) != 1 || len(groups[0].members) != 3 {
			t.Errorf("%s: cards = %v, want one of 3 faces", model, groups)
		}
	}
}

func TestSimilarStrangersShareNoCard(t *testing.T) {
	gallery := stateTestGallery(t, peoplePhotos(t, 1, 0.1, 0, 0, 1.07, 1.07))
	if counts, _ := peopleCards(t, gallery); len(counts) != 0 {
		t.Fatalf("cards = %v, want none: two people with two photos each", counts)
	}
}

func TestANewPhotoJoinsItsPersonAndKeepsTheSeed(t *testing.T) {
	person := peoplePhotos(t, 1, 0.2, 0, 0.1, 0.2)
	gallery := stateTestGallery(t, person)
	_, before := peopleCards(t, gallery)
	reloadPhotos(t, gallery, person, peoplePhotos(t, 9, 0.4, 0.3))
	counts, after := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{4}) || !slices.Equal(after, before) {
		t.Fatalf("cards = %v seeds %v, want 4 photos and seed %v",
			counts, after, before)
	}
}

func TestATieDoesNotDependOnTheDatabaseOrder(t *testing.T) {
	left, right := peoplePhotos(t, 1, 0.2, 0, 0, 0), peoplePhotos(t, 4, 0.1, 1.5, 1.5, 1.5)
	added := peoplePhotos(t, 7, 0.1, 0.75)
	for _, raw := range [][]json.RawMessage{
		slices.Concat(left, right), slices.Concat(right, left),
	} {
		gallery := stateTestGallery(t, raw)
		reloadPhotos(t, gallery, raw, added)
		if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{4, 3}) {
			t.Fatalf("cards = %v, want the new photo on the larger faces", counts)
		}
	}
}

func TestADeletedOrChangedPhotoLeavesItsCard(t *testing.T) {
	// The first face holds the group together; the others stay together.
	first := peoplePhotos(t, 1, 0.3, 0.6)
	rest := peoplePhotos(t, 2, 0.1, 0, 0.1, 1.05, 1.3)
	gallery := stateTestGallery(t, slices.Concat(first, rest))
	reloadPhotos(t, gallery, rest)
	if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{4}) {
		t.Fatalf("after a delete: cards = %v, want one of 4", counts)
	}
	reloadPhotos(t, gallery, rest[:3], peoplePhotos(t, 5, 0.1, 9))
	if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{3}) {
		t.Fatalf("after a new descriptor: cards = %v, want one of 3", counts)
	}
	reloadPhotos(t, gallery, rest[:2])
	if counts, _ := peopleCards(t, gallery); len(counts) != 0 {
		t.Fatalf("two photos: cards = %v, want none", counts)
	}
}

func TestANewPhotoMakesTwoGroupsOne(t *testing.T) {
	left := peoplePhotos(t, 1, 0.2, 0, 0, 0)
	right := peoplePhotos(t, 4, 0.1, 1.1, 1.1, 1.1)
	gallery := stateTestGallery(t, slices.Concat(left, right))
	if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{3, 3}) {
		t.Fatalf("cards = %v, want two of 3", counts)
	}
	reloadPhotos(t, gallery, left, right, peoplePhotos(t, 7, 0.1, 0.6))
	counts, seeds := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{7}) || seeds[0] != fmt.Sprintf("%040x.0", 4) {
		t.Fatalf("cards = %v %v, want one of 7 seeded by the grown group",
			counts, seeds)
	}
}

func TestALargerNewGroupKeepsTheSeedOfTheCard(t *testing.T) {
	card := peoplePhotos(t, 1, 0.1, 0, 0, 0)
	gallery := stateTestGallery(t, card)
	_, before := peopleCards(t, gallery)
	reloadPhotos(t, gallery, card, peoplePhotos(t, 4, 0.3, 1.1, 1.1, 1.1, 1.1, 0.6))
	counts, after := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{8}) || !slices.Equal(after, before) {
		t.Fatalf("cards = %v seeds %v, want 8 photos and seed %v",
			counts, after, before)
	}
}

func TestADeletedSeedDoesNotReplaceTheSeedOfAMergedCard(t *testing.T) {
	small := peoplePhotos(t, 1, 0.1, 0, 0, 0)
	seed := peoplePhotos(t, 4, 0.4, 1.1)
	large := peoplePhotos(t, 5, 0.3, 1.1, 1.1, 1.1, 1.1)
	gallery := stateTestGallery(t, slices.Concat(small, seed, large))
	_, before := peopleCards(t, gallery)
	reloadPhotos(t, gallery, small, large, peoplePhotos(t, 9, 0.1, 0.6))
	counts, after := peopleCards(t, gallery)
	if !slices.Equal(counts, []int{8}) || !slices.Contains(before, after[0]) {
		t.Fatalf("cards = %v seeds %v, want 8 photos and a seed of %v",
			counts, after, before)
	}
}

func TestAFailedReloadLeavesNoGroupsOfUnknownPhotos(t *testing.T) {
	gallery := stateTestGallery(t, peoplePhotos(t, 1, 0.1, 0, 0, 0))
	if err := os.WriteFile(gallery.EventsFile, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	many := peoplePhotos(t, 10, 0.1, make([]float64, maxNewFaces+1)...)
	mustReplaceDatabase(t, gallery.DatabaseFile, many)
	if err := gallery.reload(); err == nil {
		t.Fatal("a broken events file loads")
	}
	if err := os.Remove(gallery.EventsFile); err != nil {
		t.Fatal(err)
	}
	if _, err := gallery.groupWaitingFaces(); err != nil {
		t.Fatal(err)
	}
	if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{3}) {
		t.Fatalf("cards = %v, want the served one of 3", counts)
	}
	reloadPhotos(t, gallery, many)
	if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{maxNewFaces}) {
		t.Fatalf("cards = %v, want one of %d", counts, maxNewFaces)
	}
}

func TestTheWatcherGroupsALargeLibraryInBatches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery := stateTestGallery(t,
			peoplePhotos(t, 1, 0.1, make([]float64, 3*maxNewFaces+1)...))
		if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{maxNewFaces}) {
			t.Fatalf("first cards = %v, want one of %d", counts, maxNewFaces)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := gallery.watch(ctx)
		defer func() {
			cancel()
			<-done
		}()
		listener := make(chan []byte, 8)
		defer gallery.streams.add(listener)()
		if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{2 * maxNewFaces}) {
			t.Fatalf("second cards = %v, want one of %d", counts, 2*maxNewFaces)
		}
		gallery.setEventsError(errors.New("a failed read"))
		time.Sleep(4 * reloadInterval)
		synctest.Wait()
		if counts, _ := peopleCards(t, gallery); !slices.Equal(counts, []int{3*maxNewFaces + 1}) {
			t.Fatalf("last cards = %v, want one of %d", counts, 3*maxNewFaces+1)
		}
		if len(listener) != 1 {
			t.Fatalf("%d messages, want one after the last batch", len(listener))
		}
	})
}

func TestGroupFacesSurvivesEventReloadAndRebuildsOnDatabaseReload(t *testing.T) {
	entries := peopleEntries(t)[:3]
	raw := make([]json.RawMessage, len(entries))
	for index, entry := range entries {
		raw[index] = entry.Raw()
	}
	gallery := stateTestGallery(t, raw)
	before := gallery.snapshot()
	if len(before.groups) != 1 || before.groups[0].seed != before.baseEntries[1] {
		t.Fatalf("loaded groups = %v", before.groups)
	}
	_, err := gallery.acceptEvent(events.Event{
		Type: "userAction", ID: "name", TargetIDs: []string{entryID(entries[0])},
		Actions: []events.Action{{Action: "addTag", Value: "person/Anna"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	after := gallery.snapshot()
	if after == before || after.groups[0] != before.groups[0] {
		t.Fatal("event reload did not carry the groups into a new generation")
	}
	if _, found := after.groups[0].members[after.baseEntries[0]]; !found {
		t.Fatal("members do not point at base entries")
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, raw[:2])
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	if groups := gallery.snapshot().groups; len(groups) != 0 {
		t.Fatalf("two-photo database reload gives %d groups", len(groups))
	}
}

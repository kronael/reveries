package events

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const collectionEntryA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const collectionEntryB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func collectionPut(id string, name string, members []string) Event {
	collection := Collection{ID: id, Name: name, Kind: "album", EntryIDs: members}
	return Event{
		Type: "userAction", ID: "put-" + id + "-" + name,
		TargetIDs: []string{id},
		Actions:   []Action{{Action: "putCollection", Collection: &collection}},
	}
}

func TestCollectionsReplayReplacementDeletionAndRecreationKeepOrder(t *testing.T) {
	first := collectionPut("trip", "Trip", []string{collectionEntryB, collectionEntryA})
	replacement := collectionPut("trip", "Trip edited", []string{collectionEntryA, collectionEntryB})
	source := []Event{
		first, collectionPut("family", "Family", []string{}), replacement, first,
	}
	result, err := ProjectCollections(source)
	if err != nil {
		t.Fatal(err)
	}
	want := []Collection{
		{ID: "trip", Name: "Trip edited", Kind: "album",
			EntryIDs: []string{collectionEntryA, collectionEntryB}},
		{ID: "family", Name: "Family", Kind: "album", EntryIDs: []string{}},
	}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("collections = %#v, want %#v", result, want)
	}
	remove := Event{
		Type: "userAction", ID: "delete-trip", TargetIDs: []string{"trip"},
		Actions: []Action{{Action: "deleteCollection", Value: "trip"}},
	}
	source = append(source, remove, collectionPut("trip", "Again", []string{collectionEntryB}))
	result, err = ProjectCollections(source)
	if err != nil || len(result) != 2 || result[0].ID != "family" || result[1].Name != "Again" {
		t.Fatalf("recreated collections = %#v, %v", result, err)
	}
	result[1].EntryIDs[0] = collectionEntryA
	last := source[len(source)-1].Actions[0].Collection
	if last.EntryIDs[0] != collectionEntryB {
		t.Fatal("projection mutated the source event")
	}
}

func TestCollectionWireObjectsRetriesAndConflicts(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.db")
	event := collectionPut("trip", "Trip", []string{collectionEntryB, collectionEntryA})
	data, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"value":{"id":"trip","name":"Trip","kind":"album","entryIds":["`+collectionEntryB) {
		t.Fatalf("wire collection is not an ordered object: %s", data)
	}
	var decoded Event
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if accepted, err := AcceptOne(filename, decoded); err != nil || !accepted {
		t.Fatalf("first accept = %v, %v", accepted, err)
	}
	if accepted, err := AcceptOne(filename, event); err != nil || accepted {
		t.Fatalf("retry = %v, %v", accepted, err)
	}
	event.Actions[0].Collection.EntryIDs[0] = collectionEntryA
	event.Actions[0].Collection.EntryIDs[1] = collectionEntryB
	if _, err := AcceptOne(filename, event); !errors.Is(err, ErrEventIDConflict) {
		t.Fatalf("changed member order conflict = %v", err)
	}
	decoded.Actions[0].Collection.Name = "Changed"
	changed, err := json.Marshal(decoded)
	if err != nil || !strings.Contains(string(changed), `"name":"Changed"`) {
		t.Fatalf("mutated snapshot encoding = %s, %v", changed, err)
	}
	stored, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	collections, err := ProjectCollections(stored.Data)
	if err != nil || len(collections) != 1 || collections[0].Name != "Trip" {
		t.Fatalf("durable projection = %#v, %v", collections, err)
	}
}

func TestInvalidCollectionNeverCreatesTheEventFile(t *testing.T) {
	base := `{"type":"userAction","id":"event","targetIds":["trip"],` +
		`"actions":[{"action":"putCollection","value":`
	for _, value := range []string{
		`"string"`, `null`, `{}`, `{"id":"other","name":"Trip","kind":"album","entryIds":[]}`,
		`{"id":"trip","name":" ","kind":"album","entryIds":[]}`,
		`{"id":"trip","name":"Trip","kind":"other","entryIds":[]}`,
		`{"id":"trip","name":"Trip","kind":"album","entryIds":null}`,
		`{"id":"trip","name":"Trip","kind":"album","entryIds":["bad"]}`,
		`{"id":"trip","name":"Trip","kind":"album","entryIds":[],"unknown":1}`,
	} {
		t.Run(value, func(t *testing.T) {
			var event Event
			if err := json.Unmarshal([]byte(base+value+`}]}`), &event); err != nil {
				t.Fatal(err)
			}
			filename := filepath.Join(t.TempDir(), "events.db")
			if _, err := AcceptOne(filename, event); !errors.Is(err, ErrInvalidEvent) {
				t.Fatalf("invalid collection accepted: %v", err)
			}
			if _, err := os.Stat(filename); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("invalid event wrote a file: %v", err)
			}
		})
	}
}

func TestCollectionActionsNeverMarkCollidingMediaEntries(t *testing.T) {
	event := collectionPut(collectionEntryA, "Trip", []string{collectionEntryB})
	entry := &Taggable{ID: collectionEntryA}
	changed := Apply([]*Taggable{entry}, []Event{event})
	if len(changed) != 0 || entry.AppliedEventIDs != nil || entry.Tags != nil {
		t.Fatalf("collection action touched a media entry: %#v", entry)
	}
	bad := event
	bad.ID = "bad"
	bad.TargetIDs = []string{"other"}
	if _, err := ProjectCollections([]Event{bad}); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("invalid persisted collection ignored: %v", err)
	}
}

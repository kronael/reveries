package query

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/kronael/reveries/go/internal/events"
)

func TestProjectEventsKeepsEntryOrderAndAppliesAnEventOnce(t *testing.T) {
	raw := json.RawMessage(`{"id":"entry-1","other":1,"tags":["old"]}`)
	entry, err := DecodeEntry(raw)
	if err != nil {
		t.Fatal(err)
	}
	date := "2026-10-11T10:00:00.000Z"
	event := events.Event{
		Type: "userAction", ID: "event-1", Date: &date,
		TargetIDs: []string{"entry-1"},
		Actions:   []events.Action{{Action: "addTag", Value: "red"}},
	}
	projected, err := ProjectEvents([]*Entry{entry}, []events.Event{event, event})
	if err != nil {
		t.Fatal(err)
	}
	wantRaw := `{"id":"entry-1","other":1,"tags":["old","red"],` +
		`"updated":"2026-10-11T10:00:00.000Z","appliedEventIds":["event-1"],` +
		`"hash":"7b09a809864b3d20c3fb45e7d96e404faa9004bf"}`
	if string(projected[0].Raw()) != wantRaw {
		t.Fatalf("projected raw = %s", projected[0].Raw())
	}
	if string(entry.Raw()) != string(raw) {
		t.Fatalf("base entry changed to %s", entry.Raw())
	}
	if !reflect.DeepEqual(projected[0].Fields["tags"], []any{"old", "red"}) {
		t.Fatalf("projected tags = %#v", projected[0].Fields["tags"])
	}
}

func TestProjectEventsSharesTheVectorsOfTheEntry(t *testing.T) {
	entry, err := DecodeEntry(json.RawMessage(`{"id":"entry-1","semanticEmbedding":{"data":[0.5,2]}}`))
	if err != nil {
		t.Fatal(err)
	}
	projected, err := ProjectEvents([]*Entry{entry}, []events.Event{{
		Type: "userAction", ID: "event-1", TargetIDs: []string{"entry-1"},
		Actions: []events.Action{{Action: "removeTag", Value: "absent"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"entry-1","semanticEmbedding":{"data":[0.5,2]},"appliedEventIds":["event-1"]}`
	if string(projected[0].Raw()) != want {
		t.Errorf("projected raw = %s, want %s", projected[0].Raw(), want)
	}
	if &projected[0].vectors[0].data[0] != &entry.vectors[0].data[0] {
		t.Error("the projected entry holds its own copy of the vector")
	}
	if _, found := entry.Fields["appliedEventIds"]; found {
		t.Error("the projection changed the fields of the base entry")
	}
}

func TestWithFilesSharesTheVectorsOfTheEntry(t *testing.T) {
	entry, err := DecodeEntry(json.RawMessage(`{"id":"x","files":[{"filename":"a"},{"filename":"b"}],"semanticEmbedding":{"data":[0.5,2]}}`))
	if err != nil {
		t.Fatal(err)
	}
	files := entry.Fields["files"].([]any)
	kept, err := entry.WithFiles(files[1:])
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"x","files":[{"filename":"b"}],"semanticEmbedding":{"data":[0.5,2]}}`; string(kept.Raw()) != want {
		t.Errorf("raw = %s, want %s", kept.Raw(), want)
	}
	if &kept.vectors[0].data[0] != &entry.vectors[0].data[0] {
		t.Error("the copy holds its own vector")
	}
	if !reflect.DeepEqual(kept.Fields["files"], files[1:]) || len(entry.Fields["files"].([]any)) != 2 {
		t.Errorf("files = %v, of the entry %v", kept.Fields["files"], entry.Fields["files"])
	}
}

func TestProjectEventsPersistsAppliedIDWhenAnActionChangesNoTag(t *testing.T) {
	entry, err := DecodeEntry(json.RawMessage(`{"id":"entry-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	event := events.Event{
		Type: "userAction", ID: "event-1", TargetIDs: []string{"entry-1"},
		Actions: []events.Action{{Action: "removeTag", Value: "absent"}},
	}
	projected, err := ProjectEvents([]*Entry{entry}, []events.Event{event})
	if err != nil {
		t.Fatal(err)
	}
	if string(projected[0].Raw()) != `{"id":"entry-1","appliedEventIds":["event-1"]}` {
		t.Fatalf("projected raw = %s", projected[0].Raw())
	}
}

func TestProjectEventsLeavesEntriesNoEventTargetsUndecoded(t *testing.T) {
	target, err := DecodeEntry(json.RawMessage(`{"id":"entry-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	other, err := DecodeEntry(json.RawMessage(`{"id":"entry-2","tags":"not a list"}`))
	if err != nil {
		t.Fatal(err)
	}
	event := events.Event{
		Type: "userAction", ID: "event-1", TargetIDs: []string{"entry-1"},
		Actions: []events.Action{{Action: "addTag", Value: "red"}},
	}
	projected, err := ProjectEvents([]*Entry{target, other}, []events.Event{event})
	if err != nil {
		t.Fatal(err)
	}
	if projected[1] != other {
		t.Fatalf("untargeted entry = %s, want it unchanged", projected[1].Raw())
	}
	if projected[0] == target {
		t.Fatal("targeted entry was not projected")
	}
}

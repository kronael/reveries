package events

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestHistoricalCollectionLogPreservesRawActionsAndReplaysTags(t *testing.T) {
	fixture, err := os.ReadFile("testdata/historical-events.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "events.db")
	if err := os.WriteFile(filename, fixture, 0o600); err != nil {
		t.Fatal(err)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(fixture), []byte{'\n'})
	if len(database.Data) != 4 {
		t.Fatalf("events = %d", len(database.Data))
	}
	for index, event := range database.Data {
		raw, err := json.Marshal(event)
		if err != nil || !bytes.Equal(raw, lines[index+1]) {
			t.Fatalf("event %d changed: %s, %v", index, raw, err)
		}
	}
	entry := &Taggable{ID: database.Data[0].TargetIDs[0]}
	changed := Apply([]*Taggable{entry}, database.Data[:2])
	if len(changed) != 0 || entry.AppliedEventIDs != nil || entry.Tags != nil {
		t.Fatalf("collection-only actions changed colliding photo: %+v", entry)
	}
	Apply([]*Taggable{entry}, database.Data[2:])
	if entry.Tags == nil || !reflect.DeepEqual(*entry.Tags, []string{"before", "after"}) {
		t.Fatalf("mixed tags = %v", entry.Tags)
	}
	if entry.AppliedEventIDs == nil || !reflect.DeepEqual(*entry.AppliedEventIDs, []string{"mixed", "unknown"}) {
		t.Fatalf("applied IDs = %v", entry.AppliedEventIDs)
	}
	accepted, err := AcceptOne(filename, Event{
		Type: "userAction", ID: "new", TargetIDs: []string{entry.ID},
		Actions: []Action{{Action: "addTag", Value: "new"}},
	})
	if err != nil || !accepted {
		t.Fatalf("append tag = %v, %v", accepted, err)
	}
	after, err := os.ReadFile(filename)
	if err != nil || !bytes.HasPrefix(after, fixture) {
		t.Fatalf("append changed historical bytes: %v", err)
	}
}

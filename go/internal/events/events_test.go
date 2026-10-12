package events

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestReadMissingReturnsNotExist(t *testing.T) {
	_, err := Read(filepath.Join(t.TempDir(), "missing.ndjson"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Read() error = %v, want os.ErrNotExist", err)
	}
}

func TestOptionalJSONFieldsPreserveMissingNullAndEmpty(t *testing.T) {
	for _, fixture := range []string{
		`{"id":"1"}`,
		`{"id":"1","updated":null,"tags":null,"appliedEventIds":null}`,
		`{"id":"1","updated":"","tags":[],"appliedEventIds":[]}`,
	} {
		var entry Taggable
		if err := json.Unmarshal([]byte(fixture), &entry); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != fixture {
			t.Fatalf("round trip = %s, want %s", data, fixture)
		}
	}
	for _, fixture := range []string{
		`{"type":"userAction","id":"1","targetIds":[],"actions":[]}`,
		`{"type":"userAction","id":"1","date":null,"targetIds":[],"actions":[]}`,
		`{"type":"userAction","id":"1","date":"","targetIds":[],"actions":[]}`,
	} {
		var event Event
		if err := json.Unmarshal([]byte(fixture), &event); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != fixture {
			t.Fatalf("round trip = %s, want %s", data, fixture)
		}
	}
}

func TestApplyMutatesEntriesAndReturnsEachChangedIdentityOnce(t *testing.T) {
	tags := []string{"old", "keep"}
	updated := "2022-01-01"
	first := &Taggable{ID: "1", Updated: &updated, Tags: &tags}
	second := &Taggable{ID: "1"}
	date := "2022-02-22"
	events := []Event{{
		Type: "userAction", ID: "5", Date: &date,
		TargetIDs: []string{"1", "1"},
		Actions: []Action{
			{Action: "removeTag", Value: "old"},
			{Action: "addTag", Value: "new"},
		},
	}, {
		Type: "userAction", ID: "6", TargetIDs: []string{"1"},
		Actions: []Action{{Action: "addTag", Value: "later"}},
	}}

	changed := Apply([]*Taggable{first, second}, events)
	if len(changed) != 2 || changed[0] != first || changed[1] != second {
		t.Fatalf("unexpected changed identities: %#v", changed)
	}
	if got := *first.Tags; !reflect.DeepEqual(got, []string{"keep", "new", "later"}) {
		t.Fatalf("first tags = %#v", got)
	}
	if got := *second.Tags; !reflect.DeepEqual(got, []string{"new", "later"}) {
		t.Fatalf("second tags = %#v", got)
	}
	if got := *first.AppliedEventIDs; !reflect.DeepEqual(got, []string{"5", "5", "6"}) {
		t.Fatalf("first applied ids = %#v", got)
	}
	if first.Updated == nil || *first.Updated != date ||
		second.Updated == nil || *second.Updated != date {
		t.Fatalf("dates were not applied: %#v %#v", first.Updated, second.Updated)
	}
}

func TestApplyReplaysAStoredBlankTagAsWritten(t *testing.T) {
	entry := &Taggable{ID: "entry"}
	Apply([]*Taggable{entry}, []Event{storeTestEvent("legacy", "")})
	if entry.Tags == nil || !reflect.DeepEqual(*entry.Tags, []string{""}) {
		t.Fatalf("tags = %v", entry.Tags)
	}
}

func TestApplyRecordsUnchangedAndUnknownActions(t *testing.T) {
	tags := []string{"same"}
	entry := &Taggable{ID: "1", Tags: &tags}
	events := []Event{{
		Type: "userAction", ID: "same", TargetIDs: []string{"1"},
		Actions: []Action{{Action: "addTag", Value: "same"}},
	}, {
		Type: "userAction", ID: "unknown", TargetIDs: []string{"1"},
		Actions: []Action{{Action: "futureAction", Value: "x"}},
	}, {
		Type: "invalid", ID: "skip", TargetIDs: []string{"1"},
		Actions: []Action{{Action: "addTag", Value: "wrong"}},
	}}

	if changed := Apply([]*Taggable{entry}, events); len(changed) != 0 {
		t.Fatalf("unchanged event returned %#v", changed)
	}
	if got := *entry.AppliedEventIDs; !reflect.DeepEqual(got, []string{"same", "unknown"}) {
		t.Fatalf("applied ids = %#v", got)
	}
}

func TestWriteAppendAndReadNDJSON(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "nested", "events.ndjson")
	date := "2024-01-01"
	first := Event{Type: "userAction", ID: "a", Date: &date,
		TargetIDs: []string{"1"}, Actions: []Action{{Action: "addTag", Value: "<x>"}}}
	now := time.Date(2024, 2, 3, 4, 5, 6, 789000000, time.FixedZone("x", 3600))
	if err := WriteAt(filename, []Event{first}, now); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	expected := "{\"type\":\"home-gallery/events@1.0\",\"created\":\"2024-02-03T03:05:06.789Z\"}\n" +
		"{\"type\":\"userAction\",\"id\":\"a\",\"date\":\"2024-01-01\",\"targetIds\":[\"1\"],\"actions\":[{\"action\":\"addTag\",\"value\":\"<x>\"}]}\n"
	if string(written) != expected {
		t.Fatalf("written bytes:\n%s\nwant:\n%s", written, expected)
	}

	second := Event{Type: "userAction", ID: "b", TargetIDs: []string{"2"},
		Actions: []Action{{Action: "removeTag", Value: "x"}}}
	if err := Append(filename, []Event{second}); err != nil {
		t.Fatal(err)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	gotEvents, marshalErr := json.Marshal(database.Data)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	wantEvents, marshalErr := json.Marshal([]Event{first, second})
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	if database.Type != HeaderType || database.Created != "2024-02-03T03:05:06.789Z" ||
		string(gotEvents) != string(wantEvents) {
		t.Fatalf("database = %#v", database)
	}
}

func TestReadSkipsMalformedLines(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	raw := "not-json\n{\"type\":\"home-gallery/events@1.9\",\"created\":\"x\"}\n" +
		"broken\n{\"type\":\"userAction\",\"id\":\"ok\",\"targetIds\":[],\"actions\":[]}\n"
	if err := os.WriteFile(filename, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	if database.Type != "home-gallery/events@1.9" || database.Created != "x" ||
		len(database.Data) != 1 || database.Data[0].ID != "ok" {
		t.Fatalf("database = %#v", database)
	}
}

func TestReadReportsNodeHeaderErrors(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{name: "empty", want: "No event header found"},
		{
			name: "array",
			data: "[]\n{\"type\":\"home-gallery/events@1.0\",\"created\":\"too-late\"}\n",
			want: "Unknown events database header: '[]...'. Expect " +
				"'{\"type\":\"home-gallery/events@1.0\",...}'",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "events.ndjson")
			if err := os.WriteFile(filename, []byte(test.data), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Read(filename)
			if err == nil || err.Error() != test.want {
				t.Fatalf("Read() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestReadPreservesDynamicRecordsAndHeaderExtensions(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	raw := `{"data":"sentinel","type":"home-gallery/events@1.0","created":"x","extension":true}` + "\n" +
		"null\n42\n[]\n\"hi\"\n" +
		`{"type":"userAction","id":"e","extension":{"x":1}}` + "\n"
	if err := os.WriteFile(filename, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(database)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"data":[null,42,[],"hi",{"type":"userAction","id":"e","extension":{"x":1}}],` +
		`"type":"home-gallery/events@1.0","created":"x","extension":true}`
	if string(data) != want {
		t.Fatalf("database JSON = %s, want %s", data, want)
	}
}

func TestDynamicJSONNormalizesAndReflectsExportedMutations(t *testing.T) {
	raw := `{"id":"old","extension":1e2,"text":"\u0061","dup":1,"dup":2}`
	var event Event
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		t.Fatal(err)
	}
	event.ID = "new"
	event.Type = "userAction"
	event.TargetIDs = []string{}
	event.Actions = []Action{}
	data, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"new","extension":100,"text":"a","dup":2,` +
		`"type":"userAction","targetIds":[],"actions":[]}`
	if string(data) != want {
		t.Fatalf("event JSON = %s, want %s", data, want)
	}

	filename := filepath.Join(t.TempDir(), "events.ndjson")
	if err := os.WriteFile(filename, []byte(
		`{"type":"home-gallery/events@1.0","created":"old","extension":true}`+"\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	database.Type = "home-gallery/events@1.8"
	database.Created = "new"
	data, err = json.Marshal(database)
	if err != nil {
		t.Fatal(err)
	}
	want = `{"type":"home-gallery/events@1.8","created":"new","extension":true,"data":[]}`
	if string(data) != want {
		t.Fatalf("mutated database JSON = %s, want %s", data, want)
	}
}

func TestApplyTreatsPrototypeNamesAsOrdinaryIDs(t *testing.T) {
	entry := &Taggable{ID: "__proto__"}
	event := Event{Type: "userAction", ID: "event", TargetIDs: []string{"__proto__"},
		Actions: []Action{{Action: "addTag", Value: "safe"}}}
	changed := Apply([]*Taggable{entry}, []Event{event})
	if len(changed) != 1 || changed[0] != entry || entry.Tags == nil ||
		!reflect.DeepEqual(*entry.Tags, []string{"safe"}) {
		t.Fatalf("prototype-like id was not applied: %#v", entry)
	}
}

func TestMergeDeduplicatesAgainstFileAndSortsByDate(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	late, early := "2024-03-01", "2024-01-01"
	old := Event{Type: "userAction", ID: "old", Date: &late,
		TargetIDs: []string{"1"}, Actions: []Action{{Action: "addTag", Value: "x"}}}
	if err := WriteAt(filename, []Event{old}, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	duplicate := old
	duplicate.Date = &early
	newEvent := Event{Type: "userAction", ID: "new", Date: &early,
		TargetIDs: []string{"1"}, Actions: []Action{{Action: "addTag", Value: "y"}}}
	unique, err := Merge(filename, []Event{duplicate, newEvent, newEvent})
	if err != nil {
		t.Fatal(err)
	}
	if len(unique) != 2 || unique[0].ID != "new" || unique[1].ID != "new" {
		t.Fatalf("unique = %#v", unique)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	if got := []string{database.Data[0].ID, database.Data[1].ID, database.Data[2].ID}; !reflect.DeepEqual(got, []string{"new", "new", "old"}) {
		t.Fatalf("merged order = %#v", got)
	}
}

func TestMergeRejectsNullFileAndSourceRecords(t *testing.T) {
	for _, sourceNull := range []bool{false, true} {
		filename := filepath.Join(t.TempDir(), "events.ndjson")
		raw := `{"type":"home-gallery/events@1.0","created":"old"}` + "\n"
		if !sourceNull {
			raw += "null\n"
		}
		if err := os.WriteFile(filename, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		var source []Event
		if sourceNull {
			var nullEvent Event
			if err := json.Unmarshal([]byte("null"), &nullEvent); err != nil {
				t.Fatal(err)
			}
			source = []Event{nullEvent}
		} else {
			source = []Event{{Type: "userAction", ID: "new"}}
		}
		_, err := MergeAt(filename, source, time.Unix(0, 0))
		if err == nil || err.Error() != "Cannot read properties of null (reading 'id')" {
			t.Fatalf("null merge error = %v", err)
		}
	}
}

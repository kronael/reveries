package events

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCommentsListOldestFirstWithoutTheRemoved(t *testing.T) {
	date := "2026-10-17T18:04:11.000Z"
	source := []Event{
		{Type: "userAction", ID: "c1", Date: &date, TargetIDs: []string{"a"},
			Actions: []Action{{Action: "comment", Value: "one"}}, User: "ana"},
		{Type: "userAction", ID: "c2", TargetIDs: []string{"a"},
			Actions: []Action{{Action: "comment", Value: "two"}}},
		{Type: "userAction", ID: "c3", TargetIDs: []string{"b"},
			Actions: []Action{{Action: "comment", Value: "other"}}},
		{Type: "userAction", ID: "r1", TargetIDs: []string{"a"},
			Actions: []Action{{Action: "removeComment", Value: "c2"}}},
		storeTestEvent("t1", "red"),
	}
	got := Comments(source)
	want := map[string][]Comment{
		"a": {{ID: "c1", User: "ana", Date: date, Text: "one"}},
		"b": {{ID: "c3", Text: "other"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("comments = %+v, want %+v", got, want)
	}
}

func TestCommentEventKeepsItsUserOnTheWireAndTagEventsKeepTheirBytes(t *testing.T) {
	comment := `{"type":"userAction","id":"c1","date":"2026-10-17T18:04:11.000Z",` +
		`"targetIds":["a"],"actions":[{"action":"comment","value":"hi"}],"user":"ana"}`
	tag := `{"type":"userAction","id":"t1","targetIds":["a"],` +
		`"actions":[{"action":"addTag","value":"red"}]}`
	for _, line := range []string{comment, tag} {
		var event Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		again, err := json.Marshal(event)
		if err != nil || string(again) != line {
			t.Fatalf("roundtrip = %s, want %s (%v)", again, line, err)
		}
		fresh, err := json.Marshal(Event{
			Type: event.Type, ID: event.ID, Date: event.Date, TargetIDs: event.TargetIDs,
			Actions: event.Actions, User: event.User,
		})
		if err != nil || string(fresh) != line {
			t.Fatalf("fresh = %s, want %s (%v)", fresh, line, err)
		}
	}
}

func TestSameEventComparesTheUser(t *testing.T) {
	left := commentTestEvent("hi")
	right := left
	right.User = "ana"
	if sameEvent(left, right) {
		t.Fatal("events with different users are the same")
	}
}

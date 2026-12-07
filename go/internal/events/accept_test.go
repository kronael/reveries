package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestValidateRejectsInvalidProducerEvents(t *testing.T) {
	valid := storeTestEvent("event-1", "red")
	tests := []struct {
		name  string
		event Event
		want  string
	}{
		{name: "type", event: withEvent(valid, func(event *Event) { event.Type = "other" }), want: "type"},
		{name: "id", event: withEvent(valid, func(event *Event) { event.ID = "" }), want: "id"},
		{name: "targets", event: withEvent(valid, func(event *Event) { event.TargetIDs = nil }), want: "targets"},
		{name: "target id", event: withEvent(valid, func(event *Event) { event.TargetIDs = []string{""} }), want: "target id"},
		{name: "actions", event: withEvent(valid, func(event *Event) { event.Actions = nil }), want: "actions"},
		{name: "blank tag", event: storeTestEvent("event-1", " \t"), want: "tag is required"},
		{name: "blank tag removal", event: withEvent(valid, func(event *Event) {
			event.Actions = []Action{{Action: "removeTag", Value: ""}}
		}), want: "tag is required"},
		{name: "blank comment", event: commentTestEvent(" \t"), want: "1 to 2000"},
		{name: "long comment", event: commentTestEvent(strings.Repeat("x", 2001)), want: "1 to 2000"},
		{name: "two targets", event: withEvent(commentTestEvent("hi"), func(event *Event) {
			event.TargetIDs = []string{"a", "b"}
		}), want: "one target"},
		{name: "mixed actions", event: withEvent(commentTestEvent("hi"), func(event *Event) {
			event.Actions = append(event.Actions, Action{Action: "addTag", Value: "red"})
		}), want: "one target"},
		{name: "removal without id", event: withEvent(commentTestEvent("hi"), func(event *Event) {
			event.Actions = []Action{{Action: "removeComment"}}
		}), want: "comment id"},
		{
			name: "unknown action",
			event: withEvent(valid, func(event *Event) {
				event.Actions = []Action{{Action: "renameTag", Value: "red"}}
			}),
			want: "unknown action",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(test.event)
			if !errors.Is(err, ErrInvalidEvent) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate error = %v, want invalid event with %q", err, test.want)
			}
		})
	}
	if err := Validate(valid); err != nil {
		t.Fatalf("Validate valid event: %v", err)
	}
	if err := Validate(commentTestEvent(strings.Repeat("x", 2000))); err != nil {
		t.Fatalf("Validate comment: %v", err)
	}
}

func TestAcceptMakesIdenticalRetriesNoOpsAndRejectsConflicts(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	event := storeTestEvent("event-1", "red")
	accepted, err := Accept(filename, []Event{event})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(accepted, []Event{event}) {
		t.Fatalf("first accepted events = %#v", accepted)
	}
	first, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(first, []byte{'\n'})
	wantLine := `{"type":"userAction","id":"event-1","targetIds":["entry"],"actions":[{"action":"addTag","value":"red"}]}`
	if len(lines) != 3 || string(lines[1]) != wantLine || len(lines[2]) != 0 {
		t.Fatalf("durable lines = %q", lines)
	}

	accepted, err = Accept(filename, []Event{event})
	if err != nil {
		t.Fatal(err)
	}
	if len(accepted) != 0 {
		t.Fatalf("retry accepted events = %#v, want none", accepted)
	}
	afterRetry, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(afterRetry, first) {
		t.Fatalf("identical retry changed the durable file")
	}

	conflict := storeTestEvent("event-1", "blue")
	accepted, err = Accept(filename, []Event{conflict})
	if !errors.Is(err, ErrEventIDConflict) || len(accepted) != 0 {
		t.Fatalf("conflicting accept = %#v, %v", accepted, err)
	}
	afterConflict, readErr := os.ReadFile(filename)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !bytes.Equal(afterConflict, first) {
		t.Fatalf("conflicting reuse changed the durable file")
	}
}

func TestAcceptRejectsRequestDuplicatesBeforeCreatingAFile(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	event := storeTestEvent("event-1", "red")
	accepted, err := Accept(filename, []Event{event, event})
	if !errors.Is(err, ErrDuplicateEventID) || len(accepted) != 0 {
		t.Fatalf("duplicate accept = %#v, %v", accepted, err)
	}
	if _, statErr := os.Stat(filename); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("event file exists after rejected request: %v", statErr)
	}
}

func TestAcceptSerializesCrossProcessRetriesAndConflicts(t *testing.T) {
	tests := []struct {
		name          string
		events        [2]Event
		wantSuccesses int
	}{
		{
			name: "identical retries",
			events: [2]Event{
				storeTestEvent("shared", "red"),
				storeTestEvent("shared", "red"),
			},
			wantSuccesses: 2,
		},
		{
			name: "conflicting reuse",
			events: [2]Event{
				storeTestEvent("shared", "red"),
				storeTestEvent("shared", "blue"),
			},
			wantSuccesses: 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			filename := filepath.Join(directory, "events.ndjson")
			startRead, startWrite, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			commands := [2]*exec.Cmd{}
			outputs := [2]bytes.Buffer{}
			results := [2]string{}
			for index := range commands {
				results[index] = filepath.Join(directory, fmt.Sprintf("result-%d.json", index))
				commands[index] = eventStoreCommand(
					filename, "accept", []Event{test.events[index]}, results[index], startRead,
				)
				commands[index].Stderr = &outputs[index]
				if err := commands[index].Start(); err != nil {
					_ = startRead.Close()
					_ = startWrite.Close()
					for previous := 0; previous < index; previous++ {
						_ = commands[previous].Wait()
					}
					t.Fatal(err)
				}
			}
			if err := startRead.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := startWrite.Write([]byte("xx")); err != nil {
				t.Fatal(err)
			}
			if err := startWrite.Close(); err != nil {
				t.Fatal(err)
			}

			successes := 0
			acceptedCount := 0
			for index, command := range commands {
				waitErr := command.Wait()
				if waitErr != nil {
					if !strings.Contains(outputs[index].String(), ErrEventIDConflict.Error()) {
						t.Errorf("process %d failed: %v\n%s", index, waitErr, outputs[index].String())
					}
					continue
				}
				successes++
				data, readErr := os.ReadFile(results[index])
				if readErr != nil {
					t.Fatal(readErr)
				}
				var accepted []Event
				if err := json.Unmarshal(data, &accepted); err != nil {
					t.Fatal(err)
				}
				acceptedCount += len(accepted)
			}
			if successes != test.wantSuccesses || acceptedCount != 1 {
				t.Fatalf("successes = %d, accepted = %d", successes, acceptedCount)
			}
			database, err := Read(filename)
			if err != nil {
				t.Fatal(err)
			}
			if len(database.Data) != 1 || database.Data[0].ID != "shared" {
				t.Fatalf("durable events = %#v", database.Data)
			}
		})
	}
}

func withEvent(event Event, mutate func(*Event)) Event {
	mutate(&event)
	return event
}

func commentTestEvent(text string) Event {
	return Event{
		Type: "userAction", ID: "comment-1", TargetIDs: []string{"entry"},
		Actions: []Action{{Action: "comment", Value: text}},
	}
}

package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

var (
	errInjectedWrite = errors.New("injected write failure")
	errInjectedSync  = errors.New("injected sync failure")
)

type faultFile struct {
	*os.File
	writeLimit   int
	writeFailed  bool
	syncFailures int
}

func (file *faultFile) Write(data []byte) (int, error) {
	if !file.writeFailed && file.writeLimit >= 0 {
		limit := min(file.writeLimit, len(data))
		written, err := file.File.Write(data[:limit])
		file.writeFailed = true
		if err != nil {
			return written, err
		}
		return written, errInjectedWrite
	}
	return file.File.Write(data)
}

func (file *faultFile) Sync() error {
	if file.syncFailures > 0 {
		file.syncFailures--
		return errInjectedSync
	}
	return file.File.Sync()
}

func TestConcurrentFirstWritersUseOneHeader(t *testing.T) {
	const writerCount = 24
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	startRead, startWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	commands := make([]*exec.Cmd, 0, writerCount)
	outputs := make([]bytes.Buffer, writerCount)
	for index := 0; index < writerCount; index++ {
		id := fmt.Sprintf("writer-%02d", index)
		event := storeTestEvent(id, id+strings.Repeat("x", 32*1024))
		command := eventStoreCommand(filename, "append", []Event{event}, "", startRead)
		command.Stderr = &outputs[index]
		if err := command.Start(); err != nil {
			_ = startRead.Close()
			_ = startWrite.Close()
			for _, started := range commands {
				_ = started.Wait()
			}
			t.Fatal(err)
		}
		commands = append(commands, command)
	}
	if err := startRead.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := startWrite.Write(bytes.Repeat([]byte{'x'}, writerCount)); err != nil {
		t.Fatal(err)
	}
	if err := startWrite.Close(); err != nil {
		t.Fatal(err)
	}
	for index, command := range commands {
		if err := command.Wait(); err != nil {
			t.Fatalf("writer %d failed: %v\n%s", index, err, outputs[index].String())
		}
	}

	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if count := bytes.Count(raw, []byte("home-gallery/events@1.0")); count != 1 {
		t.Fatalf("header count = %d, want 1", count)
	}
	if count := bytes.Count(raw, []byte{'\n'}); count != writerCount+1 {
		t.Fatalf("line count = %d, want %d", count, writerCount+1)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(database.Data) != writerCount {
		t.Fatalf("event count = %d, want %d", len(database.Data), writerCount)
	}
	ids := make(map[string]bool, writerCount)
	for _, event := range database.Data {
		ids[event.ID] = true
	}
	for index := 0; index < writerCount; index++ {
		id := fmt.Sprintf("writer-%02d", index)
		if !ids[id] {
			t.Errorf("missing event %q", id)
		}
	}
}

func TestEventStoreProcess(t *testing.T) {
	if os.Getenv("REVERIES_EVENT_STORE_HELPER") != "1" {
		return
	}
	if os.Getenv("REVERIES_EVENT_STORE_WAIT") == "1" {
		start := os.NewFile(3, "event-store-start")
		if start == nil {
			fmt.Fprintln(os.Stderr, "missing start pipe")
			os.Exit(2)
		}
		if _, err := io.ReadFull(start, make([]byte, 1)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if err := start.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	var source []Event
	if err := json.Unmarshal([]byte(os.Getenv("REVERIES_EVENT_STORE_EVENTS")), &source); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	filename := os.Getenv("REVERIES_EVENT_STORE_FILE")
	var accepted []Event
	var err error
	switch os.Getenv("REVERIES_EVENT_STORE_OPERATION") {
	case "append":
		err = Append(filename, source)
	case "accept":
		accepted, err = Accept(filename, source)
	default:
		err = fmt.Errorf("unknown event store operation")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if result := os.Getenv("REVERIES_EVENT_STORE_RESULT"); result != "" {
		data, marshalErr := json.Marshal(accepted)
		if marshalErr != nil {
			fmt.Fprintln(os.Stderr, marshalErr)
			os.Exit(2)
		}
		if writeErr := os.WriteFile(result, data, 0o600); writeErr != nil {
			fmt.Fprintln(os.Stderr, writeErr)
			os.Exit(2)
		}
	}
}

func TestNewEventsFileFollowsTheUmask(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	filename := filepath.Join(t.TempDir(), "events.db")
	if _, err := AcceptOne(filename, storeTestEvent("event-1", "red")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("events.db mode = %v, want 0644 under umask 022", info.Mode().Perm())
	}
}

func TestAppendSurvivesProcessRestart(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	command := eventStoreCommand(
		filename, "append", []Event{storeTestEvent("child", "child")}, "", nil,
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("child append failed: %v\n%s", err, output)
	}
	parent := Event{
		Type: "userAction", ID: "parent", TargetIDs: []string{"entry"},
		Actions: []Action{{Action: "addTag", Value: "parent"}},
	}
	if err := AppendOne(filename, parent); err != nil {
		t.Fatal(err)
	}
	database, err := Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(database.Data) != 2 || database.Data[0].ID != "child" ||
		database.Data[1].ID != "parent" {
		t.Fatalf("events after restart = %#v", database.Data)
	}
}

func TestAppendFailuresRestoreReadablePrefix(t *testing.T) {
	tests := []struct {
		name          string
		writeLimit    int
		syncFailures  int
		wantErrorText string
	}{
		{name: "write", writeLimit: 7, wantErrorText: "injected write failure"},
		{name: "sync", writeLimit: -1, syncFailures: 1, wantErrorText: "injected sync failure"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "events.ndjson")
			first := Event{
				Type: "userAction", ID: "first", TargetIDs: []string{"entry"},
				Actions: []Action{{Action: "addTag", Value: "first"}},
			}
			if err := WriteAt(filename, []Event{first}, time.Unix(0, 0)); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			second := Event{
				Type: "userAction", ID: "second", TargetIDs: []string{"entry"},
				Actions: []Action{{Action: "addTag", Value: "second"}},
			}
			data, err := encodeEvents([]Event{second})
			if err != nil {
				t.Fatal(err)
			}
			opened, err := os.OpenFile(filename, os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			file := &faultFile{
				File: opened, writeLimit: test.writeLimit,
				syncFailures: test.syncFailures,
			}
			err = appendData(filename, file, int64(len(before)), data)
			if closeErr := opened.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err == nil || !strings.Contains(err.Error(), test.wantErrorText) {
				t.Fatalf("append error = %v, want %q", err, test.wantErrorText)
			}
			after, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, before) {
				t.Fatalf("file changed after failed append\ngot:  %q\nwant: %q", after, before)
			}
			database, err := Read(filename)
			if err != nil {
				t.Fatal(err)
			}
			if len(database.Data) != 1 || database.Data[0].ID != "first" {
				t.Fatalf("database after failed append = %#v", database)
			}
		})
	}
}

func TestAppendReportsUnrepairedRollbackSyncFailure(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	first := Event{Type: "userAction", ID: "first", TargetIDs: []string{}, Actions: []Action{}}
	if err := WriteAt(filename, []Event{first}, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	data, err := encodeEvents([]Event{{
		Type: "userAction", ID: "second", TargetIDs: []string{}, Actions: []Action{},
	}})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := os.OpenFile(filename, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	file := &faultFile{File: opened, writeLimit: -1, syncFailures: 2}
	err = appendData(filename, file, int64(len(before)), data)
	if closeErr := opened.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err == nil || !strings.Contains(err.Error(), "unrepaired append durability") ||
		!strings.Contains(err.Error(), filename) {
		t.Fatalf("append error = %v", err)
	}
}

func TestAppendRejectsExistingDamageWithoutChangingFile(t *testing.T) {
	header := "{\"type\":\"home-gallery/events@1.0\",\"created\":\"x\"}\n"
	valid := "{\"type\":\"userAction\",\"id\":\"first\",\"targetIds\":[],\"actions\":[]}\n"
	tests := []struct {
		name string
		data string
		want string
	}{
		{name: "malformed line", data: header + valid + "broken\n", want: ":3:"},
		{name: "truncated tail", data: header + strings.TrimSuffix(valid, "\n"), want: ":2:"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "events.ndjson")
			before := []byte(test.data)
			if err := os.WriteFile(filename, before, 0o600); err != nil {
				t.Fatal(err)
			}
			event := Event{Type: "userAction", ID: "second", TargetIDs: []string{}, Actions: []Action{}}
			err := AppendOne(filename, event)
			if err == nil || !strings.Contains(err.Error(), filename+test.want) {
				t.Fatalf("append error = %v, want location %q", err, filename+test.want)
			}
			after, readErr := os.ReadFile(filename)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if !bytes.Equal(after, before) {
				t.Fatalf("damaged input changed\ngot:  %q\nwant: %q", after, before)
			}
		})
	}
}

func eventStoreCommand(
	filename string,
	operation string,
	events []Event,
	result string,
	start *os.File,
) *exec.Cmd {
	data, err := json.Marshal(events)
	if err != nil {
		panic(err)
	}
	command := exec.Command(os.Args[0], "-test.run=^TestEventStoreProcess$")
	command.Env = append(os.Environ(),
		"REVERIES_EVENT_STORE_HELPER=1",
		"REVERIES_EVENT_STORE_FILE="+filename,
		"REVERIES_EVENT_STORE_OPERATION="+operation,
		"REVERIES_EVENT_STORE_EVENTS="+string(data),
		"REVERIES_EVENT_STORE_RESULT="+result,
	)
	if start != nil {
		command.Env = append(command.Env, "REVERIES_EVENT_STORE_WAIT=1")
		command.ExtraFiles = []*os.File{start}
	}
	return command
}

func storeTestEvent(id string, value string) Event {
	return Event{
		Type: "userAction", ID: id, TargetIDs: []string{"entry"},
		Actions: []Action{{Action: "addTag", Value: value}},
	}
}

func Write(filename string, source []Event) error {
	return WriteAt(filename, source, time.Now())
}

func WriteAt(filename string, source []Event, now time.Time) error {
	return withEventLock(filename, func() error {
		return writeAtUnlocked(filename, source, now)
	})
}

func writeAtUnlocked(filename string, source []Event, now time.Time) error {
	data, err := encodeDatabase(source, now)
	if err != nil {
		return fmt.Errorf("%s: encode events: %w", filename, err)
	}
	return replaceFile(filename, data)
}

func encodeDatabase(source []Event, now time.Time) ([]byte, error) {
	var data bytes.Buffer
	if err := writeJSONLine(&data, CreateHeaderAt(now)); err != nil {
		return nil, err
	}
	if err := writeEvents(&data, source); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

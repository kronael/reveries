package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/events"
)

func TestPushEventRejectsBadRequestsBeforePersistence(t *testing.T) {
	valid := `{"type":"userAction","id":"event-1","targetIds":["entry"],` +
		`"actions":[{"action":"addTag","value":"red"}]}`
	tests := []struct {
		name   string
		body   string
		status int
	}{
		{name: "oversized body", body: strings.Repeat("x", maxEventRequestBytes+1), status: 413},
		{name: "malformed JSON", body: "{", status: 400},
		{name: "wrong type", body: strings.Replace(valid, "userAction", "other", 1), status: 400},
		{name: "missing id", body: strings.Replace(valid, `"id":"event-1",`, "", 1), status: 400},
		{name: "missing targets", body: strings.Replace(valid, `["entry"]`, "[]", 1), status: 400},
		{name: "missing actions", body: strings.Replace(valid, `[{"action":"addTag","value":"red"}]`, "[]", 1), status: 400},
		{name: "put collection", body: strings.ReplaceAll(
			strings.Replace(valid, "addTag", "putCollection", 1), `"red"`,
			`{"id":"entry","name":"Album","kind":"album","entryIds":[]}`), status: 400},
		{name: "delete collection", body: strings.Replace(valid, "addTag", "deleteCollection", 1), status: 400},
		{name: "unknown action", body: strings.Replace(valid, "addTag", "renameTag", 1), status: 400},
		{name: "numeric target", body: strings.Replace(valid, `"entry"`, "1", 1), status: 400},
		{name: "numeric action value", body: strings.Replace(valid, `"red"`, "1", 1), status: 400},
		{name: "numeric date", body: strings.Replace(valid, `"id":"event-1"`, `"id":"event-1","date":1`, 1), status: 400},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "events.ndjson")
			gallery := newEventTestGallery(filename)
			response := pushEvent(gallery, test.body)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.status, response.Body)
			}
			if _, err := os.Stat(filename); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("event file exists after rejected request: %v", err)
			}
		})
	}
}

func TestHTTPEventsExposeExternalAndPostedDurableRecords(t *testing.T) {
	t.Run("missing file returns 404", func(t *testing.T) {
		gallery := newEventTestGallery(filepath.Join(t.TempDir(), "events.ndjson"))
		response := getEvents(gallery)
		if response.Code != http.StatusNotFound {
			t.Fatalf("GET events = %d %s", response.Code, response.Body)
		}
	})

	t.Run("external file returns its record", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "events.ndjson")
		fixture := `{"type":"home-gallery/events@1.0","created":"2026-01-02T03:04:05.000Z"}` + "\n" +
			`{"type":"userAction","id":"external-1","targetIds":["entry"],` +
			`"actions":[{"action":"addTag","value":"external"}]}` + "\n"
		if err := os.WriteFile(filename, []byte(fixture), 0o600); err != nil {
			t.Fatal(err)
		}

		response := getEvents(newEventTestGallery(filename))
		var database struct {
			Data []events.Event `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &database); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || len(database.Data) != 1 ||
			database.Data[0].ID != "external-1" ||
			len(database.Data[0].Actions) != 1 ||
			database.Data[0].Actions[0].Value != "external" {
			t.Fatalf("GET events = %d %#v", response.Code, database.Data)
		}
	})

	t.Run("POST is visible on GET and stored", func(t *testing.T) {
		filename := filepath.Join(t.TempDir(), "events.ndjson")
		gallery := newEventTestGallery(filename)
		body := `{"type":"userAction","id":"posted-1","targetIds":["entry"],` +
			`"actions":[{"action":"addTag","value":"posted"}]}`
		posted := pushEvent(gallery, body)
		if posted.Code != http.StatusCreated {
			t.Fatalf("POST event = %d %s", posted.Code, posted.Body)
		}

		stored, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(string(stored), "\n"), "\n")
		if len(lines) != 2 || lines[1] != body {
			t.Fatalf("durable event file = %q", stored)
		}

		response := getEvents(gallery)
		var database struct {
			Data []events.Event `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &database); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || len(database.Data) != 1 ||
			database.Data[0].ID != "posted-1" {
			t.Fatalf("GET after POST = %d %#v", response.Code, database.Data)
		}
	})
}

func TestPushEventPublishesOnlyTheFirstDurableAcceptance(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	gallery := newEventTestGallery(filename)
	listener := make(chan []byte, 8)
	remove := gallery.streams.add(listener)
	defer remove()
	body := `{"type":"userAction","id":"event-1","targetIds":["entry"],` +
		`"actions":[{"action":"addTag","value":"red"}]}`

	created := pushEvent(gallery, body)
	if created.Code != http.StatusCreated || created.Body.String() != body {
		t.Fatalf("first response = %d %s", created.Code, created.Body)
	}
	select {
	case message := <-listener:
		if string(message) != body {
			t.Fatalf("published event = %s", message)
		}
	default:
		t.Fatal("first durable event was not published")
	}

	retry := pushEvent(gallery, body)
	if retry.Code != http.StatusOK || retry.Body.String() != body {
		t.Fatalf("retry response = %d %s", retry.Code, retry.Body)
	}
	assertNoPublishedEvent(t, listener)

	conflictBody := strings.Replace(body, "red", "blue", 1)
	conflict := pushEvent(gallery, conflictBody)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict response = %d %s", conflict.Code, conflict.Body)
	}
	assertNoPublishedEvent(t, listener)

	database, err := events.Read(filename)
	if err != nil {
		t.Fatal(err)
	}
	if len(database.Data) != 1 || database.Data[0].Actions[0].Value != "red" {
		t.Fatalf("durable events = %#v", database.Data)
	}
}

func TestPushEventDoesNotPublishAFailedWrite(t *testing.T) {
	directory := t.TempDir()
	filename := filepath.Join(directory, "events.ndjson")
	if err := os.Mkdir(filename, 0o700); err != nil {
		t.Fatal(err)
	}
	gallery := newEventTestGallery(filename)
	listener := make(chan []byte, 8)
	remove := gallery.streams.add(listener)
	defer remove()
	body := `{"type":"userAction","id":"event-1","targetIds":["entry"],` +
		`"actions":[{"action":"addTag","value":"red"}]}`

	response := pushEvent(gallery, body)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("failed write response = %d %s", response.Code, response.Body)
	}
	assertNoPublishedEvent(t, listener)
}

func TestEventStreamUsesDefaultMessagesAndReconnectsToDurableState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery := stateTestGallery(t, []json.RawMessage{
			json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","files":[]}`),
		})
		event := events.Event{
			Type: "userAction", ID: "event-1", TargetIDs: []string{stateEntryID},
			Actions: []events.Action{{Action: "addTag", Value: "red"}},
		}
		if _, err := gallery.acceptEvent(event); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		request := httptest.NewRequest(http.MethodGet, "/api/events/stream", nil)
		request = request.WithContext(ctx)
		response := newStreamResponse()
		done := make(chan struct{})
		go func() {
			gallery.handleEventStream(response, request)
			close(done)
		}()
		synctest.Wait()

		want := "event: hello\ndata: {}\n\n" +
			"data: {\"type\":\"pong\"}\n\n" +
			"data: " + string(gallery.generationMessage("databaseReloaded")) + "\n\n"
		if body := response.body(); body != want || strings.Contains(body, "event: event") {
			t.Fatalf("initial SSE wire = %q", body)
		}
		if response.Header().Get("X-Accel-Buffering") != "no" {
			t.Fatalf("X-Accel-Buffering = %q", response.Header().Get("X-Accel-Buffering"))
		}
		message := []byte(`{"type":"userAction","id":"event-2"}`)
		gallery.streams.publish(message)
		synctest.Wait()
		want += "data: {\"type\":\"userAction\",\"id\":\"event-2\"}\n\n" +
			"data: " + string(gallery.generationMessage("generation")) + "\n\n"
		if body := response.body(); body != want || strings.Contains(body, "event: event") {
			t.Fatalf("event SSE wire = %q", body)
		}
		assertEntryTags(
			t, databaseResponse(t, gallery, ""), stateEntryID,
			[]string{"red"}, []string{"event-1"},
		)

		cancel()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("event stream did not stop")
		}
	})
}

func TestEventStreamOverflowDisconnectsTheListener(t *testing.T) {
	streams := newEventStreams()
	listener := make(chan []byte, 8)
	remove := streams.add(listener)
	defer remove()
	for index := range 9 {
		streams.publish(fmt.Appendf(nil, "event-%d", index))
	}
	streams.mutex.Lock()
	listeners := len(streams.listeners)
	streams.mutex.Unlock()
	if listeners != 0 {
		t.Fatalf("listeners after overflow = %d", listeners)
	}
	for range 8 {
		if _, open := <-listener; !open {
			t.Fatal("listener closed before queued events drained")
		}
	}
	if _, open := <-listener; open {
		t.Fatal("overflowed listener remained open")
	}
}

func TestConcurrentPushPublishesInDurableOrder(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","files":[]}`),
	})
	const count = 64
	listener := make(chan []byte, count)
	remove := gallery.streams.add(listener)
	defer remove()
	var group sync.WaitGroup
	for index := range count {
		group.Go(func() {
			body := fmt.Sprintf(
				`{"type":"userAction","id":"event-%d","targetIds":["%s"],`+
					`"actions":[{"action":"addTag","value":"tag-%d"}]}`,
				index, stateEntryID, index,
			)
			response := pushEvent(gallery, body)
			if response.Code != http.StatusCreated {
				t.Errorf("push %d = %d %s", index, response.Code, response.Body)
			}
		})
	}
	group.Wait()
	database, err := events.Read(gallery.EventsFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(database.Data) != count || len(listener) != count {
		t.Fatalf("stored = %d, published = %d", len(database.Data), len(listener))
	}
	for index, stored := range database.Data {
		var published events.Event
		if err := json.Unmarshal(<-listener, &published); err != nil {
			t.Fatal(err)
		}
		if published.ID != stored.ID {
			t.Fatalf("event %d: published %s, stored %s", index, published.ID, stored.ID)
		}
	}
}

func pushEvent(gallery *Gallery, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/events", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	gallery.handlePushEvent(response, request)
	return response
}

func getEvents(gallery *Gallery) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/api/events.json", nil)
	response := httptest.NewRecorder()
	gallery.handleEvents(response, request)
	return response
}

func newEventTestGallery(filename string) *Gallery {
	return &Gallery{
		config:      &galleryConfig{},
		errorLogger: log.New(io.Discard, "", 0),
		EventsFile:  filename,
		accessState: &access{},
		streams:     newEventStreams(),
		generation:  &galleryGeneration{header: &common.JSObject{}, trash: &galleryGeneration{}},
	}
}

func assertNoPublishedEvent(t *testing.T, listener <-chan []byte) {
	t.Helper()
	select {
	case message := <-listener:
		t.Fatalf("unexpected published event: %s", message)
	default:
	}
}

type streamResponse struct {
	mutex  sync.Mutex
	header http.Header
	status int
	data   bytes.Buffer
}

func newStreamResponse() *streamResponse {
	return &streamResponse{header: make(http.Header)}
}

func (response *streamResponse) Header() http.Header {
	return response.header
}

func (response *streamResponse) WriteHeader(status int) {
	response.mutex.Lock()
	response.status = status
	response.mutex.Unlock()
}

func (response *streamResponse) Write(data []byte) (int, error) {
	response.mutex.Lock()
	defer response.mutex.Unlock()
	return response.data.Write(data)
}

func (response *streamResponse) Flush() {}

func (response *streamResponse) body() string {
	response.mutex.Lock()
	defer response.mutex.Unlock()
	return response.data.String()
}

func TestAFilteredUserCannotTagAHiddenEntry(t *testing.T) {
	routes := newRoutes(t, usersSettings(t,
		"- {username: alice, password: '{PLAIN}secret', filter: 'id:e268dbb03b'}\n"))
	hidden := "403eb372e8727ba9a6b3509f54721a20a900dea6"
	event := `{"type":"userAction","id":"hidden-1","targetIds":["` + hidden + `"],` +
		`"actions":[{"action":"addTag","value":"x"}]}`
	request := httptest.NewRequest(http.MethodPost, "/api/events", strings.NewReader(event))
	request.RemoteAddr = remote
	request.Host = "localhost:3000"
	request.Header.Set("Content-Type", "application/json")
	for name, value := range basicHeader("alice:secret") {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Errorf("alice tagging entry %s that her filter hides: status %d, want 403", hidden, response.Code)
	}
}

func waitForBody(t *testing.T, response *streamResponse, want string) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if strings.Contains(response.body(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the stream never sent %q: %q", want, response.body())
}

func openEventStream(
	t *testing.T, gallery *Gallery, token string,
) (*streamResponse, <-chan struct{}) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/events/stream", nil)
	request.Host = "localhost:3000"
	request.RemoteAddr = remote
	request.Header.Set("Cookie", sessionCookie+"="+token)
	ctx, cancel := context.WithCancel(request.Context())
	t.Cleanup(cancel)
	response := newStreamResponse()
	routes := gallery.routes()
	done := make(chan struct{})
	go func() {
		routes.ServeHTTP(response, request.WithContext(ctx))
		close(done)
	}()
	waitForBody(t, response, "databaseReloaded")
	return response, done
}

func TestAnOpenEventStreamSurvivesAChangeToAnotherUser(t *testing.T) {
	gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
	_, rootDone := openEventStream(t, gallery, gallery.sessions.start("root"))
	_, bobDone := openEventStream(t, gallery, gallery.sessions.start("bob"))
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		users[userIndex(users, "root")].Name = "Root"
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	gallery.streams.publish([]byte(`{"type":"pong"}`))
	select {
	case <-rootDone:
	case <-time.After(2 * time.Second):
		t.Error("root's stream stayed open after root's entry changed")
	}
	select {
	case <-bobDone:
		t.Error("bob's stream ended after a change to root")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAnOpenEventStreamEndsWhenItsUsersAccessChanges(t *testing.T) {
	deleteBob := func(users []userConfig) ([]userConfig, error) {
		return slices.DeleteFunc(users, func(user userConfig) bool {
			return user.Username == "bob"
		}), nil
	}
	narrowBob := func(users []userConfig) ([]userConfig, error) {
		users[userIndex(users, "bob")].Filter = text("id:403eb372e8")
		return users, nil
	}
	cases := []struct {
		label  string
		change func(gallery *Gallery, token string) error
	}{
		{"the user is deleted", func(gallery *Gallery, _ string) error {
			return gallery.editUsers(deleteBob)
		}},
		{"the filter is narrowed", func(gallery *Gallery, _ string) error {
			return gallery.editUsers(narrowBob)
		}},
		{"the password is replaced", func(gallery *Gallery, _ string) error {
			return gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
				users[userIndex(users, "bob")].Password = "{PLAIN}other"
				return users, nil
			})
		}},
		{"the session ends", func(gallery *Gallery, token string) error {
			gallery.sessions.end(token)
			return nil
		}},
	}
	for _, test := range cases {
		gallery, _ := newUsersGallery(t, rootUsers+bobUsers)
		token := gallery.sessions.start("bob")
		response, done := openEventStream(t, gallery, token)
		gallery.streams.publish([]byte(`{"type":"pong","n":1}`))
		waitForBody(t, response, `"n":1`)
		if err := test.change(gallery, token); err != nil {
			t.Fatalf("%s: %v", test.label, err)
		}
		gallery.streams.publish([]byte(`{"type":"pong","n":2}`))
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Errorf("%s: the stream stayed open", test.label)
		}
		if strings.Contains(response.body(), `"n":2`) {
			t.Errorf("%s: the stream sent a message after the change", test.label)
		}
	}
}

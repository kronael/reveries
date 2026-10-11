package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/events"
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
		{name: "unknown action", body: strings.Replace(valid, "addTag", "renameTag", 1), status: 400},
		{name: "numeric target", body: strings.Replace(valid, `"entry"`, "1", 1), status: 400},
		{name: "numeric action value", body: strings.Replace(valid, `"red"`, "1", 1), status: 400},
		{name: "numeric date", body: strings.Replace(valid, `"id":"event-1"`, `"id":"event-1","date":1`, 1), status: 400},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "events.ndjson")
			gallery := &Gallery{EventsFile: filename, streams: newEventStreams()}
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

func TestPushEventPublishesOnlyTheFirstDurableAcceptance(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.ndjson")
	gallery := &Gallery{EventsFile: filename, streams: newEventStreams()}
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
	gallery := &Gallery{EventsFile: filename, streams: newEventStreams()}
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

func pushEvent(gallery *Gallery, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/events", bytes.NewBufferString(body))
	response := httptest.NewRecorder()
	gallery.handlePushEvent(response, request)
	return response
}

func assertNoPublishedEvent(t *testing.T, listener <-chan []byte) {
	t.Helper()
	select {
	case message := <-listener:
		t.Fatalf("unexpected published event: %s", message)
	default:
	}
}

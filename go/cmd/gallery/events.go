package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

// eventsMissingMessage is what a gallery answers with before anything has been
// tagged. The file is created by the first tag, not by the server.
const eventsMissingMessage = "Events file does not exist yet. " +
	"It will be created on the first manual tag"

// streamKeepAlive bounds how long a stream stays silent, so an idle connection
// is not dropped by anything between the browser and the server.
const streamKeepAlive = 25 * time.Second

// eventStreams holds the connected browsers, so a tag made in one is seen by
// the others.
type eventStreams struct {
	mutex     sync.Mutex
	listeners map[chan []byte]struct{}
}

func newEventStreams() *eventStreams {
	return &eventStreams{listeners: map[chan []byte]struct{}{}}
}

// add registers a listener and returns the function that removes it.
func (streams *eventStreams) add(listener chan []byte) func() {
	streams.mutex.Lock()
	streams.listeners[listener] = struct{}{}
	streams.mutex.Unlock()
	return func() {
		streams.mutex.Lock()
		delete(streams.listeners, listener)
		close(listener)
		streams.mutex.Unlock()
	}
}

// publish sends one event to every connected browser. A listener that cannot
// keep up is skipped rather than blocking the others.
func (streams *eventStreams) publish(message []byte) {
	streams.mutex.Lock()
	defer streams.mutex.Unlock()
	for listener := range streams.listeners {
		select {
		case listener <- message:
		default:
		}
	}
}

// handleEvents answers with every event the gallery has recorded.
func (gallery *Gallery) handleEvents(writer http.ResponseWriter, _ *http.Request) {
	database, err := events.Read(gallery.EventsFile)
	if errors.Is(err, os.ErrNotExist) {
		writeError(writer, http.StatusNotFound, eventsMissingMessage)
		return
	}
	if err != nil {
		writeError(writer, http.StatusInternalServerError,
			"Loading event file failed. See server logs")
		return
	}

	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(writer).Encode(database)
}

// handlePushEvent records one event and tells every connected browser.
func (gallery *Gallery) handlePushEvent(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(io.LimitReader(request.Body, 1<<20))
	if err != nil {
		writeError(writer, http.StatusBadRequest, "Could not read the event")
		return
	}

	var event events.Event
	if err := json.Unmarshal(body, &event); err != nil {
		writeError(writer, http.StatusBadRequest, "Could not parse the event")
		return
	}
	if event.ID == "" || len(event.TargetIDs) == 0 {
		writeError(writer, http.StatusBadRequest, "Event needs an id and targets")
		return
	}

	// The append is serialized, so two browsers tagging at once cannot
	// interleave their writes into the same line.
	gallery.eventMutex.Lock()
	err = events.AppendOne(gallery.EventsFile, event)
	gallery.eventMutex.Unlock()
	if err != nil {
		writeError(writer, http.StatusInternalServerError,
			"Could not write the event. See server logs")
		return
	}

	gallery.streams.publish(body)
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusCreated)
	_, _ = writer.Write(body)
}

// handleEventStream keeps a browser informed of events as they are recorded.
func (gallery *Gallery) handleEventStream(writer http.ResponseWriter, request *http.Request) {
	flusher, canFlush := writer.(http.Flusher)
	if !canFlush {
		writeError(writer, http.StatusInternalServerError, "Streaming is not supported")
		return
	}

	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-store, no-cache")
	writer.Header().Set("X-Accel-Buffering", "no")
	writer.Header().Set("Connection", "keep-alive")
	writer.WriteHeader(http.StatusOK)

	listener := make(chan []byte, 8)
	remove := gallery.streams.add(listener)
	defer remove()

	// The stream announces itself so the browser knows it is connected rather
	// than waiting on a socket that may never speak.
	fmt.Fprint(writer, "event: hello\ndata: {}\n\n")
	flusher.Flush()

	keepAlive := time.NewTicker(streamKeepAlive)
	defer keepAlive.Stop()

	for {
		select {
		case <-request.Context().Done():
			return
		case message, open := <-listener:
			if !open {
				return
			}
			fmt.Fprintf(writer, "event: event\ndata: %s\n\n", message)
			flusher.Flush()
		case <-keepAlive.C:
			fmt.Fprint(writer, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}

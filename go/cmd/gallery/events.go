package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

const eventsMissingMessage = "Events file does not exist yet. " +
	"It will be created on the first manual tag"

const (
	maxEventRequestBytes = 1 << 20
	streamKeepAlive      = 25 * time.Second
)

type eventStreams struct {
	mutex     sync.Mutex
	listeners map[chan []byte]struct{}
}

func newEventStreams() *eventStreams {
	return &eventStreams{listeners: map[chan []byte]struct{}{}}
}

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

func (gallery *Gallery) handlePushEvent(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(
		writer, request.Body, maxEventRequestBytes,
	))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(writer, http.StatusRequestEntityTooLarge, "Event is too large")
			return
		}
		writeError(writer, http.StatusBadRequest, "Could not read the event")
		return
	}

	var event events.Event
	if err := json.Unmarshal(body, &event); err != nil {
		writeError(writer, http.StatusBadRequest, "Could not parse the event")
		return
	}
	if err := events.Validate(event); err != nil {
		message := strings.TrimPrefix(err.Error(), events.ErrInvalidEvent.Error()+": ")
		writeError(writer, http.StatusBadRequest, "Invalid event: "+message)
		return
	}
	message, err := json.Marshal(event)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "Could not encode the event")
		return
	}
	accepted, err := events.AcceptOne(gallery.EventsFile, event)
	if errors.Is(err, events.ErrEventIDConflict) {
		writeError(writer, http.StatusConflict, "Event id conflicts with stored event")
		return
	}
	if err != nil {
		writeError(writer, http.StatusInternalServerError,
			"Could not write the event. See server logs")
		return
	}

	if accepted {
		gallery.streams.publish(message)
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	if accepted {
		writer.WriteHeader(http.StatusCreated)
	} else {
		writer.WriteHeader(http.StatusOK)
	}
	_, _ = writer.Write(message)
}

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

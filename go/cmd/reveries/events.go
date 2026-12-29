package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/server"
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
	closed    bool
}

func newEventStreams() *eventStreams {
	return &eventStreams{listeners: map[chan []byte]struct{}{}}
}

func (streams *eventStreams) add(listener chan []byte) func() {
	streams.mutex.Lock()
	if streams.closed {
		close(listener)
		streams.mutex.Unlock()
		return func() {}
	}
	streams.listeners[listener] = struct{}{}
	streams.mutex.Unlock()
	return func() {
		streams.mutex.Lock()
		if _, found := streams.listeners[listener]; !found {
			streams.mutex.Unlock()
			return
		}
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
			delete(streams.listeners, listener)
			close(listener)
		}
	}
}

func (streams *eventStreams) close() {
	streams.mutex.Lock()
	defer streams.mutex.Unlock()
	if streams.closed {
		return
	}
	streams.closed = true
	for listener := range streams.listeners {
		delete(streams.listeners, listener)
		close(listener)
	}
}

func (gallery *Gallery) handleEvents(writer http.ResponseWriter, request *http.Request) {
	database, err := events.Read(gallery.EventsFile)
	if errors.Is(err, os.ErrNotExist) || isEmptyFile(gallery.EventsFile) {
		writeError(writer, http.StatusNotFound, eventsMissingMessage)
		return
	}
	if err != nil {
		writeError(writer, http.StatusInternalServerError,
			"Loading event file failed. See server logs")
		return
	}

	user, _ := gallery.requestUser(request)
	database.Data = slices.DeleteFunc(database.Data, func(event events.Event) bool {
		return isPersonMergeEvent(event) || !user.canShowEvent(event)
	})
	if gallery.accessFor(request).gated {
		var ids []string
		for _, event := range database.Data {
			ids = append(ids, event.TargetIDs...)
		}
		shown, err := gallery.visibility(request, gallery.snapshot(), ids)
		if err != nil {
			writeError(writer, http.StatusInternalServerError, "Could not check access")
			return
		}
		database.Data = slices.DeleteFunc(database.Data, func(event events.Event) bool {
			return !everyShown(shown, event.TargetIDs)
		})
	}

	if gallery.isShareUser(request) {
		database.Data = slices.DeleteFunc(database.Data, events.Event.IsComment)
	}

	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(writer).Encode(database)
}

func (gallery *Gallery) handlePushEvent(writer http.ResponseWriter, request *http.Request) {
	if gallery.isShareUser(request) {
		writeError(writer, http.StatusForbidden, "This link only shows photos. It cannot change tags or comments.")
		return
	}
	mediaType, _, _ := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		writeError(writer, http.StatusUnsupportedMediaType,
			"Event must be application/json")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(
		writer, request.Body, maxEventRequestBytes,
	))
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			writeError(writer, http.StatusRequestEntityTooLarge, "Too many photos at once. Select fewer and try again.")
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
	user, found := gallery.requestUser(request)
	isComment := event.IsComment()
	for _, action := range event.Actions {
		owner := tagOwner(action.Value)
		if !isComment && owner != "" && (!found || user.Username != owner) {
			writeError(writer, http.StatusForbidden,
				"Only "+owner+" may change the tag "+action.Value)
			return
		}
	}
	shown, err := gallery.visibility(request, gallery.snapshot(), event.TargetIDs)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not check access")
		return
	}
	if !everyShown(shown, event.TargetIDs) {
		writeError(writer, http.StatusForbidden, "You can no longer see one of these photos. Reload the page.")
		return
	}
	if isComment {
		event = commentEvent(event, user.Username)
		if status, message := gallery.removalError(event); status != 0 {
			writeError(writer, status, message)
			return
		}
	}
	message, err := json.Marshal(event)
	if err != nil {
		writeError(writer, http.StatusBadRequest, "Could not encode the event")
		return
	}
	accepted, err := gallery.acceptEvent(event)
	if errors.Is(err, events.ErrEventIDConflict) {
		writeError(writer, http.StatusConflict, "Event id conflicts with stored event")
		return
	}
	if err != nil {
		gallery.errorf("Failed to write an event: %s", err)
		writeError(writer, http.StatusInternalServerError,
			"The change was not saved. Try again.")
		return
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
	writer.Header().Set("Content-Encoding", "none")
	writer.Header().Set("X-Accel-Buffering", "no")
	writer.Header().Set("Connection", "keep-alive")
	writer.WriteHeader(http.StatusOK)

	admitted, username := gallery.accessFor(request), gallery.sessionUser(request)
	listener := make(chan []byte, 8)
	remove := gallery.streams.add(listener)
	defer remove()

	if _, err := fmt.Fprint(writer, "event: hello\ndata: {}\n\n"); err != nil {
		return
	}
	if !writeStreamMessage(writer, []byte(`{"type":"pong"}`)) {
		return
	}
	if !writeStreamMessage(writer, gallery.generationMessage("databaseReloaded")) {
		return
	}
	flusher.Flush()

	keepAlive := time.NewTicker(streamKeepAlive)
	defer keepAlive.Stop()

	for {
		select {
		case <-request.Context().Done():
			return
		case message, open := <-listener:
			if !open || gallery.isStreamStale(request, admitted, username) {
				return
			}
			shown, err := gallery.streamVisible(request, message)
			if err != nil {
				return
			}
			if !shown {
				continue
			}
			if !writeStreamMessage(writer, message) {
				return
			}
			// A tag makes a new generation. The tab, which refreshes for the tag,
			// learns the number that goes with it.
			if !bytes.HasPrefix(message, []byte(`{"type":"server"`)) &&
				!writeStreamMessage(writer, gallery.generationMessage("generation")) {
				return
			}
			flusher.Flush()
		case <-keepAlive.C:
			if gallery.isStreamStale(request, admitted, username) {
				return
			}
			if _, err := fmt.Fprint(writer, ": keep-alive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (gallery *Gallery) isStreamStale(
	request *http.Request, admitted *access, username string,
) bool {
	if gallery.sessionUser(request) != username {
		return true
	}
	current := gallery.access()
	if current.gated != admitted.gated {
		return true
	}
	name := server.RequestUser(request.Context())
	return !reflect.DeepEqual(
		userNamed(admitted.users, name), userNamed(current.users, name),
	)
}

func userNamed(users []userConfig, name string) *userConfig {
	index := userIndex(users, name)
	if index < 0 {
		return nil
	}
	return &users[index]
}

func (gallery *Gallery) streamVisible(request *http.Request, message []byte) (bool, error) {
	var event events.Event
	if json.Unmarshal(message, &event) != nil || len(event.TargetIDs) == 0 {
		return true, nil
	}
	user, _ := gallery.requestUser(request)
	if event.IsComment() && user.Share != "" || !user.canShowEvent(event) {
		return false, nil
	}
	shown, err := gallery.visibility(request, gallery.snapshot(), event.TargetIDs)
	if err != nil {
		return false, err
	}
	return everyShown(shown, event.TargetIDs), nil
}

func (gallery *Gallery) publishGeneration() {
	gallery.streams.publish(gallery.generationMessage("databaseReloaded"))
}

func (gallery *Gallery) generationMessage(action string) []byte {
	return fmt.Appendf(nil, `{"type":"server","action":%q,"generation":%d}`, action, gallery.contentNumber())
}

// contentNumber changes with what a list may show: the catalogue and the
// accounts.
func (gallery *Gallery) contentNumber() int64 {
	var number int64
	if current := gallery.access(); current != nil {
		number = current.built
	}
	if generation := gallery.snapshot(); generation != nil {
		number = max(number, generation.number)
	}
	return number
}

func writeStreamMessage(writer io.Writer, message []byte) bool {
	_, err := fmt.Fprintf(writer, "data: %s\n\n", message)
	return err == nil
}

func commentEvent(event events.Event, username string) events.Event {
	date := event.Date
	if date == nil {
		now := common.ISOTime(time.Now())
		date = &now
	}
	action := event.Actions[0]
	if action.Action == "comment" {
		action.Value = strings.TrimSpace(action.Value)
	}
	return events.Event{
		Type: event.Type, ID: event.ID, Date: date, TargetIDs: event.TargetIDs,
		Actions: []events.Action{action}, User: username,
	}
}

func (gallery *Gallery) removalError(event events.Event) (int, string) {
	action := event.Actions[0]
	if action.Action != "removeComment" {
		return 0, ""
	}
	for _, comment := range events.Comments(gallery.snapshot().events)[event.TargetIDs[0]] {
		if comment.ID != action.Value {
			continue
		}
		if event.User == "" || comment.User != event.User {
			return http.StatusForbidden, "Only the person who wrote a comment can delete it."
		}
		return 0, ""
	}
	return http.StatusNotFound, "This comment is deleted already."
}

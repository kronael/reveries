package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

func (gallery *Gallery) registerCollections(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/collections.json", gallery.handleCollections)
	mux.HandleFunc("GET /api/collections/{id}", gallery.handleCollection)
	mux.HandleFunc("PUT /api/collections/{id}", gallery.handlePutCollection)
	mux.HandleFunc("DELETE /api/collections/{id}", gallery.handleDeleteCollection)
}

func (gallery *Gallery) collections() []events.Collection {
	gallery.stateMutex.RLock()
	defer gallery.stateMutex.RUnlock()
	result := make([]events.Collection, 0)
	if gallery.generation == nil {
		return result
	}
	for _, collection := range gallery.generation.collections {
		collection.EntryIDs = append([]string{}, collection.EntryIDs...)
		result = append(result, collection)
	}
	return result
}

func (gallery *Gallery) handleCollections(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, gallery.collections())
}

func (gallery *Gallery) handleCollection(writer http.ResponseWriter, request *http.Request) {
	for _, collection := range gallery.collections() {
		if collection.ID == request.PathValue("id") {
			writeJSON(writer, http.StatusOK, collection)
			return
		}
	}
	writeError(writer, http.StatusNotFound, "Collection not found")
}

func (gallery *Gallery) handlePutCollection(writer http.ResponseWriter, request *http.Request) {
	var collection events.Collection
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxEventRequestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&collection); err != nil {
		writeCollectionError(writer, err)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("trailing JSON")
		}
		writeCollectionError(writer, err)
		return
	}
	if collection.ID != request.PathValue("id") {
		writeError(writer, http.StatusBadRequest, "Collection target differs from id")
		return
	}
	action := events.Action{Action: "putCollection", Collection: &collection}
	if !gallery.acceptCollection(writer, collection.ID, action) {
		return
	}
	writeJSON(writer, http.StatusOK, collection)
}

func (gallery *Gallery) handleDeleteCollection(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	action := events.Action{Action: "deleteCollection", Value: id}
	if !gallery.acceptCollection(writer, id, action) {
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"id": id})
}

func (gallery *Gallery) acceptCollection(writer http.ResponseWriter, id string, action events.Action) bool {
	date := time.Now().UTC().Format(time.RFC3339Nano)
	event := events.Event{
		Type: "userAction", ID: rand.Text(), Date: &date,
		TargetIDs: []string{id}, Actions: []events.Action{action},
	}
	if err := events.Validate(event); err != nil {
		writeCollectionError(writer, err)
		return false
	}
	if _, err := gallery.acceptEvent(event); err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not write collection event")
		return false
	}
	return true
}

func writeCollectionError(writer http.ResponseWriter, err error) {
	if _, found := errors.AsType[*http.MaxBytesError](err); found {
		writeError(writer, http.StatusRequestEntityTooLarge, "Collection is too large")
		return
	}
	writeError(writer, http.StatusBadRequest, "Invalid collection: "+err.Error())
}

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/events"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

func TestTreeHTTPRebuildsAfterTagProjectionAndRejectsStaleHashes(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","date":"2026-02-01","type":"image","files":[{"filename":"recent.jpg"}]}`),
	})
	root := getTreeObject(t, gallery, "root.json", http.StatusOK)
	firstHash := root.Hash
	getTreeObject(t, gallery, root.Data[0].Hash, http.StatusOK)
	getTreeObject(t, gallery, "unknown.json", http.StatusNotFound)
	event := events.Event{
		Type: "userAction", ID: "event-1", TargetIDs: []string{stateEntryID},
		Actions: []events.Action{{Action: "addTag", Value: "red"}},
	}
	if _, err := gallery.acceptEvent(event); err != nil {
		t.Fatal(err)
	}
	root = getTreeObject(t, gallery, "root.json", http.StatusOK)
	if root.Hash == firstHash {
		t.Fatal("tag change did not invalidate tree root")
	}
	getTreeObject(t, gallery, firstHash, http.StatusNotFound)
	year := getTreeObject(t, gallery, root.Data[0].Hash, http.StatusOK)
	month := getTreeObject(t, gallery, year.Data[0].Hash, http.StatusOK)
	var entry struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(month.Data[0].Data, &entry); err != nil {
		t.Fatal(err)
	}
	if len(entry.Tags) != 1 || entry.Tags[0] != "red" {
		t.Fatalf("tree tags = %#v", entry.Tags)
	}
}

func TestTreeObjectsCannotCrossUserProjections(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","date":"2026-02-01","tags":["public"],"files":[{"filename":"public.jpg"}]}`),
		json.RawMessage(`{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","hash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","date":"2026-01-01","tags":["private"],"files":[{"filename":"private.jpg"}]}`),
	})
	filter := "tag:public"
	gallery.config.Server.Auth = &authConfig{Public: &publicAuthConfig{Filter: &filter}}
	var err error
	gallery.queries, err = server.NewQueryExecutor(server.QuerySettings{
		PublicFilter: &filter,
	}, gallery.logf)
	if err != nil {
		t.Fatal(err)
	}
	_, allObjects, err := server.BuildTree(gallery.loadedEntries(), 3, 4, 2026)
	if err != nil {
		t.Fatal(err)
	}
	for hash, object := range allObjects {
		for _, child := range object.Data {
			if child.Name == "private.jpg" {
				getTreeObject(t, gallery, hash, http.StatusNotFound)
			}
		}
	}
	root := getTreeObject(t, gallery, "root", http.StatusOK)
	year := getTreeObject(t, gallery, root.Data[0].Hash, http.StatusOK)
	if len(year.Data) != 1 || year.Data[0].Name != "2026/02" {
		t.Fatalf("public tree children = %#v", year.Data)
	}
}

func getTreeObject(t *testing.T, gallery *Gallery, hash string, status int) server.TreeObject {
	t.Helper()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/database/tree/"+hash, nil)
	gallery.routes().ServeHTTP(response, request)
	if response.Code != status || response.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("tree %s = %d %s", hash, response.Code, response.Body)
	}
	var object server.TreeObject
	if err := json.Unmarshal(response.Body.Bytes(), &object); err != nil {
		t.Fatal(err)
	}
	return object
}

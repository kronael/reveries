package server

import (
	"encoding/json"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

func TestTreePreservesWireHashesAndGroupsOnlyOlderMonths(t *testing.T) {
	entries := []*query.Entry{
		decodeTreeEntry(t, `{"id":"recent","hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","date":"2026-02-01","files":[{"filename":"recent.jpg"}]}`),
		decodeTreeEntry(t, `{"id":"old","hash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","date":"2020-02-01","files":[{"filename":"old.jpg"}]}`),
	}
	root, objects, err := BuildTree(entries, 3, 4, 2026)
	if err != nil {
		t.Fatal(err)
	}
	if root != "bb35197c7e69d1e0a05e66586d36bf7425861836" || len(objects) != 5 {
		t.Fatalf("root = %s, objects = %d", root, len(objects))
	}
	for _, test := range []struct {
		hash string
		want string
	}{
		{"bb35197c7e69d1e0a05e66586d36bf7425861836", `{"type":"home-gallery/database-tree@2.0","hash":"bb35197c7e69d1e0a05e66586d36bf7425861836","data":[{"type":"tree","name":"2026","hash":"a33f178cb1bf7338ed21a9017292168b64d57490"},{"type":"tree","name":"2020","hash":"b664d489fc83d4b52fddea00a8b3cb6605ec6a6d"}]}`},
		{"c6a038052e2c3ebbf7477d637e99b68f983754c1", `{"type":"home-gallery/database-tree@2.0","hash":"c6a038052e2c3ebbf7477d637e99b68f983754c1","data":[{"type":"entry","name":"recent.jpg","hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","data":{"id":"recent","hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","date":"2026-02-01","files":[{"filename":"recent.jpg"}]}}]}`},
		{"b664d489fc83d4b52fddea00a8b3cb6605ec6a6d", `{"type":"home-gallery/database-tree@2.0","hash":"b664d489fc83d4b52fddea00a8b3cb6605ec6a6d","data":[{"type":"tree","name":"2020/03","hash":"bcf50e56f07da370e2f9928ea797e1699d4bb2dc"}]}`},
	} {
		data, err := json.Marshal(objects[test.hash])
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != test.want {
			t.Fatalf("object %s = %s", test.hash, data)
		}
	}
}

func TestEmptyTreeAndInvalidEntries(t *testing.T) {
	root, objects, err := BuildTree(nil, 3, 4, 2026)
	if err != nil || root != "da39a3ee5e6b4b0d3255bfef95601890afd80709" ||
		len(objects[root].Data) != 0 {
		t.Fatalf("empty root = %s, objects = %#v, error = %v", root, objects, err)
	}
	for _, raw := range []string{
		`{"date":"2026-00-01"}`,
		`{"date":"2026-13-01"}`,
		`{"date":"xxxx-01-01"}`,
		`{"date":"2026-01-01","files":[]}`,
		`{"date":"2026-01-01","files":[{"filename":"photo.jpg"}]}`,
	} {
		if _, _, err := BuildTree([]*query.Entry{decodeTreeEntry(t, raw)}, 3, 4, 2026); err == nil {
			t.Fatalf("invalid entry accepted: %s", raw)
		}
	}
	for _, group := range []int{-1, 0, 13} {
		if _, _, err := BuildTree(nil, group, 4, 2026); err == nil {
			t.Fatalf("invalid grouping %d accepted", group)
		}
	}
}

func decodeTreeEntry(t *testing.T, raw string) *query.Entry {
	t.Helper()
	entry, err := query.DecodeEntry(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

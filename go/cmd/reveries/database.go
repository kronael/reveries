package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

func readDatabase(file string) (*common.JSObject, []*query.Entry, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, nil, fmt.Errorf("open database %s: %w", file, err)
	}
	defer handle.Close()

	reader, err := gzip.NewReader(handle)
	if err != nil {
		return nil, nil, fmt.Errorf("read database %s: %w", file, err)
	}
	defer reader.Close()

	decoder := json.NewDecoder(reader)
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, nil, fmt.Errorf("parse database %s: not an object", file)
	}

	header := &common.JSObject{}
	entries := []*query.Entry{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, nil, fmt.Errorf("parse database %s: %w", file, err)
		}
		name, isName := token.(string)
		if !isName {
			return nil, nil, fmt.Errorf("parse database %s: bad key", file)
		}

		if name == "data" {
			var raw []json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				return nil, nil, fmt.Errorf("parse database %s data: %w", file, err)
			}
			entries = make([]*query.Entry, len(raw))
			for index, data := range raw {
				entry, err := query.DecodeEntry(data)
				if err != nil {
					return nil, nil, fmt.Errorf(
						"parse database %s entry %d: %w", file, index, err,
					)
				}
				entries[index] = entry
			}
			continue
		}

		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, nil, fmt.Errorf("parse database %s %s: %w", file, name, err)
		}
		header.Properties = append(
			header.Properties, common.Property{Name: name, Value: value},
		)
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, nil, fmt.Errorf("parse database %s: incomplete object", file)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, nil, fmt.Errorf("parse database %s: trailing JSON", file)
		}
		return nil, nil, fmt.Errorf("parse database %s: %w", file, err)
	}
	return header, entries, nil
}

func (gallery *Gallery) handleDatabase(writer http.ResponseWriter, request *http.Request) {
	generation := gallery.snapshot()

	if generation == nil || generation.header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}

	text, display, err := server.RequestQueryText(request.URL.Query())
	var selected []*query.Entry
	if err == nil {
		selected, err = gallery.query(request, generation.entries, text)
	}
	if err != nil {
		gallery.logf("Failed to filter database with query %q: %s",
			display, server.ErrorChain(err))
		writeError(writer, http.StatusBadRequest,
			"Failed to filter database with query '"+display+"': "+common.JSError(err))
		return
	}
	entries := rawEntries(selected)

	params := request.URL.Query()
	offset := queryParam(params, "offset")
	limit := queryParam(params, "limit")

	paginated := server.DatabasePaginated(offset, limit)
	page := server.DatabasePage{}
	if paginated {
		page = server.DatabasePageOf(offset, limit, float64(len(entries)))
		entries = server.SliceEntries(entries, page)
	}

	body := server.DatabaseResponseBody(generation.header, entries, page, paginated)
	rendered, err := json.Marshal(body)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render the database")
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store, no-cache")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(rendered)
}

func queryParam(query url.Values, name string) any {
	if !query.Has(name) {
		return nil
	}
	return query.Get(name)
}

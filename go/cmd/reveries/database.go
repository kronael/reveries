package main

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

// entrySum names an entry by the bytes it is stored as.
type entrySum [sha256.Size]byte

// loadDatabase takes each entry that is stored unchanged from known, so a
// reload holds the library once and decodes only what changed. The sums it
// returns are known to the next read.
func loadDatabase(file string, known map[entrySum]*query.Entry) (
	*common.JSObject, []*query.Entry, map[entrySum]*query.Entry, error,
) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open database %s: %w", file, err)
	}
	defer handle.Close()

	reader, err := gzip.NewReader(handle)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("read database %s: %w", file, err)
	}
	defer reader.Close()

	decoder := json.NewDecoder(reader)
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, nil, nil, fmt.Errorf("parse database %s: not an object", file)
	}

	header := &common.JSObject{}
	entries := []*query.Entry{}
	sums := map[entrySum]*query.Entry{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, nil, nil, fmt.Errorf("parse database %s: %w", file, err)
		}
		name, isName := token.(string)
		if !isName {
			return nil, nil, nil, fmt.Errorf("parse database %s: bad key", file)
		}

		if name == "data" {
			token, err := decoder.Token()
			if err == nil && token == nil {
				continue // null
			}
			if err != nil || token != json.Delim('[') {
				return nil, nil, nil, fmt.Errorf("parse database %s data: not a list", file)
			}
			// One entry at a time: the text of the whole list does not fit in memory.
			for decoder.More() {
				var raw json.RawMessage
				if err := decoder.Decode(&raw); err != nil {
					return nil, nil, nil, fmt.Errorf("parse database %s data: %w", file, err)
				}
				sum := entrySum(sha256.Sum256(raw))
				entry := known[sum]
				if entry == nil {
					if entry, err = query.DecodeEntry(raw); err != nil {
						return nil, nil, nil, fmt.Errorf(
							"parse database %s entry %d: %w", file, len(entries), err,
						)
					}
				}
				sums[sum] = entry
				entries = append(entries, entry)
			}
			if _, err := decoder.Token(); err != nil {
				return nil, nil, nil, fmt.Errorf("parse database %s data: %w", file, err)
			}
			continue
		}

		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, nil, nil, fmt.Errorf("parse database %s %s: %w", file, name, err)
		}
		header.Properties = append(
			header.Properties, common.Property{Name: name, Value: value},
		)
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, nil, nil, fmt.Errorf("parse database %s: incomplete object", file)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, nil, nil, fmt.Errorf("parse database %s: trailing JSON", file)
		}
		return nil, nil, nil, fmt.Errorf("parse database %s: %w", file, err)
	}
	return header, entries, sums, nil
}

// shownEntry is the raw entry. A limited user gets it without the tags they may
// not see and without the events behind it, which name photos that the filter
// hides.
func shownEntry(entry *query.Entry, user *userConfig) (json.RawMessage, error) {
	if !user.isLimited() {
		return entry.Raw(), nil
	}
	tags := slices.DeleteFunc(stringValues(entry.Fields["tags"]), func(tag string) bool { return !user.canShowTag(tag) })
	if len(tags) == 0 {
		return entry.RawWith(nil, "appliedEventIds", "tags")
	}
	return entry.RawWith(map[string]any{"tags": tags}, "appliedEventIds")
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
	} else {
		err = errors.Unwrap(err)
	}
	if err != nil {
		// The message names the query, so a parse error must not name it again.
		var unread *query.ParseError
		if errors.As(err, &unread) {
			err = unread
		}
		display = query.Excerpt(display, 100)
		gallery.logf("Failed to filter database with query %q: %s",
			display, server.ErrorChain(err))
		writeError(writer, http.StatusBadRequest,
			"Failed to filter database with query '"+display+"': Error: "+err.Error())
		return
	}
	params := request.URL.Query()
	_, hasOffset := params["offset"]
	_, hasLimit := params["limit"]
	paginated := hasOffset || hasLimit
	offset, limit := 0, len(selected)
	if paginated {
		if offset, err = pageParameter(params, "offset", 0, 0, 0); err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
		if limit, err = pageParameter(params, "limit", len(selected), 1, 0); err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
		start := min(offset, len(selected))
		end := start + min(limit, len(selected)-start)
		selected = selected[start:end]
	}

	user, _ := gallery.requestUser(request)
	body := server.DatabaseResponseBody(generation.header, nil, offset, limit, paginated)
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store, no-cache")
	writer.WriteHeader(http.StatusOK)
	render := func(entry *query.Entry) (json.RawMessage, error) { return shownEntry(entry, &user) }
	if request.Context().Value(withoutVectors{}) != nil {
		render = func(entry *query.Entry) (json.RawMessage, error) {
			raw, err := shownEntry(entry, &user)
			if err != nil {
				return nil, err
			}
			return mcpSearchEntry(raw)
		}
	}
	// The answer has started: one that breaks off is not JSON.
	if err := writeDatabaseAnswer(writer, body, selected, render); err != nil {
		gallery.errorf("Could not send the database: %s", err)
	}
}

// writeDatabaseAnswer writes one entry at a time: the text of a whole library
// does not fit in memory.
func writeDatabaseAnswer(writer io.Writer, body *common.JSObject, entries []*query.Entry,
	render func(*query.Entry) (json.RawMessage, error),
) error {
	answer := bufio.NewWriter(writer)
	encode := func(before string, value any) error {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		_, _ = answer.WriteString(before)
		_, err = answer.Write(data)
		return err
	}
	separator := "{"
	for _, property := range body.Properties {
		if err := encode(separator, property.Name); err != nil {
			return err
		}
		separator = ","
		if property.Name != "data" {
			if err := encode(":", property.Value); err != nil {
				return err
			}
			continue
		}
		_, _ = answer.WriteString(":[")
		before := ""
		for _, entry := range entries {
			raw, err := render(entry)
			if err != nil {
				return err
			}
			if err := encode(before, raw); err != nil {
				return err
			}
			before = ","
		}
		_, _ = answer.WriteString("]")
	}
	_, _ = answer.WriteString("}")
	// Flush reports the first failed write.
	return answer.Flush()
}

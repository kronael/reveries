package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

type eventsRequest struct {
	Operation string             `json:"operation"`
	EpochMS   int64              `json:"epochMS"`
	Type      string             `json:"type"`
	Entries   []*events.Taggable `json:"entries"`
	Events    []events.Event     `json:"events"`
	Append    []events.Event     `json:"append"`
	Raw       string             `json:"raw"`
}

func handleEvents(decoder *json.Decoder) (any, error) {
	var request eventsRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode events request: %w", err)
	}
	switch request.Operation {
	case "header":
		return events.CreateHeaderAt(time.UnixMilli(request.EpochMS)), nil
	case "compatible":
		return map[string]bool{
			"compatible": events.IsEventTypeCompatible(request.Type),
		}, nil
	case "apply":
		changed := events.Apply(request.Entries, request.Events)
		return map[string]any{"changed": changed, "entries": request.Entries}, nil
	case "file":
		return handleEventsFile(request)
	case "read":
		return handleEventsRead(request.Raw)
	case "merge":
		return handleEventsMerge(request)
	case "mergeRaw":
		return handleEventsMergeRaw(request)
	default:
		return nil, fmt.Errorf("unknown events operation %q", request.Operation)
	}
}

func handleEventsMerge(request eventsRequest) (any, error) {
	directory, err := os.MkdirTemp("", "reveries-events-merge-")
	if err != nil {
		return nil, err
	}
	filename := filepath.Join(directory, "events.ndjson")
	defer func() {
		_ = os.Remove(filename)
		_ = os.Remove(directory)
	}()
	if err := events.WriteAt(
		filename,
		request.Events,
		time.UnixMilli(request.EpochMS),
	); err != nil {
		return nil, err
	}
	unique, err := events.MergeAt(
		filename,
		request.Append,
		time.UnixMilli(request.EpochMS),
	)
	if err != nil {
		return nil, err
	}
	database, err := events.Read(filename)
	if err != nil {
		return nil, err
	}
	uniqueWire := map[string]any{"kind": "value", "value": unique}
	if unique == nil {
		uniqueWire = map[string]any{"kind": "undefined"}
	}
	return map[string]any{"unique": uniqueWire, "events": database.Data}, nil
}

func handleEventsMergeRaw(request eventsRequest) (any, error) {
	directory, err := os.MkdirTemp("", "reveries-events-merge-raw-")
	if err != nil {
		return nil, err
	}
	filename := filepath.Join(directory, "events.ndjson")
	defer func() {
		_ = os.Remove(filename)
		_ = os.Remove(directory)
	}()
	if err := os.WriteFile(filename, []byte(request.Raw), 0o600); err != nil {
		return nil, err
	}
	if _, err := events.MergeAt(
		filename,
		request.Append,
		time.UnixMilli(request.EpochMS),
	); err != nil {
		return map[string]any{"error": err.Error()}, nil
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": string(data)}, nil
}

func handleEventsFile(request eventsRequest) (any, error) {
	directory, err := os.MkdirTemp("", "reveries-events-")
	if err != nil {
		return nil, err
	}
	filename := filepath.Join(directory, "events.ndjson")
	defer func() {
		_ = os.Remove(filename)
		_ = os.Remove(directory)
	}()
	if err := events.WriteAt(
		filename,
		request.Events,
		time.UnixMilli(request.EpochMS),
	); err != nil {
		return nil, err
	}
	if err := events.Append(filename, request.Append); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	database, err := events.Read(filename)
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": string(data), "database": database}, nil
}

func handleEventsRead(raw string) (any, error) {
	directory, err := os.MkdirTemp("", "reveries-events-read-")
	if err != nil {
		return nil, err
	}
	filename := filepath.Join(directory, "events.ndjson")
	defer func() {
		_ = os.Remove(filename)
		_ = os.Remove(directory)
	}()
	if err := os.WriteFile(filename, []byte(raw), 0o600); err != nil {
		return nil, err
	}
	database, err := events.Read(filename)
	if err != nil {
		var jsonError events.JSONError
		if errors.As(err, &jsonError) {
			return map[string]any{"error": jsonError.JSONMessage()}, nil
		}
		return map[string]any{"error": err.Error()}, nil
	}
	return map[string]any{"database": database}, nil
}

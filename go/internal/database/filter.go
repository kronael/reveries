package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

// FilterOptions selects entries retained in a database rewrite.
type FilterOptions struct {
	DatabaseFile string
	EventsFile   string
	Query        string
	Keep         bool
	DryRun       bool
	Now          func() time.Time
}

// FilterResult reports a database rewrite without hiding dry-run counts.
type FilterResult struct{ Before, After int }

// Filter rewrites a database by retaining or removing query matches.
func Filter(ctx context.Context, options FilterOptions) (FilterResult, error) {
	data, err := readCompressed(options.DatabaseFile)
	if err != nil {
		return FilterResult{}, err
	}
	var document struct {
		Type    string            `json:"type"`
		Created string            `json:"created"`
		Data    []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return FilterResult{}, err
	}
	if !DatabaseFileType().IsCompatibleType(document.Type) {
		return FilterResult{}, fmt.Errorf("incompatible database type %q", document.Type)
	}
	var source []events.Event
	if options.EventsFile != "" {
		database, err := events.Read(options.EventsFile)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return FilterResult{}, err
		}
		source = database.Data
	}
	kept, err := Select(ctx, document.Data, options.Query, options.Keep, source)
	if err != nil {
		return FilterResult{}, err
	}
	result := FilterResult{Before: len(document.Data), After: len(kept)}
	if options.DryRun {
		return result, nil
	}
	now := time.Now().UTC()
	if options.Now != nil {
		now = options.Now().UTC()
	}
	output := struct {
		Type    string            `json:"type"`
		Created string            `json:"created"`
		Data    []json.RawMessage `json:"data"`
	}{Type: document.Type, Created: isoTime(now), Data: kept}
	encoded, err := json.Marshal(output)
	if err != nil {
		return FilterResult{}, err
	}
	if err := writeCompressedAtomic(options.DatabaseFile, encoded); err != nil {
		return FilterResult{}, err
	}
	return result, nil
}

// Select applies events when selecting entries and returns the original JSON.
func Select(
	ctx context.Context,
	rawEntries []json.RawMessage,
	queryText string,
	keep bool,
	source []events.Event,
) ([]json.RawMessage, error) {
	entries := make([]*query.Entry, len(rawEntries))
	for index, raw := range rawEntries {
		entry, err := query.DecodeEntry(raw)
		if err != nil {
			return nil, fmt.Errorf("decode entry %d: %w", index, err)
		}
		entries[index] = entry
	}
	entries, err := query.ProjectEvents(entries, source)
	if err != nil {
		return nil, err
	}
	executor := plugins.NewQueryExecutor()
	if err := executor.AddRegistry(plugins.RegistryFromContext(ctx)); err != nil {
		return nil, fmt.Errorf("resolve compiled query plugins: %w", err)
	}
	queryContext := &query.Context{
		Text: func(entry *query.Entry) (string, error) { return query.StringifyEntry(entry.Fields) },
		HandleError: func(node *query.Node, _ *query.Context, reason string) (bool, error) {
			switch node.Type {
			case "cmp":
				return false, &query.UnknownKeyError{Key: node.Key, Op: node.Operation}
			case "keyValue":
				return false, &query.UnknownKeyError{Key: node.Key, Op: ":"}
			case "orderKey", "orderFn":
				return false, nil
			}
			return false, &query.UnservedExpressionError{Type: node.Type, Reason: reason}
		}, Plugin: map[string]any{},
	}
	selected, err := executor.Execute(ctx, entries, queryText, queryContext)
	if err != nil {
		return nil, err
	}
	matched := map[*query.Entry]bool{}
	for _, entry := range selected.Entries {
		matched[entry] = true
	}
	kept := make([]json.RawMessage, 0, len(entries))
	for index, entry := range entries {
		if matched[entry] == keep {
			kept = append(kept, rawEntries[index])
		}
	}
	return kept, nil
}

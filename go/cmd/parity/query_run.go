package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

type queryRunRequest struct {
	Operation string            `json:"operation"`
	Entries   []json.RawMessage `json:"entries"`
	Queries   []string          `json:"queries"`
}

type queryRunResult struct {
	IDs         *[]string `json:"ids,omitempty"`
	Stringified *string   `json:"stringified,omitempty"`
	AST         any       `json:"ast,omitempty"`
	Error       *string   `json:"error,omitempty"`
	Cause       *string   `json:"cause,omitempty"`
	Throws      bool      `json:"throws,omitempty"`
}

func handleQueryTransform(decoder *json.Decoder) (any, error) {
	var request queryRunRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query transform request: %w", err)
	}

	executor := plugins.NewQueryExecutor()
	// A context that lets every unknown comparison through, so the tree is
	// observed after the transform whatever the server would do with it.
	queryContext := server.NewQueryContext(nil, func(string, ...any) {})
	queryContext.HandleError = func(*query.Node, *query.Context, string) (bool, error) {
		return false, nil
	}

	results := make([]queryRunResult, len(request.Queries))
	for index, text := range request.Queries {
		result, err := executor.Execute(context.Background(), nil, text, queryContext)
		if err != nil {
			results[index] = errorResult(err)
			continue
		}
		raw, err := query.MarshalAST(result.QueryAST)
		if err != nil {
			return nil, fmt.Errorf("marshal query AST: %w", err)
		}
		var ast any
		if err := json.Unmarshal([]byte(raw), &ast); err != nil {
			return nil, fmt.Errorf("decode query AST: %w", err)
		}
		results[index] = queryRunResult{Stringified: &result.Stringified, AST: ast}
	}
	return map[string]any{"results": results}, nil
}

func handleQueryRun(decoder *json.Decoder) (any, error) {
	var request queryRunRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query run request: %w", err)
	}

	if request.Operation == "stringifyEntry" {
		return runStringifyEntry(request)
	}

	entries := make([]*query.Entry, len(request.Entries))
	for index, raw := range request.Entries {
		entry, err := query.DecodeEntry(raw)
		if err != nil {
			return nil, fmt.Errorf("decode entry %d: %w", index, err)
		}
		entries[index] = entry
	}

	executor := plugins.NewQueryExecutor()
	queryContext := server.NewQueryContext(nil, func(string, ...any) {})
	results := make([]queryRunResult, len(request.Queries))
	for index, text := range request.Queries {
		result, err := executor.Execute(context.Background(), entries, text, queryContext)
		if err != nil {
			results[index] = errorResult(err)
			continue
		}
		ids := make([]string, len(result.Entries))
		for position, entry := range result.Entries {
			ids[position], _ = entry.Fields["id"].(string)
		}
		results[index] = queryRunResult{IDs: &ids}
	}
	return map[string]any{"results": results}, nil
}

func runStringifyEntry(request queryRunRequest) (any, error) {
	results := make([]queryRunResult, len(request.Entries))
	for index, raw := range request.Entries {
		entry, err := query.DecodeEntry(raw)
		if err != nil {
			return nil, fmt.Errorf("decode entry %d: %w", index, err)
		}
		text, err := query.StringifyEntry(entry.Fields)
		if err != nil {
			results[index] = queryRunResult{Throws: true}
			continue
		}
		results[index] = queryRunResult{Stringified: &text}
	}
	return map[string]any{"results": results}, nil
}

func errorResult(err error) queryRunResult {
	message := err.Error()
	result := queryRunResult{Error: &message}
	var queryErr *plugins.QueryError
	if errors.As(err, &queryErr) && queryErr.Cause != nil {
		cause := queryErr.Cause.Error()
		result.Cause = &cause
	}
	return result
}

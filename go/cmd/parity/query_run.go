package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

type queryRunRequest struct {
	Operation string            `json:"operation"`
	Entries   []json.RawMessage `json:"entries"`
	Queries   []queryRunInput   `json:"queries"`
	Auth      *queryRunAuth     `json:"auth"`

	// APIServerURL is the inference service semantic terms are embedded by.
	APIServerURL string `json:"apiServerUrl"`
}

// queryRunAuth is the server.auth section the user filter plugin reads. When
// a request names one, every query runs as a request from its user.
type queryRunAuth struct {
	Users []struct {
		Username string  `json:"username"`
		Filter   *string `json:"filter"`
	} `json:"users"`
	PublicFilter *string `json:"publicFilter"`
}

// queryRunInput is a query as the oracle receives it: the text, the text and
// the user it runs as, or the values of a repeated q parameter.
type queryRunInput struct {
	Text   string   `json:"text"`
	User   string   `json:"user"`
	Values []string `json:"values"`
}

func (input *queryRunInput) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &input.Text)
	}
	type plain queryRunInput
	return json.Unmarshal(data, (*plain)(input))
}

func (request *queryRunRequest) executor() (*plugins.QueryExecutor, error) {
	settings := server.QuerySettings{
		APIServerURL:     request.APIServerURL,
		APIServerTimeout: 30 * time.Second,
	}
	if request.Auth != nil {
		for _, user := range request.Auth.Users {
			settings.Users = append(settings.Users, server.User{
				Username: user.Username, Filter: user.Filter,
			})
		}
		settings.PublicFilter = request.Auth.PublicFilter
	}
	return server.NewQueryExecutor(settings, func(string, ...any) {})
}

// queryContext builds the context a query runs with: the server's, with the
// request of the input's user when the request names an auth section.
func (request *queryRunRequest) queryContext(input queryRunInput) *query.Context {
	if request.Auth == nil {
		return server.NewQueryContext(nil, func(string, ...any) {})
	}
	pluginRequest, _ := server.QueryContextRequest(server.RequestInfo{
		Method:        "GET",
		RemoteAddress: "127.0.0.1",
		Username:      input.User,
	})
	return server.NewQueryContext(&pluginRequest, func(string, ...any) {})
}

// execute runs one input. A repeated q parameter fails before the executor,
// where the route fails it.
func execute(
	executor *plugins.QueryExecutor,
	entries []*query.Entry,
	input queryRunInput,
	queryContext *query.Context,
) (*plugins.QueryResult, error) {
	text := input.Text
	if input.Values != nil {
		var err error
		if text, _, err = server.QueryText(input.Values); err != nil {
			return nil, err
		}
	}
	return executor.Execute(context.Background(), entries, text, queryContext)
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

	executor, err := request.executor()
	if err != nil {
		return nil, err
	}

	results := make([]queryRunResult, len(request.Queries))
	for index, input := range request.Queries {
		// A context that lets every unknown comparison through, so the tree
		// is observed after the transform whatever the server would do with
		// it.
		queryContext := request.queryContext(input)
		queryContext.HandleError = func(
			*query.Node, *query.Context, string,
		) (bool, error) {
			return false, nil
		}
		result, err := execute(executor, nil, input, queryContext)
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

	executor, err := request.executor()
	if err != nil {
		return nil, err
	}
	results := make([]queryRunResult, len(request.Queries))
	for index, input := range request.Queries {
		queryContext := request.queryContext(input)
		result, err := execute(executor, entries, input, queryContext)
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

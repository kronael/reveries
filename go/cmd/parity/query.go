package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"unicode/utf16"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

type queryRequest struct {
	Operation string       `json:"operation"`
	Inputs    []queryInput `json:"inputs"`
}

type queryInput struct {
	Text      string `json:"text"`
	Stringify bool   `json:"stringify"`
}

type querySnapshot struct {
	ResultCount int                 `json:"resultCount,omitempty"`
	Raw         string              `json:"raw,omitempty"`
	String      *string             `json:"string,omitempty"`
	Mutated     string              `json:"mutated,omitempty"`
	Error       *queryErrorSnapshot `json:"error,omitempty"`
}

type queryErrorSnapshot struct {
	Name          string       `json:"name"`
	Kind          string       `json:"kind"`
	Message       string       `json:"message"`
	MessageLength int          `json:"messageLength"`
	MessageSHA256 string       `json:"messageSha256"`
	Offset        *int         `json:"offset,omitempty"`
	Token         *query.Token `json:"token,omitempty"`
}

func handleQuery(decoder *json.Decoder) (any, error) {
	var request queryRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query request: %w", err)
	}
	if request.Operation == "plugin-ast" {
		return queryPluginASTFixture(), nil
	}
	result := make([]querySnapshot, len(request.Inputs))
	for index, input := range request.Inputs {
		results, err := query.ParseAll(input.Text)
		if err != nil {
			result[index] = queryErrorResult(err)
			continue
		}
		ast := results[len(results)-1]
		raw, err := query.MarshalAST(ast)
		if err != nil {
			return nil, fmt.Errorf("marshal query AST: %w", err)
		}
		snapshot := querySnapshot{ResultCount: len(results), Raw: raw}
		if input.Stringify {
			text, ok := query.StringifyAST(ast).(string)
			if !ok {
				return nil, fmt.Errorf("stringify query AST returned undefined")
			}
			snapshot.String = &text
			mutated, err := query.MarshalAST(ast)
			if err != nil {
				return nil, fmt.Errorf("marshal stringified query AST: %w", err)
			}
			snapshot.Mutated = mutated
		}
		result[index] = snapshot
	}
	return result, nil
}

func queryPluginASTFixture() any {
	values := []any{nil, query.Undefined{}, 0, math.Copysign(0, -1), math.NaN(), true}
	strings := make([]string, len(values))
	for index, value := range values {
		strings[index] = query.StringifyAST(query.ValueAST(value)).(string)
	}

	directions := []any{0, math.Copysign(0, -1), math.NaN(), "", false, nil, query.Undefined{}}
	directionStrings := make([]string, len(directions))
	for index, direction := range directions {
		order := &query.Node{
			Type:         "orderBy",
			Value:        &query.Node{Type: "orderKey", Value: "date", HasValue: true},
			HasValue:     true,
			Direction:    direction,
			HasDirection: true,
		}
		directionStrings[index] = query.StringifyAST(order).(string)
	}

	child := query.ValueAST("x")
	mixed := query.OrAST([]any{child, "literal", 0})
	trace := make([]string, 0, 2)
	query.TraverseAST(mixed, query.TraverseOptions{Before: func(node *query.Node) *query.Node {
		trace = append(trace, node.Type)
		return nil
	}})
	mixedString := query.StringifyAST(mixed).(string)
	_, missingIsUndefined := query.StringifyAST(&query.Node{Col: 3}).(query.Undefined)
	return map[string]any{
		"values":             strings,
		"directions":         directionStrings,
		"mixedTrace":         trace,
		"mixedString":        mixedString,
		"missingIsUndefined": missingIsUndefined,
	}
}

func queryErrorResult(err error) querySnapshot {
	parseError := err.(*query.ParseError)
	sum := sha256.Sum256([]byte(parseError.Message))
	errorSnapshot := &queryErrorSnapshot{
		Name:          "Error",
		Kind:          string(parseError.Kind),
		Message:       parseError.Message,
		MessageLength: len(utf16.Encode([]rune(parseError.Message))),
		MessageSHA256: hex.EncodeToString(sum[:]),
		Token:         parseError.Token,
	}
	if parseError.HasOffset {
		offset := parseError.Offset
		errorSnapshot.Offset = &offset
	}
	return querySnapshot{Error: errorSnapshot}
}

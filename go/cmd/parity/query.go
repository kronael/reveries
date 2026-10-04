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

type queryUtilsRequest struct {
	Values   []any    `json:"values"`
	Dates    []string `json:"dates"`
	DateKeys []string `json:"dateKeys"`
	Texts    []string `json:"texts"`
	Paths    []string `json:"paths"`
}

type queryFilterRequest struct {
	Keys    []string         `json:"keys"`
	Entries []map[string]any `json:"entries"`
	Tags    []string         `json:"tags"`
}

type queryOrderRequest struct {
	Key     string           `json:"key"`
	Count   bool             `json:"count"`
	Entries []map[string]any `json:"entries"`
}

type queryCompareRequest struct {
	Durations []string `json:"durations"`
	Ratios    []string `json:"ratios"`
	Sizes     []string `json:"sizes"`

	DurationProbes []float64    `json:"durationProbes"`
	RatioProbes    [][2]float64 `json:"ratioProbes"`
	SizeProbes     []float64    `json:"sizeProbes"`

	Ops        []string    `json:"ops"`
	NumericOps []string    `json:"numericOps"`
	Numbers    [][]float64 `json:"numbers"`
	Texts      [][]string  `json:"texts"`
	Lists      []struct {
		Values  []string `json:"values"`
		Right   string   `json:"right"`
		Present bool     `json:"present"`
	} `json:"lists"`
}

type queryTableRequest struct {
	Cases []struct {
		Key   string `json:"key"`
		Op    string `json:"op"`
		Value string `json:"value"`
	} `json:"cases"`
	Entries []map[string]any `json:"entries"`
}

func handleQueryTable(decoder *json.Decoder) (any, error) {
	var request queryTableRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query table request: %w", err)
	}

	matches := []bool{}
	supported := []bool{}
	for _, testCase := range request.Cases {
		supported = append(supported, query.CompareKindOf(
			testCase.Key, testCase.Op, testCase.Value,
		) != query.CompareUnsupported)
		for _, entry := range request.Entries {
			matches = append(matches, query.CompareEntry(
				entry, testCase.Key, testCase.Op, testCase.Value,
			))
		}
	}
	return map[string]any{"matches": matches, "supported": supported}, nil
}

func handleQueryCompare(decoder *json.Decoder) (any, error) {
	var request queryCompareRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query compare request: %w", err)
	}

	// A parsed value is observed the way the oracle exposes it: which probe
	// entries a query for the written value matches.
	probe := func(
		values []string,
		parse func(string) (float64, bool),
		probes []float64,
	) []any {
		results := []any{}
		for _, written := range values {
			parsed, ok := parse(written)
			if !ok {
				results = append(results, nil)
				continue
			}
			matches := []bool{}
			for _, candidate := range probes {
				matches = append(matches, query.CompareNumbers(candidate, "=", parsed))
			}
			results = append(results, matches)
		}
		return results
	}

	ratioProbes := []float64{}
	for _, pair := range request.RatioProbes {
		if pair[1] == 0 {
			ratioProbes = append(ratioProbes, 0)
			continue
		}
		ratioProbes = append(ratioProbes, pair[0]/pair[1])
	}

	numbers := []bool{}
	for _, pair := range request.Numbers {
		for _, op := range request.NumericOps {
			numbers = append(numbers, query.CompareNumbers(pair[0], op, pair[1]))
		}
	}

	texts := []bool{}
	for _, pair := range request.Texts {
		for _, op := range request.Ops {
			texts = append(texts, query.CompareText(pair[0], op, pair[1]))
		}
	}

	lists := []bool{}
	for _, entry := range request.Lists {
		for _, op := range request.Ops {
			lists = append(lists, query.CompareTextList(
				entry.Values, op, entry.Right, entry.Present,
			))
		}
	}

	return map[string]any{
		"durations": probe(request.Durations, query.ParseDuration, request.DurationProbes),
		"ratios":    probe(request.Ratios, query.ParseRatio, ratioProbes),
		"sizes":     probe(request.Sizes, query.ParseBytes, request.SizeProbes),
		"numbers":   numbers,
		"texts":     texts,
		"lists":     lists,
	}, nil
}

func handleQueryOrder(decoder *json.Decoder) (any, error) {
	var request queryOrderRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query order request: %w", err)
	}

	key := &query.Node{Type: "orderKey", Value: request.Key, HasValue: true}
	if request.Count {
		key = &query.Node{
			Type: "orderFn", Function: "count", HasFunction: true,
			Value: request.Key, HasValue: true,
		}
	}
	order := &query.Node{
		Type: "orderBy", Value: key, HasValue: true,
		Direction: false, HasDirection: true,
	}
	root := &query.Node{Type: "query", OrderBy: order, HasOrderBy: true}

	reasons := []string{}
	context := &query.Context{
		HandleError: func(_ *query.Node, _ *query.Context, reason string) (bool, error) {
			reasons = append(reasons, reason)
			return false, nil
		},
	}
	if err := query.Assemble(root, context); err != nil {
		return nil, err
	}

	entries := make([]*query.Entry, len(request.Entries))
	for index, fields := range request.Entries {
		entries[index] = &query.Entry{Fields: fields}
	}
	ordered, err := root.Sort(entries)
	if err != nil {
		return nil, err
	}

	names := []string{}
	for _, entry := range ordered {
		name, _ := entry.Fields["id"].(string)
		names = append(names, name)
	}
	direction, ok := key.Direction.(string)
	if !ok {
		direction = "asc"
	}
	return map[string]any{
		"order":     names,
		"direction": direction,
		"known":     len(reasons) == 0,
	}, nil
}

func handleQueryFilters(decoder *json.Decoder) (any, error) {
	var request queryFilterRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query filter request: %w", err)
	}

	exists := []bool{}
	inList := []bool{}
	for _, key := range request.Keys {
		for _, entry := range request.Entries {
			exists = append(exists, query.ExistsFilter(entry, key))
			inList = append(inList, query.InListFilter(entry, key, request.Tags))
		}
	}

	unknownExists := []string{}
	unknownInList := []string{}
	for _, key := range request.Keys {
		if query.ExistsFilterKindOf(key) == query.ExistsUnknown {
			unknownExists = append(unknownExists, query.UnknownExistsMessage(key))
		}
		if key != "tags" {
			unknownInList = append(unknownInList, query.UnknownInListMessage(key))
		}
	}

	return map[string]any{
		"exists":        exists,
		"inList":        inList,
		"unknownExists": unknownExists,
		"unknownInList": unknownInList,
	}, nil
}

func handleQueryUtils(decoder *json.Decoder) (any, error) {
	var request queryUtilsRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query utils request: %w", err)
	}

	lowered := []string{}
	for _, value := range request.Values {
		lowered = append(lowered, query.ToLower(value))
	}

	fields := []any{}
	for _, date := range request.Dates {
		for _, key := range request.DateKeys {
			value, ok := query.DateField(date, key)
			if !ok {
				fields = append(fields, nil)
				continue
			}
			fields = append(fields, wireNumber(value))
		}
	}

	matches := []map[string]bool{}
	for _, text := range request.Texts {
		matches = append(matches, map[string]bool{
			"number": query.IsNumberText(text),
			"float":  query.IsFloatText(text),
			"date":   query.IsDateText(text),
		})
	}

	paths := []map[string]string{}
	for _, path := range request.Paths {
		paths = append(paths, map[string]string{
			"basename": query.Basename(path),
			"dirname":  query.Dirname(path),
			"ext":      query.Extension(path),
		})
	}

	return map[string]any{
		"lowered": lowered,
		"fields":  fields,
		"matches": matches,
		"paths":   paths,
	}, nil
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

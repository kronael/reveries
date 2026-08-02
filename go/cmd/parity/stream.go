package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/reveries-gallery/reveries/go/internal/common"
	streamstage "github.com/reveries-gallery/reveries/go/internal/stream"
)

type streamRequest struct {
	Operation  string               `json:"operation"`
	Mode       string               `json:"mode"`
	Entries    []streamRequestEntry `json:"entries"`
	Amount     wireValue            `json:"amount"`
	AmountKind string               `json:"amountKind"`
	Eager      bool                 `json:"eager"`
	MaxCount   wireValue            `json:"maxCount"`
	Reverse    bool                 `json:"reverse"`
}

type streamRequestEntry struct {
	ID      string               `json:"id"`
	Key     string               `json:"key"`
	Value   wireValue            `json:"value"`
	Array   bool                 `json:"array"`
	Entries []streamRequestEntry `json:"entries"`
}

type streamEntry struct {
	ID    string
	Key   string
	Value any
}

type dynamicStreamOutput struct {
	ended  bool
	values []string
	trace  []string
}

var errPushAfterEOF = errors.New("ERR_STREAM_PUSH_AFTER_EOF")

func handleStream(decoder *json.Decoder) (any, error) {
	var request streamRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode stream request: %w", err)
	}
	entries, err := decodeStreamEntries(request.Entries)
	if err != nil {
		return nil, err
	}

	switch request.Operation {
	case "map":
		return runStreamMap(request, entries), nil
	case "filter":
		return runStreamFilter(entries), nil
	case "each":
		return runStreamEach(entries), nil
	case "flatten":
		return runStreamFlatten(request.Entries, entries), nil
	case "limit", "skip":
		return runStreamWindow(request, entries), nil
	case "sort":
		return runStreamSort(request, entries), nil
	case "group":
		return runStreamGroup(request, entries), nil
	case "collect":
		return runStreamCollect(entries), nil
	case "noop", "purge":
		return runStreamPass(request.Operation, entries), nil
	case "write":
		trace := make([]string, 0, len(entries)*2)
		sink := streamstage.Write(func(entry *streamEntry) error {
			trace = append(trace, "callback:"+entry.ID)
			return nil
		})
		for _, entry := range entries {
			if err := sink.Write(entry); err != nil {
				return streamError(err), nil
			}
		}
		return map[string]any{"trace": trace}, nil
	default:
		return nil, fmt.Errorf("unknown stream operation %q", request.Operation)
	}
}

func runStreamMap(request streamRequest, entries []*streamEntry) any {
	first := true
	stage := streamstage.Map(func(entry *streamEntry) (any, error) {
		switch request.Mode {
		case "undefined":
			return common.Undefined{}, nil
		case "null":
			return nil, nil
		case "nullFirst":
			if first {
				first = false
				return nil, nil
			}
			return entry, nil
		default:
			return entry, nil
		}
	})
	return runDynamicStage(stage, entries)
}

func runStreamFilter(entries []*streamEntry) any {
	stage := streamstage.Filter(func(entry *streamEntry) (bool, error) {
		return javascriptTruthy(entry.Value), nil
	})
	return runEntryStage(stage, entries)
}

func runStreamEach(entries []*streamEntry) any {
	output := &dynamicStreamOutput{values: []string{}, trace: []string{}}
	stage := streamstage.Each(func(entry *streamEntry) error {
		output.trace = append(output.trace, "callback:"+entry.ID)
		return nil
	})
	for _, entry := range entries {
		if err := stage.Write(entry, func(value *streamEntry) error {
			return output.push(value)
		}); err != nil {
			return streamError(err)
		}
	}
	if err := stage.Flush(func(value *streamEntry) error {
		return output.push(value)
	}); err != nil {
		return streamError(err)
	}
	return output.snapshot(nil)
}

func runStreamFlatten(
	requests []streamRequestEntry,
	entries []*streamEntry,
) any {
	output := &dynamicStreamOutput{values: []string{}, trace: []string{}}
	flatten := streamstage.Flatten[any]()
	pass := streamstage.Noop[any]()
	for index, request := range requests {
		var values []any
		stage := pass
		if request.Array {
			stage = nil
			values = make([]any, len(request.Entries))
			for itemIndex, item := range request.Entries {
				value, err := decodeStreamItem(item)
				if err != nil {
					return streamError(err)
				}
				values[itemIndex] = value
			}
			if err := flatten.Write(values, output.push); err != nil {
				return output.snapshot(err)
			}
		} else if err := stage.Write(entries[index], output.push); err != nil {
			return output.snapshot(err)
		}
	}
	return output.snapshot(nil)
}

func runStreamWindow(request streamRequest, entries []*streamEntry) any {
	if request.AmountKind == "bigint" || request.AmountKind == "symbol" {
		return map[string]string{"error": "TypeError"}
	}
	amountValue, err := request.Amount.decode()
	if err != nil {
		return streamError(err)
	}
	amount := javascriptNumber(amountValue)
	var stage *streamstage.Stage[*streamEntry, *streamEntry]
	if request.Operation == "limit" {
		stage = streamstage.Limit[*streamEntry](amount)
	} else {
		stage = streamstage.Skip[*streamEntry](amount)
	}
	return runEntryStage(stage, entries)
}

func runStreamSort(request streamRequest, entries []*streamEntry) any {
	stage := streamstage.Sort(func(left, right *streamEntry) (bool, error) {
		return javascriptLess(left.Value, right.Value), nil
	}, request.Reverse)
	outputs := make([][]string, 0, 1)
	sameList := false
	if err := stage.Write(entries, func(sorted []*streamEntry) error {
		sameList = len(entries) == 0 || &entries[0] == &sorted[0]
		outputs = append(outputs, streamEntryIDs(sorted))
		return nil
	}); err != nil {
		return streamError(err)
	}
	return map[string]any{
		"input":    streamEntryIDs(entries),
		"output":   outputs,
		"sameList": sameList,
	}
}

func runStreamGroup(request streamRequest, entries []*streamEntry) any {
	maxValue, err := request.MaxCount.decode()
	if err != nil {
		return streamError(err)
	}
	stage := streamstage.Group(streamstage.GroupOptions[*streamEntry]{
		Key:      func(entry *streamEntry) (string, error) { return entry.Key, nil },
		Eager:    request.Eager,
		MaxCount: javascriptNumber(maxValue),
	})
	groups := make([][]string, 0)
	emit := func(group []*streamEntry) error {
		groups = append(groups, streamEntryIDs(group))
		return nil
	}
	for _, entry := range entries {
		if err := stage.Write(entry, emit); err != nil {
			return streamError(err)
		}
	}
	if err := stage.Flush(emit); err != nil {
		return streamError(err)
	}
	return map[string]any{"groups": groups}
}

func runStreamCollect(entries []*streamEntry) any {
	stage := streamstage.Collect[*streamEntry]()
	for _, entry := range entries {
		if err := stage.Write(entry, func([]*streamEntry) error { return nil }); err != nil {
			return streamError(err)
		}
	}
	groups := make([][]string, 0, 1)
	if err := stage.Flush(func(group []*streamEntry) error {
		groups = append(groups, streamEntryIDs(group))
		return nil
	}); err != nil {
		return streamError(err)
	}
	return map[string]any{"output": groups}
}

func runStreamPass(operation string, entries []*streamEntry) any {
	var stage *streamstage.Stage[*streamEntry, *streamEntry]
	if operation == "noop" {
		stage = streamstage.Noop[*streamEntry]()
	} else {
		stage = streamstage.Purge[*streamEntry]()
	}
	return runEntryStage(stage, entries)
}

func runEntryStage(
	stage *streamstage.Stage[*streamEntry, *streamEntry],
	entries []*streamEntry,
) any {
	output := &dynamicStreamOutput{values: []string{}, trace: []string{}}
	for _, entry := range entries {
		if err := stage.Write(entry, func(value *streamEntry) error {
			return output.push(value)
		}); err != nil {
			return streamError(err)
		}
	}
	if err := stage.Flush(func(value *streamEntry) error {
		return output.push(value)
	}); err != nil {
		return streamError(err)
	}
	return output.snapshot(nil)
}

func runDynamicStage(
	stage *streamstage.Stage[*streamEntry, any],
	entries []*streamEntry,
) any {
	output := &dynamicStreamOutput{values: []string{}, trace: []string{}}
	for _, entry := range entries {
		if err := stage.Write(entry, output.push); err != nil {
			return output.snapshot(err)
		}
	}
	if err := stage.Flush(output.push); err != nil {
		return output.snapshot(err)
	}
	return output.snapshot(nil)
}

func (output *dynamicStreamOutput) push(value any) error {
	if value == nil {
		output.ended = true
		return nil
	}
	if output.ended {
		return errPushAfterEOF
	}
	label := streamValueLabel(value)
	output.values = append(output.values, label)
	output.trace = append(output.trace, "push:"+label)
	return nil
}

func (output *dynamicStreamOutput) snapshot(err error) map[string]any {
	result := map[string]any{
		"output": output.values,
		"trace":  output.trace,
	}
	if err != nil {
		result["error"] = streamErrorName(err)
	}
	return result
}

func decodeStreamEntries(requests []streamRequestEntry) ([]*streamEntry, error) {
	entries := make([]*streamEntry, len(requests))
	for index, request := range requests {
		value, err := request.Value.decode()
		if err != nil {
			return nil, err
		}
		entries[index] = &streamEntry{ID: request.ID, Key: request.Key, Value: value}
	}
	return entries, nil
}

func decodeStreamItem(request streamRequestEntry) (any, error) {
	switch request.Value.Kind {
	case "null":
		return nil, nil
	case "undefined", "hole":
		return common.Undefined{}, nil
	default:
		value, err := request.Value.decode()
		if err != nil {
			return nil, err
		}
		return &streamEntry{ID: request.ID, Key: request.Key, Value: value}, nil
	}
}

func streamValueLabel(value any) string {
	switch value := value.(type) {
	case *streamEntry:
		return value.ID
	case common.Undefined:
		return "undefined"
	default:
		return fmt.Sprintf("%v", value)
	}
}

func streamEntryIDs(entries []*streamEntry) []string {
	result := make([]string, len(entries))
	for index, entry := range entries {
		result[index] = entry.ID
	}
	return result
}

func javascriptTruthy(value any) bool {
	switch value := value.(type) {
	case nil, common.Undefined, common.Hole:
		return false
	case bool:
		return value
	case float64:
		return value != 0 && !math.IsNaN(value)
	case string:
		return value != ""
	case common.JSString:
		return len(value) > 0
	default:
		return true
	}
}

func javascriptNumber(value any) float64 {
	switch value := value.(type) {
	case nil:
		return 0
	case common.Undefined, common.Hole, common.JSObject:
		return math.NaN()
	case bool:
		if value {
			return 1
		}
		return 0
	case float64:
		return value
	case string:
		return parseJavascriptNumber(value)
	case common.JSString:
		return parseJavascriptNumber(string(utf16.Decode(value)))
	case []any:
		if len(value) == 0 {
			return 0
		}
		if len(value) == 1 {
			return javascriptNumber(value[0])
		}
		return math.NaN()
	default:
		return math.NaN()
	}
}

func parseJavascriptNumber(value string) float64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	switch value {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	result, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return math.NaN()
	}
	return result
}

func javascriptLess(left any, right any) bool {
	leftString, leftOK := javascriptString(left)
	rightString, rightOK := javascriptString(right)
	if leftOK && rightOK {
		return compareStreamUTF16(leftString, rightString) < 0
	}
	leftNumber := javascriptNumber(left)
	rightNumber := javascriptNumber(right)
	return !math.IsNaN(leftNumber) && !math.IsNaN(rightNumber) &&
		leftNumber < rightNumber
}

func javascriptString(value any) (string, bool) {
	switch value := value.(type) {
	case string:
		return value, true
	case common.JSString:
		return string(utf16.Decode(value)), true
	default:
		return "", false
	}
}

func compareStreamUTF16(left string, right string) int {
	leftUnits := utf16.Encode([]rune(left))
	rightUnits := utf16.Encode([]rune(right))
	for index := 0; index < min(len(leftUnits), len(rightUnits)); index++ {
		if leftUnits[index] < rightUnits[index] {
			return -1
		}
		if leftUnits[index] > rightUnits[index] {
			return 1
		}
	}
	return len(leftUnits) - len(rightUnits)
}

func streamError(err error) map[string]string {
	return map[string]string{"error": streamErrorName(err)}
}

func streamErrorName(err error) string {
	var prototypeError *streamstage.PrototypeKeyError
	if errors.As(err, &prototypeError) {
		return "TypeError"
	}
	if errors.Is(err, errPushAfterEOF) {
		return "ERR_STREAM_PUSH_AFTER_EOF"
	}
	return "CallbackError"
}

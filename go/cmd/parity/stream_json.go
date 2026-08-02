package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/reveries-gallery/reveries/go/internal/parity"
	streamstage "github.com/reveries-gallery/reveries/go/internal/stream"
)

type streamJSONRequest struct {
	Chunks []streamJSONChunk `json:"chunks"`
}

type streamJSONChunk struct {
	Kind string `json:"kind"`
	Data []int  `json:"data"`
}

type orderedJSONValue struct {
	value      any
	properties []orderedJSONProperty
}

type orderedJSONProperty struct {
	name  string
	value orderedJSONValue
}

func handleStreamJSON(decoder *json.Decoder) (any, error) {
	var request streamJSONRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode stream JSON request: %w", err)
	}
	stage := streamstage.ParseJSON[json.RawMessage]()
	for _, chunk := range request.Chunks {
		if chunk.Kind != "bytes" {
			return streamJSONError("TypeError"), nil
		}
		data := make([]byte, len(chunk.Data))
		for index, value := range chunk.Data {
			if value < 0 || value > 255 {
				return streamJSONError("TypeError"), nil
			}
			data[index] = byte(value)
		}
		if err := stage.Write(data, func(json.RawMessage) error { return nil }); err != nil {
			return streamJSONSnapshot(nil, err), nil
		}
	}
	output := make([]any, 0, 1)
	err := stage.Flush(func(raw json.RawMessage) error {
		value, err := decodeOrderedJSON(raw)
		if err != nil {
			return err
		}
		output = append(output, snapshotOrderedJSON(value))
		return nil
	})
	return streamJSONSnapshot(output, err), nil
}

func decodeOrderedJSON(data []byte) (orderedJSONValue, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := readOrderedJSONValue(decoder)
	if err != nil {
		return orderedJSONValue{}, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return orderedJSONValue{}, errors.New("unexpected trailing JSON token")
		}
		return orderedJSONValue{}, err
	}
	return value, nil
}

func readOrderedJSONValue(decoder *json.Decoder) (orderedJSONValue, error) {
	token, err := decoder.Token()
	if err != nil {
		return orderedJSONValue{}, err
	}
	switch token := token.(type) {
	case nil, bool, string:
		return orderedJSONValue{value: token}, nil
	case json.Number:
		number, err := strconv.ParseFloat(string(token), 64)
		var numberError *strconv.NumError
		if err != nil && (!errors.As(err, &numberError) || numberError.Err != strconv.ErrRange) {
			return orderedJSONValue{}, err
		}
		return orderedJSONValue{value: number}, nil
	case json.Delim:
		switch token {
		case '[':
			values := make([]orderedJSONValue, 0)
			for decoder.More() {
				value, err := readOrderedJSONValue(decoder)
				if err != nil {
					return orderedJSONValue{}, err
				}
				values = append(values, value)
			}
			if _, err := decoder.Token(); err != nil {
				return orderedJSONValue{}, err
			}
			return orderedJSONValue{value: values}, nil
		case '{':
			return readOrderedJSONObject(decoder)
		}
	}
	return orderedJSONValue{}, fmt.Errorf("unexpected JSON token %v", token)
}

func readOrderedJSONObject(decoder *json.Decoder) (orderedJSONValue, error) {
	properties := make([]orderedJSONProperty, 0)
	indices := make(map[string]int)
	for decoder.More() {
		nameToken, err := decoder.Token()
		if err != nil {
			return orderedJSONValue{}, err
		}
		name, ok := nameToken.(string)
		if !ok {
			return orderedJSONValue{}, fmt.Errorf("JSON object key is %T", nameToken)
		}
		value, err := readOrderedJSONValue(decoder)
		if err != nil {
			return orderedJSONValue{}, err
		}
		if index, ok := indices[name]; ok {
			properties[index].value = value
			continue
		}
		indices[name] = len(properties)
		properties = append(properties, orderedJSONProperty{name: name, value: value})
	}
	if _, err := decoder.Token(); err != nil {
		return orderedJSONValue{}, err
	}
	return orderedJSONValue{properties: properties}, nil
}

func snapshotOrderedJSON(value orderedJSONValue) any {
	if value.properties != nil {
		properties := orderedJSONProperties(value.properties)
		entries := make([]map[string]any, len(properties))
		for index, property := range properties {
			entries[index] = map[string]any{
				"name":  property.name,
				"value": snapshotOrderedJSON(property.value),
			}
		}
		return map[string]any{"kind": "object", "entries": entries}
	}
	switch value := value.value.(type) {
	case nil:
		return map[string]any{"kind": "null"}
	case bool:
		return map[string]any{"kind": "bool", "value": value}
	case string:
		return map[string]any{"kind": "string", "value": value}
	case float64:
		return map[string]any{"kind": "number", "bits": parity.Float64Hex(value)}
	case []orderedJSONValue:
		values := make([]any, len(value))
		for index, entry := range value {
			values[index] = snapshotOrderedJSON(entry)
		}
		return map[string]any{"kind": "array", "values": values}
	default:
		panic(fmt.Sprintf("unsupported ordered JSON value %T", value))
	}
}

func orderedJSONProperties(properties []orderedJSONProperty) []orderedJSONProperty {
	indices := make([]orderedJSONProperty, 0, len(properties))
	stringsInOrder := make([]orderedJSONProperty, 0, len(properties))
	for _, property := range properties {
		if _, ok := jsonArrayIndex(property.name); ok {
			indices = append(indices, property)
		} else {
			stringsInOrder = append(stringsInOrder, property)
		}
	}
	sort.Slice(indices, func(left, right int) bool {
		leftIndex, _ := jsonArrayIndex(indices[left].name)
		rightIndex, _ := jsonArrayIndex(indices[right].name)
		return leftIndex < rightIndex
	})
	return append(indices, stringsInOrder...)
}

func jsonArrayIndex(value string) (uint64, bool) {
	if value == "" || value != "0" && value[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(value, 10, 32)
	return index, err == nil && index < 0xffffffff
}

func streamJSONSnapshot(output []any, err error) map[string]any {
	if output == nil {
		output = make([]any, 0)
	}
	result := map[string]any{"output": output}
	if err != nil {
		result["error"] = "Error"
		result["detail"] = "Could not parse JSON: SyntaxError"
	}
	return result
}

func streamJSONError(cause string) map[string]any {
	return map[string]any{
		"output": make([]any, 0),
		"error":  "Error",
		"detail": "Could not parse JSON: " + cause,
	}
}

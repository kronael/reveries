package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type formatRequest struct {
	Operation string    `json:"operation"`
	Format    string    `json:"format"`
	Value     wireValue `json:"value"`
}

type hashRequest struct {
	Value string  `json:"value"`
	Bytes *[]byte `json:"bytes"`
}

type serializeRequest struct {
	Operation string    `json:"operation"`
	Value     wireValue `json:"value"`
	Excludes  any       `json:"excludes"`
}

type nativeCount int64

type nativeFile struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Empty  string `json:"empty,omitempty"`
	Hidden string `json:"-"`
}

type nativeMetadata struct {
	Date string `json:"date"`
}

type nativeDetails struct{}

type nativeMedia struct {
	nativeMetadata
	ID       string            `json:"id"`
	Hash     string            `json:"hash"`
	Size     int64             `json:"size"`
	Count    nativeCount       `json:"count"`
	Files    []nativeFile      `json:"files"`
	Labels   map[string]string `json:"labels"`
	Optional *string           `json:"optional"`
	Details  nativeDetails     `json:"details,omitempty"`
	private  string
}

type lruRequest struct {
	Size       int            `json:"size"`
	Operations []lruOperation `json:"operations"`
}

type lruOperation struct {
	Operation string    `json:"operation"`
	Key       string    `json:"key"`
	Load      wireValue `json:"load"`
	Error     string    `json:"error"`
}

type wireValue struct {
	Kind    string          `json:"kind"`
	Value   json.RawMessage `json:"value"`
	Units   []uint16        `json:"units"`
	Values  []wireValue     `json:"values"`
	Entries []wireProperty  `json:"entries"`
}

type wireProperty struct {
	Name  string    `json:"name"`
	Value wireValue `json:"value"`
}

type lruResult struct {
	Loads int              `json:"loads"`
	Items []map[string]any `json:"items"`
}

func handleFormat(decoder *json.Decoder) (any, error) {
	var request formatRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode format request: %w", err)
	}
	value, err := request.Value.decode()
	if err != nil {
		return nil, err
	}
	switch request.Operation {
	case "bytes":
		number, ok := value.(float64)
		if !ok {
			return nil, errors.New("bytes requires a number")
		}
		return map[string]string{"formatted": common.HumanizeBytes(number)}, nil
	case "duration":
		number, ok := value.(float64)
		if !ok {
			return nil, errors.New("duration requires a number")
		}
		return map[string]string{"formatted": common.HumanizeDuration(number)}, nil
	case "date":
		return map[string]string{
			"formatted": common.FormatDate(request.Format, value),
		}, nil
	default:
		return nil, fmt.Errorf("unknown format operation %q", request.Operation)
	}
}

func handleHash(decoder *json.Decoder) (any, error) {
	var request hashRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode hash request: %w", err)
	}
	value := request.Value
	if request.Bytes != nil {
		value = string(*request.Bytes)
	}
	return map[string]string{"hash": common.CreateHash(value)}, nil
}

func handleSerialize(decoder *json.Decoder) (any, error) {
	var request serializeRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode serialize request: %w", err)
	}
	var value any
	if request.Operation == "native" {
		value = nativeMedia{
			nativeMetadata: nativeMetadata{Date: "2024-01-01"},
			ID:             "media", Hash: "old", Size: 9007199254740993,
			Count: 7,
			Files: []nativeFile{{
				Index: 1, Name: "photo.jpg", Hidden: "secret",
			}},
			Labels: map[string]string{"place": "beach"},
		}
		request.Excludes = map[string]bool{"hash": true}
	} else {
		var err error
		value, err = request.Value.decode()
		if err != nil {
			return nil, err
		}
	}
	serialized, err := common.Serialize(value, request.Excludes)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"serialized": serialized,
	}, nil
}

func handleLRU(decoder *json.Decoder) (any, error) {
	var request lruRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode LRU request: %w", err)
	}
	loads := 0
	cache := common.NewLRUCache[any, string](
		func(item any) string { return item.(lruOperation).Key },
		func(item any, callback func(error, any)) {
			loads++
			operation := item.(lruOperation)
			if operation.Error != "" {
				callback(errors.New(operation.Error), nil)
				return
			}
			value, err := operation.Load.decode()
			callback(err, value)
		},
		request.Size,
	)
	result := lruResult{Items: make([]map[string]any, 0, len(request.Operations))}
	for _, operation := range request.Operations {
		if operation.Operation == "clear" {
			cache.Clear()
			result.Items = append(result.Items, map[string]any{"clear": true})
			continue
		}
		cache.GetItem(operation, func(err error, data any) {
			item := map[string]any{"error": nil, "data": data}
			if err != nil {
				item["error"] = err.Error()
				item["data"] = nil
			}
			result.Items = append(result.Items, item)
		})
	}
	result.Loads = loads
	return result, nil
}

func (value wireValue) decode() (any, error) {
	switch value.Kind {
	case "null":
		return nil, nil
	case "undefined":
		return common.Undefined{}, nil
	case "hole":
		return common.Hole{}, nil
	case "bool":
		var result bool
		return result, json.Unmarshal(value.Value, &result)
	case "number":
		var text string
		if err := json.Unmarshal(value.Value, &text); err == nil {
			switch text {
			case "NaN":
				return math.NaN(), nil
			case "Infinity":
				return math.Inf(1), nil
			case "-Infinity":
				return math.Inf(-1), nil
			case "-0":
				return math.Copysign(0, -1), nil
			}
		}
		var result float64
		return result, json.Unmarshal(value.Value, &result)
	case "string":
		var result string
		return result, json.Unmarshal(value.Value, &result)
	case "stringUnits":
		return common.JSString(value.Units), nil
	case "array":
		result := make([]any, len(value.Values))
		for i, entry := range value.Values {
			decoded, err := entry.decode()
			if err != nil {
				return nil, err
			}
			result[i] = decoded
		}
		return result, nil
	case "object":
		properties := make([]common.Property, len(value.Entries))
		for i, entry := range value.Entries {
			decoded, err := entry.Value.decode()
			if err != nil {
				return nil, err
			}
			properties[i] = common.Property{Name: entry.Name, Value: decoded}
		}
		return common.JSObject{Properties: properties}, nil
	default:
		return nil, fmt.Errorf("unknown wire value kind %q", value.Kind)
	}
}

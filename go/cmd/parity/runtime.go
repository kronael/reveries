package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/parity"
)

type parityRuntimeRequest struct {
	Operation string              `json:"operation"`
	Component string              `json:"component"`
	Seed      uint32              `json:"seed"`
	EpochMS   int64               `json:"epochMs"`
	Calls     []parityRuntimeCall `json:"calls"`
	Value     wireValue           `json:"value"`
	Header    parity.Header       `json:"header"`
	Event     parityRuntimeEvent  `json:"event"`
}

type parityRuntimeCall struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Site string `json:"site"`
}

type parityRuntimeEvent struct {
	Component string       `json:"component"`
	Site      string       `json:"site"`
	Key       string       `json:"key"`
	Phase     parity.Phase `json:"phase"`
	Data      wireValue    `json:"data"`
}

func handleParityRuntime(decoder *json.Decoder) (any, error) {
	var request parityRuntimeRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode parity runtime request: %w", err)
	}
	switch request.Operation {
	case "scenario":
		return runParityScenario(request), nil
	case "canonical":
		value, err := request.Value.decode()
		if err != nil {
			return nil, err
		}
		return map[string]string{"json": parity.CanonicalJSON(parityValue(value))}, nil
	case "trace":
		value, err := request.Event.Data.decode()
		if err != nil {
			return nil, err
		}
		buffer := parity.NewBuffer(request.Header)
		buffer.Emit(parity.Event{
			Component: request.Event.Component,
			Site:      request.Event.Site,
			Key:       request.Event.Key,
			Phase:     request.Event.Phase,
			Data:      parityValue(value),
		})
		return map[string]string{"trace": buffer.String()}, nil
	default:
		return nil, fmt.Errorf(
			"unknown parity runtime operation %q",
			request.Operation,
		)
	}
}

func runParityScenario(request parityRuntimeRequest) []any {
	runtime := parity.New(parity.Config{
		Component: request.Component,
		Seed:      request.Seed,
		EpochMS:   request.EpochMS,
	})
	result := make([]any, 0, len(request.Calls))
	for _, call := range request.Calls {
		switch call.Kind {
		case "rng":
			value := runtime.Random(call.Name, func() float64 { return -1 })
			result = append(result, parity.Float64Hex(value))
		case "uuid":
			result = append(result, runtime.UUID(call.Name, func() string {
				return "fallback"
			}))
		case "iso":
			result = append(result, runtime.ISO(call.Site, func() string {
				return "fallback"
			}))
		case "year":
			result = append(result, runtime.Year(call.Site, func() int {
				return -1
			}))
		default:
			result = append(result, map[string]string{"error": call.Kind})
		}
	}
	return result
}

func parityValue(value any) any {
	switch value := value.(type) {
	case common.Undefined:
		return parity.Undefined{}
	case common.JSObject:
		result := make(map[string]any, len(value.Properties))
		for _, property := range value.Properties {
			result[property.Name] = parityValue(property.Value)
		}
		return result
	case []any:
		result := make([]any, len(value))
		for index, entry := range value {
			result[index] = parityValue(entry)
		}
		return result
	default:
		return value
	}
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/logging"
)

type structuredLoggingRequest struct {
	ClockMS      int64                     `json:"clockMS"`
	PID          int                       `json:"pid"`
	Hostname     string                    `json:"hostname"`
	Destinations []int                     `json:"destinations"`
	Options      []structuredLoggingOption `json:"options"`
	Calls        []structuredLoggingCall   `json:"calls"`
}

type structuredLoggingOption struct {
	Kind   string                   `json:"kind"`
	String string                   `json:"string"`
	Fields []structuredLoggingField `json:"fields"`
}

type structuredLoggingField struct {
	Name  string    `json:"name"`
	Value wireValue `json:"value"`
}

type structuredLoggingCall struct {
	Target    int                         `json:"target"`
	Level     int                         `json:"level"`
	Arguments []structuredLoggingArgument `json:"arguments"`
}

type structuredLoggingArgument struct {
	Kind   string                   `json:"kind"`
	String string                   `json:"string"`
	Number wireValue                `json:"number"`
	Fields []structuredLoggingField `json:"fields"`
	Error  *structuredLoggingError  `json:"error"`
}

type structuredLoggingError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Stack   string `json:"stack"`
}

type structuredLoggingResult struct {
	Pre       structuredLoggingPre        `json:"pre"`
	Factories []structuredFactorySnapshot `json:"factories"`
	Calls     []structuredCallSnapshot    `json:"calls"`
	Streams   []loggingStreamSnapshot     `json:"streams"`
}

type structuredLoggingPre struct {
	HasInstance bool `json:"hasInstance"`
	AddError    any  `json:"addError"`
}

type structuredFactorySnapshot struct {
	Error    any                       `json:"error"`
	Root     bool                      `json:"root"`
	Bindings []structuredFieldSnapshot `json:"bindings"`
}

type structuredFieldSnapshot struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

type structuredCallSnapshot struct {
	Error     any   `json:"error"`
	Mutations []any `json:"mutations"`
}

func handleStructuredLogging(decoder *json.Decoder) (any, error) {
	var request structuredLoggingRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode structured logging request: %w", err)
	}
	factory := logging.NewFactory(logging.Config{
		Clock: func() time.Time { return time.UnixMilli(request.ClockMS) },
		PID:   request.PID, Hostname: request.Hostname,
	})
	result := structuredLoggingResult{
		Pre:       structuredLoggingPre{HasInstance: factory.GetInstance() != nil},
		Factories: make([]structuredFactorySnapshot, 0, len(request.Options)),
		Calls:     make([]structuredCallSnapshot, 0, len(request.Calls)),
	}
	if err := factory.Add(logging.Destination{}); err != nil {
		result.Pre.AddError = err.Error()
	}

	loggers := make([]*logging.Logger, len(request.Options))
	for index, wireOption := range request.Options {
		option, err := decodeStructuredOption(wireOption)
		if err != nil {
			return nil, err
		}
		logger, err := factory.Logger(option)
		loggers[index] = logger
		snapshot := structuredFactorySnapshot{
			Error: nil, Bindings: []structuredFieldSnapshot{},
		}
		if err != nil {
			snapshot.Error = "Error: " + err.Error()
		} else {
			snapshot.Root = logger == factory.GetInstance()
			snapshot.Bindings = snapshotStructuredFields(logger.Bindings())
		}
		result.Factories = append(result.Factories, snapshot)
	}

	streams := make([]*recordingWriter, len(request.Destinations))
	for index, level := range request.Destinations {
		streams[index] = &recordingWriter{}
		if err := factory.Add(logging.Destination{
			MinLevel: logging.Level(level), Writer: streams[index],
		}); err != nil {
			return nil, err
		}
	}

	for _, call := range request.Calls {
		if call.Target < 0 || call.Target >= len(loggers) || loggers[call.Target] == nil {
			return nil, fmt.Errorf("invalid structured logger target %d", call.Target)
		}
		arguments, err := decodeStructuredArguments(call.Arguments)
		if err != nil {
			return nil, err
		}
		callErr := loggers[call.Target].LogArgs(logging.Level(call.Level), arguments)
		result.Calls = append(result.Calls, structuredCallSnapshot{
			Error:     structuredLoggingCallError(callErr),
			Mutations: snapshotStructuredMutations(arguments),
		})
	}
	result.Streams = snapshotLoggingStreams(request.Destinations, streams)
	return result, nil
}

func decodeStructuredOption(value structuredLoggingOption) (logging.Option, error) {
	option := logging.Option{Kind: logging.OptionKind(value.Kind), String: value.String}
	fields, err := decodeStructuredFields(value.Fields)
	option.Fields = fields
	return option, err
}

func decodeStructuredArguments(values []structuredLoggingArgument) ([]logging.Argument, error) {
	result := make([]logging.Argument, len(values))
	for index, value := range values {
		argument := logging.Argument{
			Kind: logging.ArgumentKind(value.Kind), String: value.String,
		}
		var err error
		argument.Fields, err = decodeStructuredFields(value.Fields)
		if err != nil {
			return nil, err
		}
		if value.Kind == string(logging.ArgumentNumber) {
			decoded, decodeErr := value.Number.decode()
			if decodeErr != nil {
				return nil, decodeErr
			}
			var ok bool
			argument.Number, ok = decoded.(float64)
			if !ok {
				return nil, errors.New("structured logging number must be numeric")
			}
		}
		if value.Error != nil {
			argument.Error = &logging.ErrorValue{
				Type: value.Error.Type, Message: value.Error.Message,
				Stack: value.Error.Stack,
			}
		}
		result[index] = argument
	}
	return result, nil
}

func decodeStructuredFields(values []structuredLoggingField) (logging.Object, error) {
	result := make(logging.Object, len(values))
	for index, value := range values {
		decoded, err := value.Value.decode()
		if err != nil {
			return nil, err
		}
		result[index] = logging.Field{
			Name: value.Name, Value: structuredLoggingValue(decoded),
		}
	}
	return result, nil
}

func structuredLoggingValue(value any) any {
	switch value := value.(type) {
	case common.Undefined:
		return logging.Undefined{}
	case common.JSObject:
		result := make(logging.Object, len(value.Properties))
		for index, property := range value.Properties {
			result[index] = logging.Field{
				Name: property.Name, Value: structuredLoggingValue(property.Value),
			}
		}
		return result
	case []any:
		result := make([]any, len(value))
		for index, item := range value {
			result[index] = structuredLoggingValue(item)
		}
		return result
	default:
		return value
	}
}

func snapshotStructuredFields(fields logging.Object) []structuredFieldSnapshot {
	result := make([]structuredFieldSnapshot, len(fields))
	for index, field := range fields {
		result[index] = structuredFieldSnapshot{Name: field.Name, Value: field.Value}
	}
	return result
}

func snapshotStructuredMutations(arguments []logging.Argument) []any {
	result := make([]any, len(arguments))
	for index, argument := range arguments {
		switch argument.Kind {
		case logging.ArgumentError:
			if argument.Error != nil {
				result[index] = argument.Error.Stack
				if argument.Error.StackLines != nil {
					result[index] = argument.Error.StackLines
				}
			}
		case logging.ArgumentObject:
			for _, field := range argument.Fields {
				if field.Name == "stack" {
					result[index] = field.Value
				}
			}
		}
	}
	return result
}

func structuredLoggingCallError(err error) any {
	if err == nil {
		return nil
	}
	if errors.Is(err, logging.ErrNullArgument) ||
		errors.Is(err, logging.ErrUndefinedArgument) {
		return "TypeError: " + err.Error()
	}
	return "Error: " + err.Error()
}

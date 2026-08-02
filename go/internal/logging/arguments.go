package logging

import (
	"errors"
	"strings"
)

type ArgumentKind string

const (
	ArgumentUndefined ArgumentKind = "undefined"
	ArgumentNull      ArgumentKind = "null"
	ArgumentString    ArgumentKind = "string"
	ArgumentNumber    ArgumentKind = "number"
	ArgumentObject    ArgumentKind = "object"
	ArgumentError     ArgumentKind = "error"
)

type Argument struct {
	Kind   ArgumentKind
	String string
	Number float64
	Fields Object
	Error  *ErrorValue
}

var (
	//lint:ignore ST1005 Matches the exact JavaScript TypeError text.
	ErrNullArgument = errors.New(
		"Cannot read properties of null (reading 'message')",
	)
	//lint:ignore ST1005 Matches the exact JavaScript TypeError text.
	ErrUndefinedArgument = errors.New(
		"Cannot read properties of undefined (reading 'message')",
	)
)

func (logger *Logger) LogArgs(level Level, arguments []Argument) error {
	if len(arguments) >= 2 && arguments[0].Kind == ArgumentNumber {
		return logger.Duration(
			level,
			arguments[0].Number,
			argumentMessage(arguments[1]),
			nil,
		)
	}
	if len(arguments) >= 2 {
		switch arguments[0].Kind {
		case ArgumentNull:
			return ErrNullArgument
		case ArgumentUndefined:
			return ErrUndefinedArgument
		case ArgumentError:
			return logger.LogError(
				level,
				arguments[0].Error,
				argumentMessage(arguments[1]),
				true,
			)
		case ArgumentObject:
			splitObjectStack(arguments[0].Fields)
			return logger.emit(
				level,
				arguments[0].Fields,
				argumentMessage(arguments[1]),
				true,
			)
		}
	}
	if len(arguments) == 0 {
		return logger.emit(level, nil, nil, false)
	}
	argument := arguments[0]
	switch argument.Kind {
	case ArgumentUndefined:
		return logger.emit(level, nil, nil, false)
	case ArgumentNull:
		return logger.emit(level, nil, nil, true)
	case ArgumentString:
		return logger.emit(level, nil, argument.String, true)
	case ArgumentNumber:
		return logger.emit(level, nil, argument.Number, true)
	case ArgumentObject:
		return logger.emit(level, argument.Fields, nil, false)
	case ArgumentError:
		return logger.LogError(level, argument.Error, "", false)
	default:
		return logger.emit(level, nil, nil, false)
	}
}

func argumentMessage(argument Argument) string {
	if argument.Kind == ArgumentString {
		return argument.String
	}
	return ""
}

func splitObjectStack(fields Object) {
	messageIsString := false
	stackIndex := -1
	for index, field := range fields {
		switch field.Name {
		case "message":
			_, messageIsString = field.Value.(string)
		case "stack":
			if _, ok := field.Value.(string); ok {
				stackIndex = index
			}
		}
	}
	if !messageIsString || stackIndex < 0 {
		return
	}
	stack := fields[stackIndex].Value.(string)
	fields[stackIndex].Value = strings.Split(stack, "\n")
}

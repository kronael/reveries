package logging

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"
)

type lineInput struct {
	Level      Level
	Time       time.Time
	PID        int
	Hostname   string
	Bindings   Object
	Fields     Object
	Message    any
	HasMessage bool
}

func encodeLine(input lineInput) ([]byte, error) {
	var output bytes.Buffer
	output.WriteByte('{')
	wrote := false
	base := Object{
		{Name: "level", Value: int(input.Level)},
		{Name: "time", Value: input.Time.UTC().Format("2006-01-02T15:04:05.000Z")},
		{Name: "pid", Value: input.PID},
		{Name: "hostname", Value: input.Hostname},
	}
	if err := appendFields(&output, base, &wrote); err != nil {
		return nil, err
	}
	if err := appendFields(&output, input.Bindings, &wrote); err != nil {
		return nil, err
	}
	levelName := any(input.Level.String())
	for _, field := range input.Fields {
		if field.Name == "levelName" {
			levelName = field.Value
		}
	}
	if err := appendFields(&output, Object{{
		Name: "levelName", Value: levelName,
	}}, &wrote); err != nil {
		return nil, err
	}
	if err := appendFieldsExcept(&output, input.Fields, &wrote, "levelName"); err != nil {
		return nil, err
	}
	if input.HasMessage {
		if err := appendFields(&output, Object{{
			Name: "msg", Value: input.Message,
		}}, &wrote); err != nil {
			return nil, err
		}
	}
	output.WriteString("}\n")
	return output.Bytes(), nil
}

func appendFieldsExcept(
	output *bytes.Buffer,
	fields Object,
	wrote *bool,
	excluded string,
) error {
	filtered := make(Object, 0, len(fields))
	for _, field := range fields {
		if field.Name != excluded {
			filtered = append(filtered, field)
		}
	}
	return appendFields(output, filtered, wrote)
}

func appendFields(output *bytes.Buffer, fields Object, wrote *bool) error {
	for _, field := range fields {
		if _, undefined := field.Value.(Undefined); undefined {
			continue
		}
		if *wrote {
			output.WriteByte(',')
		}
		*wrote = true
		if err := appendJSON(output, field.Name); err != nil {
			return err
		}
		output.WriteByte(':')
		if err := appendJSON(output, field.Value); err != nil {
			return fmt.Errorf("encode log field %q: %w", field.Name, err)
		}
	}
	return nil
}

func appendJSON(output *bytes.Buffer, value any) error {
	switch value := value.(type) {
	case nil:
		output.WriteString("null")
		return nil
	case Undefined:
		output.WriteString("null")
		return nil
	case string:
		appendJSONString(output, value)
		return nil
	case bool:
		output.WriteString(strconv.FormatBool(value))
		return nil
	case int:
		output.WriteString(strconv.Itoa(value))
		return nil
	case Object:
		output.WriteByte('{')
		wrote := false
		if err := appendFields(output, value, &wrote); err != nil {
			return err
		}
		output.WriteByte('}')
		return nil
	case []any:
		output.WriteByte('[')
		for index, item := range value {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := appendJSON(output, item); err != nil {
				return err
			}
		}
		output.WriteByte(']')
		return nil
	case []string:
		output.WriteByte('[')
		for index, item := range value {
			if index > 0 {
				output.WriteByte(',')
			}
			appendJSONString(output, item)
		}
		output.WriteByte(']')
		return nil
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) {
			output.WriteString("null")
			return nil
		}
		appendJSNumber(output, value)
		return nil
	}
	encoded, err := marshalJSON(value)
	if err != nil {
		return err
	}
	output.Write(encoded)
	return nil
}

func appendJSONString(output *bytes.Buffer, value string) {
	const hex = "0123456789abcdef"
	output.WriteByte('"')
	for _, character := range value {
		switch character {
		case '"', '\\':
			output.WriteByte('\\')
			output.WriteRune(character)
		case '\b':
			output.WriteString(`\b`)
		case '\t':
			output.WriteString(`\t`)
		case '\n':
			output.WriteString(`\n`)
		case '\f':
			output.WriteString(`\f`)
		case '\r':
			output.WriteString(`\r`)
		default:
			if character < 0x20 {
				output.WriteString(`\u00`)
				output.WriteByte(hex[character>>4])
				output.WriteByte(hex[character&0xf])
			} else {
				output.WriteRune(character)
			}
		}
	}
	output.WriteByte('"')
}

func appendJSNumber(output *bytes.Buffer, value float64) {
	if value == 0 {
		output.WriteByte('0')
		return
	}
	format := byte('f')
	absolute := math.Abs(value)
	if absolute < 1e-6 || absolute >= 1e21 {
		format = 'e'
	}
	encoded := strconv.FormatFloat(value, format, -1, 64)
	if format == 'e' {
		exponent := bytes.LastIndexByte([]byte(encoded), 'e')
		zero := exponent + 2
		for zero+1 < len(encoded) && encoded[zero] == '0' {
			encoded = encoded[:zero] + encoded[zero+1:]
		}
	}
	output.WriteString(encoded)
}

func marshalJSON(value any) ([]byte, error) {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(output.Bytes(), []byte{'\n'}), nil
}

func (level Level) String() string {
	switch level {
	case LevelTrace:
		return "trace"
	case LevelDebug:
		return "debug"
	case LevelInfo:
		return "info"
	case LevelWarn:
		return "warn"
	case LevelError:
		return "error"
	case LevelFatal:
		return "fatal"
	default:
		return strconv.Itoa(int(level))
	}
}

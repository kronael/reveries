package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"time"
	"unicode/utf16"
)

type Clock func() time.Time

type StoragePaths struct {
	Dir    string `json:"dir"`
	Prefix string `json:"prefix"`
}

type Entry struct {
	IndexName string   `json:"indexName"`
	Filename  string   `json:"filename"`
	SHA1Sum   string   `json:"sha1sum"`
	Files     []string `json:"files"`
	Meta      Metadata `json:"meta"`
}

type EntryFiles struct {
	Files []string `json:"files"`
	Meta  Metadata `json:"meta"`
}

type rawProperty struct {
	name  string
	value json.RawMessage
}

type rawObject struct {
	properties []rawProperty
	indices    map[string]int
}

func parseRawObject(data []byte) (rawObject, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return rawObject{}, err
	}
	if token != json.Delim('{') {
		return rawObject{}, errors.New("JSON value is not an object")
	}
	result := rawObject{indices: make(map[string]int)}
	for decoder.More() {
		nameToken, err := decoder.Token()
		if err != nil {
			return rawObject{}, err
		}
		name, ok := nameToken.(string)
		if !ok {
			return rawObject{}, fmt.Errorf("JSON object key is %T", nameToken)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return rawObject{}, err
		}
		value, err = compactRaw(value)
		if err != nil {
			return rawObject{}, fmt.Errorf("decode property %q: %w", name, err)
		}
		result.set(name, value)
	}
	if _, err := decoder.Token(); err != nil {
		return rawObject{}, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return rawObject{}, errors.New("unexpected trailing JSON token")
		}
		return rawObject{}, err
	}
	return result, nil
}

func compactRaw(value json.RawMessage) (json.RawMessage, error) {
	var output bytes.Buffer
	if err := json.Compact(&output, value); err != nil {
		return nil, err
	}
	return append(json.RawMessage(nil), output.Bytes()...), nil
}

func (object *rawObject) set(name string, value json.RawMessage) {
	if object.indices == nil {
		object.indices = make(map[string]int)
	}
	if index, ok := object.indices[name]; ok {
		object.properties[index].value = append(json.RawMessage(nil), value...)
		return
	}
	object.indices[name] = len(object.properties)
	object.properties = append(object.properties, rawProperty{
		name: name, value: append(json.RawMessage(nil), value...),
	})
}

func (object rawObject) get(name string) (json.RawMessage, bool) {
	index, ok := object.indices[name]
	if !ok {
		return nil, false
	}
	return append(json.RawMessage(nil), object.properties[index].value...), true
}

func (object rawObject) names() []string {
	properties := append([]rawProperty(nil), object.properties...)
	sort.SliceStable(properties, func(left, right int) bool {
		leftIndex, leftOK := jsArrayIndex(properties[left].name)
		rightIndex, rightOK := jsArrayIndex(properties[right].name)
		switch {
		case leftOK && rightOK:
			return leftIndex < rightIndex
		case leftOK:
			return true
		case rightOK:
			return false
		default:
			return false
		}
	})
	result := make([]string, len(properties))
	for index, property := range properties {
		result[index] = property.name
	}
	return result
}

func (object rawObject) marshalJSON() ([]byte, error) {
	var output bytes.Buffer
	output.WriteByte('{')
	for index, name := range object.names() {
		if index > 0 {
			output.WriteByte(',')
		}
		appendJSONString(&output, name)
		output.WriteByte(':')
		value, _ := object.get(name)
		output.Write(value)
	}
	output.WriteByte('}')
	return output.Bytes(), nil
}

func jsArrayIndex(value string) (uint64, bool) {
	if value == "" || value != "0" && value[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(value, 10, 32)
	return index, err == nil && index < 0xffffffff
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
				output.WriteByte(hex[byte(character)>>4])
				output.WriteByte(hex[byte(character)&0x0f])
			} else {
				output.WriteRune(character)
			}
		}
	}
	output.WriteByte('"')
}

func appendStringArray(output *bytes.Buffer, values []string) {
	output.WriteByte('[')
	for index, value := range values {
		if index > 0 {
			output.WriteByte(',')
		}
		appendJSONString(output, value)
	}
	output.WriteByte(']')
}

func isoTime(clock Clock) string {
	if clock == nil {
		clock = time.Now
	}
	return clock().UTC().Format("2006-01-02T15:04:05.000Z")
}

func compareUTF16(left, right string) int {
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

package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type jsonKind uint8

const (
	jsonNull jsonKind = iota
	jsonBool
	jsonNumber
	jsonString
	jsonArray
	jsonObject
)

type jsonValue struct {
	kind       jsonKind
	boolValue  bool
	number     float64
	text       string
	units      []uint16
	array      []*jsonValue
	properties []jsonProperty
}

type jsonProperty struct {
	name      string
	nameUnits []uint16
	value     *jsonValue
}

type jsonStringCursor struct {
	values [][]uint16
	index  int
}

func decodeJSJSON(data []byte) (*jsonValue, error) {
	stringsInSource, err := scanJSONStrings(data)
	if err != nil {
		return nil, err
	}
	cursor := &jsonStringCursor{values: stringsInSource}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := readJSONValue(decoder, cursor)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("unexpected trailing JSON value")
		}
		return nil, err
	}
	if cursor.index != len(cursor.values) {
		return nil, errors.New("JSON string token mismatch")
	}
	return value, nil
}

func readJSONValue(decoder *json.Decoder, cursor *jsonStringCursor) (*jsonValue, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token := token.(type) {
	case nil:
		return &jsonValue{kind: jsonNull}, nil
	case bool:
		return &jsonValue{kind: jsonBool, boolValue: token}, nil
	case string:
		units, err := cursor.next()
		if err != nil {
			return nil, err
		}
		return &jsonValue{
			kind: jsonString, text: string(utf16.Decode(units)), units: units,
		}, nil
	case json.Number:
		number, err := strconv.ParseFloat(string(token), 64)
		var numberError *strconv.NumError
		if err != nil && (!errors.As(err, &numberError) || numberError.Err != strconv.ErrRange) {
			return nil, err
		}
		return &jsonValue{kind: jsonNumber, number: number}, nil
	case json.Delim:
		switch token {
		case '[':
			return readJSONArray(decoder, cursor)
		case '{':
			return readJSONObject(decoder, cursor)
		}
	}
	return nil, fmt.Errorf("unexpected JSON token %v", token)
}

func readJSONArray(decoder *json.Decoder, cursor *jsonStringCursor) (*jsonValue, error) {
	value := &jsonValue{kind: jsonArray, array: make([]*jsonValue, 0)}
	for decoder.More() {
		child, err := readJSONValue(decoder, cursor)
		if err != nil {
			return nil, err
		}
		value.array = append(value.array, child)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return value, nil
}

func readJSONObject(decoder *json.Decoder, cursor *jsonStringCursor) (*jsonValue, error) {
	value := &jsonValue{kind: jsonObject, properties: make([]jsonProperty, 0)}
	indices := make(map[string]int)
	for decoder.More() {
		nameToken, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := nameToken.(string)
		if !ok {
			return nil, fmt.Errorf("JSON object key is %T", nameToken)
		}
		nameUnits, err := cursor.next()
		if err != nil {
			return nil, err
		}
		child, err := readJSONValue(decoder, cursor)
		if err != nil {
			return nil, err
		}
		key := unitsKey(nameUnits)
		if index, exists := indices[key]; exists {
			value.properties[index].value = child
		} else {
			indices[key] = len(value.properties)
			value.properties = append(value.properties, jsonProperty{
				name: name, nameUnits: nameUnits, value: child,
			})
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return value, nil
}

func (value *jsonValue) clone() *jsonValue {
	if value == nil {
		return nil
	}
	result := *value
	result.units = append([]uint16(nil), value.units...)
	result.array = make([]*jsonValue, len(value.array))
	for index, child := range value.array {
		result.array[index] = child.clone()
	}
	result.properties = make([]jsonProperty, len(value.properties))
	for index, property := range value.properties {
		result.properties[index] = jsonProperty{
			name:      property.name,
			nameUnits: append([]uint16(nil), property.nameUnits...),
			value:     property.value.clone(),
		}
	}
	return &result
}

func (value *jsonValue) property(name string) (*jsonValue, bool) {
	if value == nil || value.kind != jsonObject {
		return nil, false
	}
	target := utf16.Encode([]rune(name))
	for _, property := range value.properties {
		if common.CompareJSUnits(property.nameUnits, target) == 0 {
			return property.value, true
		}
	}
	return nil, false
}

func (value *jsonValue) set(name string, child *jsonValue) {
	if value.kind != jsonObject {
		value.kind = jsonObject
		value.array = nil
		value.properties = nil
	}
	nameUnits := utf16.Encode([]rune(name))
	for index := range value.properties {
		if common.CompareJSUnits(value.properties[index].nameUnits, nameUnits) == 0 {
			value.properties[index].value = child
			return
		}
	}
	value.properties = append(value.properties, jsonProperty{
		name: name, nameUnits: nameUnits, value: child,
	})
}

func (value *jsonValue) marshal() []byte {
	var result strings.Builder
	value.write(&result)
	return []byte(result.String())
}

func (value *jsonValue) write(result *strings.Builder) {
	switch value.kind {
	case jsonNull:
		result.WriteString("null")
	case jsonBool:
		result.WriteString(strconv.FormatBool(value.boolValue))
	case jsonNumber:
		if math.IsNaN(value.number) || math.IsInf(value.number, 0) {
			result.WriteString("null")
		} else {
			result.WriteString(common.JSNumberToString(value.number))
		}
	case jsonString:
		result.WriteString(common.QuoteJSUnits(value.units))
	case jsonArray:
		result.WriteByte('[')
		for index, child := range value.array {
			if index > 0 {
				result.WriteByte(',')
			}
			child.write(result)
		}
		result.WriteByte(']')
	case jsonObject:
		result.WriteByte('{')
		for index, property := range orderedProperties(value.properties) {
			if index > 0 {
				result.WriteByte(',')
			}
			result.WriteString(common.QuoteJSUnits(property.nameUnits))
			result.WriteByte(':')
			property.value.write(result)
		}
		result.WriteByte('}')
	}
}

func orderedProperties(properties []jsonProperty) []jsonProperty {
	indices := make([]jsonProperty, 0, len(properties))
	stringsInOrder := make([]jsonProperty, 0, len(properties))
	for _, property := range properties {
		if _, ok := arrayIndexUnits(property.nameUnits); ok {
			indices = append(indices, property)
		} else {
			stringsInOrder = append(stringsInOrder, property)
		}
	}
	sort.Slice(indices, func(left, right int) bool {
		leftIndex, _ := arrayIndexUnits(indices[left].nameUnits)
		rightIndex, _ := arrayIndexUnits(indices[right].nameUnits)
		return leftIndex < rightIndex
	})
	return append(indices, stringsInOrder...)
}

func arrayIndex(value string) (uint64, bool) {
	if value == "" || value != "0" && value[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(value, 10, 32)
	return index, err == nil && index < 0xffffffff
}

func arrayIndexUnits(units []uint16) (uint64, bool) {
	if len(units) == 0 {
		return 0, false
	}
	value := make([]byte, len(units))
	for index, unit := range units {
		if unit > 0x7f {
			return 0, false
		}
		value[index] = byte(unit)
	}
	return arrayIndex(string(value))
}

func jsonValueOf(value any) (*jsonValue, error) {
	data, err := marshalJSON(value)
	if err != nil {
		return nil, err
	}
	return decodeJSJSON(data)
}

func (value *jsonValue) truthy() bool {
	if value == nil {
		return false
	}
	switch value.kind {
	case jsonNull:
		return false
	case jsonBool:
		return value.boolValue
	case jsonNumber:
		return value.number != 0 && !math.IsNaN(value.number)
	case jsonString:
		return value.text != ""
	default:
		return true
	}
}

func (value *jsonValue) jsString() string {
	if value == nil {
		return "undefined"
	}
	switch value.kind {
	case jsonNull:
		return "null"
	case jsonBool:
		return strconv.FormatBool(value.boolValue)
	case jsonNumber:
		return common.JSNumberToString(value.number)
	case jsonString:
		return value.text
	case jsonArray:
		parts := make([]string, len(value.array))
		for index, child := range value.array {
			if child.kind != jsonNull {
				parts[index] = child.jsString()
			}
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

func (value *jsonValue) propertyKey() string {
	if value != nil && value.kind == jsonString {
		return unitsKey(value.units)
	}
	return unitsKey(utf16.Encode([]rune(value.jsString())))
}

func (value *jsonValue) primitive() *jsonValue {
	if value == nil || value.kind != jsonArray && value.kind != jsonObject {
		return value
	}
	text := value.jsString()
	return &jsonValue{
		kind: jsonString, text: text, units: utf16.Encode([]rune(text)),
	}
}

func (value *jsonValue) numberValue() float64 {
	if value == nil {
		return math.NaN()
	}
	switch value.kind {
	case jsonNull:
		return 0
	case jsonBool:
		if value.boolValue {
			return 1
		}
		return 0
	case jsonNumber:
		return value.number
	case jsonString:
		return common.JSToNumber(value.text)
	default:
		return common.JSToNumber(value.jsString())
	}
}

func (value *jsonValue) less(other *jsonValue) bool {
	left := value.primitive()
	right := other.primitive()
	if left != nil && right != nil &&
		left.kind == jsonString && right.kind == jsonString {
		return common.CompareJSUnits(left.units, right.units) < 0
	}
	leftNumber := left.numberValue()
	rightNumber := right.numberValue()
	return !math.IsNaN(leftNumber) && !math.IsNaN(rightNumber) &&
		leftNumber < rightNumber
}

func (cursor *jsonStringCursor) next() ([]uint16, error) {
	if cursor.index >= len(cursor.values) {
		return nil, errors.New("missing JSON string token")
	}
	value := cursor.values[cursor.index]
	cursor.index++
	return append([]uint16(nil), value...), nil
}

func scanJSONStrings(data []byte) ([][]uint16, error) {
	result := make([][]uint16, 0)
	for index := 0; index < len(data); {
		if data[index] != '"' {
			index++
			continue
		}
		value, next, err := scanJSONString(data, index+1)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
		index = next
	}
	return result, nil
}

func scanJSONString(data []byte, index int) ([]uint16, int, error) {
	units := make([]uint16, 0)
	for index < len(data) {
		if data[index] == '"' {
			return units, index + 1, nil
		}
		if data[index] == '\\' {
			if index+1 >= len(data) {
				return nil, 0, errors.New("unterminated JSON escape")
			}
			escape := data[index+1]
			if escape == 'u' {
				if index+6 > len(data) {
					return nil, 0, errors.New("short JSON unicode escape")
				}
				unit, ok := parseHexUnit(data[index+2 : index+6])
				if !ok {
					return nil, 0, errors.New("invalid JSON unicode escape")
				}
				units = append(units, unit)
				index += 6
				continue
			}
			mapped, ok := simpleEscape(escape)
			if !ok {
				return nil, 0, errors.New("invalid JSON escape")
			}
			units = append(units, mapped)
			index += 2
			continue
		}
		r, size := utf8.DecodeRune(data[index:])
		if r == utf8.RuneError && size == 1 {
			return nil, 0, errors.New("invalid UTF-8 in JSON string")
		}
		units = append(units, utf16.Encode([]rune{r})...)
		index += size
	}
	return nil, 0, errors.New("unterminated JSON string")
}

func parseHexUnit(value []byte) (uint16, bool) {
	result := uint16(0)
	for _, digit := range value {
		result <<= 4
		switch {
		case digit >= '0' && digit <= '9':
			result |= uint16(digit - '0')
		case digit >= 'a' && digit <= 'f':
			result |= uint16(digit-'a') + 10
		case digit >= 'A' && digit <= 'F':
			result |= uint16(digit-'A') + 10
		default:
			return 0, false
		}
	}
	return result, true
}

func simpleEscape(value byte) (uint16, bool) {
	switch value {
	case '"', '\\', '/':
		return uint16(value), true
	case 'b':
		return '\b', true
	case 'f':
		return '\f', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	default:
		return 0, false
	}
}

func unitsKey(units []uint16) string {
	value := make([]byte, len(units)*2)
	for index, unit := range units {
		value[index*2] = byte(unit >> 8)
		value[index*2+1] = byte(unit)
	}
	return string(value)
}

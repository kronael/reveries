package query

import (
	"errors"
	"math"
	"strings"
	"unicode/utf16"

	"github.com/kronael/reveries/go/internal/common"
)

var errNotReadable = errors.New("cannot read properties of an entry value")

// StringifyEntry renders the text a bare word in a query is matched against:
// the entry's id prefix, type, date, camera, first file name, place, tags,
// object classes and face expressions and ages, lowercased.
//
// It fails when an entry id is not a string, its first file is missing, or a
// list contains null.
func StringifyEntry(fields map[string]any) (string, error) {
	field := func(key string) any { return common.JSProperty(fields, key) }

	id, ok := field("id").(string)
	if !ok {
		return "", errNotReadable
	}

	date := ""
	if common.JSTruthy(field("date")) {
		text, ok := field("date").(string)
		if !ok {
			return "", errNotReadable
		}
		date = utf16Prefix(text, 10)
	}

	filename := any("")
	if common.JSTruthy(field("files")) {
		name, err := firstFilename(field("files"))
		if err != nil {
			return "", err
		}
		filename = name
	}

	parts := []any{
		utf16Prefix(id, 10),
		field("type"),
		date,
		field("make"),
		field("model"),
		filename,
		field("description"),
		field("country"),
		field("state"),
		field("city"),
		field("road"),
	}

	if tags := field("tags"); common.JSTruthy(tags) {
		if list, ok := tags.([]any); ok {
			parts = append(parts, list...)
		} else {
			parts = append(parts, tags)
		}
	}

	objects, err := listOf(field("objects"))
	if err != nil {
		return "", err
	}
	classes := make([]any, len(objects))
	for index, object := range objects {
		value, err := propertyOf(object, "class")
		if err != nil {
			return "", err
		}
		classes[index] = value
	}
	parts = append(parts, uniqueValues(classes)...)

	faces, err := listOf(field("faces"))
	if err != nil {
		return "", err
	}
	expressions := []any{}
	ages := []any{}
	for _, face := range faces {
		value, err := propertyOf(face, "expressions")
		if err != nil {
			return "", err
		}
		if list, ok := value.([]any); ok {
			expressions = append(expressions, list...)
		} else {
			expressions = append(expressions, value)
		}
		age, err := propertyOf(face, "age")
		if err != nil {
			return "", err
		}
		ages = append(ages, decade(age))
	}
	parts = append(parts, uniqueValues(expressions)...)
	parts = append(parts, uniqueValues(ages)...)

	texts := make([]string, len(parts))
	for index, part := range parts {
		if _, undefined := part.(common.Undefined); undefined || part == nil {
			continue
		}
		texts[index] = concatString(part)
	}
	return ToLower(strings.Join(texts, " ")), nil
}

func utf16Prefix(text string, length int) string {
	units := utf16.Encode([]rune(text))
	if len(units) <= length {
		return text
	}
	return string(utf16.Decode(units[:length]))
}

func firstFilename(files any) (any, error) {
	var first any
	switch typed := files.(type) {
	case []any:
		if len(typed) == 0 {
			return nil, errNotReadable
		}
		first = typed[0]
	case string:
		return common.Undefined{}, nil
	case map[string]any:
		value, exists := typed["0"]
		if !exists {
			return nil, errNotReadable
		}
		first = value
	default:
		return nil, errNotReadable
	}
	return propertyOf(first, "filename")
}

func propertyOf(value any, name string) (any, error) {
	if value == nil {
		return nil, errNotReadable
	}
	object, ok := value.(map[string]any)
	if !ok {
		return common.Undefined{}, nil
	}
	return common.JSProperty(object, name), nil
}

func listOf(value any) ([]any, error) {
	if !common.JSTruthy(value) {
		return nil, nil
	}
	list, ok := value.([]any)
	if !ok {
		return nil, errNotReadable
	}
	return list, nil
}

func uniqueValues(values []any) []any {
	unique := []any{}
	for index, value := range values {
		first := 0
		for first < len(values) && !valuesEqual(values[first], value) {
			first++
		}
		if first == index {
			unique = append(unique, value)
		}
	}
	return unique
}

func decade(age any) string {
	var number float64
	switch value := age.(type) {
	case float64:
		number = value
	case string:
		number = common.JSToNumber(value)
	default:
		number = math.NaN()
	}
	tens := math.Trunc(number/10) * 10
	return common.JSNumberToString(tens) + "s"
}

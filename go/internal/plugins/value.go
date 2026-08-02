package plugins

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// Func marks a JavaScript function value. Decoded plugin objects carry it
// wherever the oracle would hold a callable.
type Func struct{}

// Undefined marks an absent property. A nil value models JavaScript null,
// which Yup rejects differently from a missing property.
type Undefined struct{}

var jsWhitespacePattern = regexp.MustCompile(`\s`)

func isUndefined(value any) bool {
	if value == nil {
		return false
	}
	_, undefined := value.(Undefined)
	return undefined
}

func property(object map[string]any, name string) any {
	value, exists := object[name]
	if !exists {
		return Undefined{}
	}
	return value
}

func isFunction(value any) bool {
	_, function := value.(Func)
	return function
}

func isObjectLike(value any) bool {
	switch value.(type) {
	case map[string]any, []any:
		return true
	default:
		return false
	}
}

// truthy mirrors JavaScript's ToBoolean for decoded JSON values.
func truthy(value any) bool {
	switch typed := value.(type) {
	case nil, Undefined:
		return false
	case bool:
		return typed
	case float64:
		return typed != 0 && !math.IsNaN(typed)
	case string:
		return typed != ""
	default:
		return true
	}
}

// castString mirrors Yup's string coercion. Arrays and values whose toString
// yields "[object Object]" are left untouched so they fail the type check. The
// second result reports whether coercion replaced the value, which decides
// whether a type error names the original.
func castString(value any) (any, bool) {
	switch typed := value.(type) {
	case string:
		return typed, false
	case bool:
		if typed {
			return "true", true
		}
		return "false", true
	case float64:
		return common.JSNumberToString(typed), true
	default:
		return value, false
	}
}

// castNumber mirrors Yup's number coercion: strings lose all whitespace and an
// empty remainder becomes NaN, everything else runs through parseFloat.
func castNumber(value any) (any, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, false
	case string:
		stripped := jsWhitespacePattern.ReplaceAllString(typed, "")
		if stripped == "" {
			return math.NaN(), true
		}
		return common.JSToNumber(stripped), true
	default:
		return math.NaN(), true
	}
}

func isNumber(value any) bool {
	number, ok := value.(float64)
	return ok && !math.IsNaN(number)
}

// printValue mirrors Yup's printValue helper used in validation messages.
//
// Objects with more than one property print their keys in Go's sorted map
// order rather than the oracle's insertion order. Reaching that difference
// requires a plugin to pass a multi-property object where a string, number, or
// array is expected; parity fixtures stay clear of it. See BUGS.md RV9.
func printValue(value any) string {
	if simple, ok := printSimpleValue(value); ok {
		return simple
	}

	buffer := &strings.Builder{}
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(replaceForPrint(value)); err != nil {
		return ""
	}
	return strings.TrimSuffix(buffer.String(), "\n")
}

func printSimpleValue(value any) (string, bool) {
	switch typed := value.(type) {
	case nil:
		return "null", true
	case Undefined:
		return "undefined", true
	case float64:
		return printNumber(typed), true
	case string:
		return `"` + typed + `"`, true
	case bool:
		if typed {
			return "true", true
		}
		return "false", true
	case Func:
		return "[Function anonymous]", true
	default:
		return "", false
	}
}

func printNumber(value float64) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case value == 0 && math.Signbit(value):
		return "-0"
	default:
		return common.JSNumberToString(value)
	}
}

// replaceForPrint mirrors the JSON.stringify replacer Yup passes: every nested
// value that prints simply is replaced by its printed form before encoding.
func replaceForPrint(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, nested := range typed {
			result[key] = replaceNested(nested)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, nested := range typed {
			result[index] = replaceNested(nested)
		}
		return result
	default:
		return typed
	}
}

func replaceNested(value any) any {
	if simple, ok := printSimpleValue(value); ok {
		return simple
	}
	return replaceForPrint(value)
}

// jsLength reports the length property JavaScript exposes on strings and
// arrays. Every other value has none.
func jsLength(value any) (int, bool) {
	switch typed := value.(type) {
	case string:
		return len(utf16.Encode([]rune(typed))), true
	case []any:
		return len(typed), true
	default:
		return 0, false
	}
}

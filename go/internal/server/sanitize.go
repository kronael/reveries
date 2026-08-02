package server

import (
	"math"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// ParseIntJS mirrors parseInt with radix ten: the value is converted to a
// string, leading whitespace and an optional sign are consumed, and parsing
// stops at the first character that is not a digit. A value with no leading
// digits is not a number.
func ParseIntJS(value any) (float64, bool) {
	text := jsToString(value)
	text = strings.TrimLeftFunc(text, isJSWhitespace)

	index := 0
	negative := false
	if index < len(text) && (text[index] == '+' || text[index] == '-') {
		negative = text[index] == '-'
		index++
	}

	start := index
	for index < len(text) && text[index] >= '0' && text[index] <= '9' {
		index++
	}
	if index == start {
		return math.NaN(), false
	}

	number := common.JSToNumber(text[start:index])
	if negative {
		number = -number
	}
	return number, true
}

func isJSWhitespace(value rune) bool {
	switch value {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u00a0', '\ufeff':
		return true
	}
	return value >= '\u2000' && value <= '\u200a' ||
		value == '\u1680' || value == '\u2028' || value == '\u2029' ||
		value == '\u202f' || value == '\u205f' || value == '\u3000'
}

// jsToString renders a query value the way string conversion would.
func jsToString(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case common.Undefined:
		return "undefined"
	case string:
		return typed
	case float64:
		return common.JSNumberToString(typed)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, len(typed))
		for index, item := range typed {
			if item == nil {
				continue
			}
			parts[index] = jsToString(item)
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

// SanitizeInt clamps a query parameter into a range, falling back to a default
// when it is not a number.
func SanitizeInt(value any, minimum, maximum, defaultValue float64) float64 {
	number, ok := ParseIntJS(value)
	if !ok {
		return defaultValue
	}
	return math.Max(minimum, math.Min(number, maximum))
}

// DatabasePage is the slice of entries a database request answers with.
type DatabasePage struct {
	Offset float64
	Limit  float64
}

// DatabasePageOf derives the offset and limit of a database request. The
// default limit is the whole database, while an unparsable limit falls back to
// the first ten entries.
func DatabasePageOf(offset, limit any, length float64) DatabasePage {
	return DatabasePage{
		Offset: SanitizeInt(offset, 0, length, 0),
		Limit:  SanitizeInt(limit, math.Min(10, length), length, length),
	}
}

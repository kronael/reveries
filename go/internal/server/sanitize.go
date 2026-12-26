package server

import (
	"math"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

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
// when it is not an integer.
func SanitizeInt(value any, minimum, maximum, defaultValue float64) float64 {
	var number float64
	switch typed := value.(type) {
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return defaultValue
		}
		number = float64(parsed)
	case float64:
		number = math.Trunc(typed)
	default:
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

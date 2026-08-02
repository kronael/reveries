package query

import (
	"regexp"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var (
	numberPattern = regexp.MustCompile(`^\d+$`)
	floatPattern  = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	datePattern   = regexp.MustCompile(`^\d{4}(-\d{2}(-\d{2})?)?$`)
)

// ToLower lowercases a value, rendering anything that is not a string the way
// string concatenation would.
func ToLower(value any) string {
	if text, ok := value.(string); ok {
		return strings.ToLower(text)
	}
	return concatString(value)
}

func concatString(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return common.JSNumberToString(typed)
	case []any:
		parts := make([]string, len(typed))
		for index, item := range typed {
			if item == nil {
				continue
			}
			parts[index] = concatString(item)
		}
		return strings.Join(parts, ",")
	case map[string]any:
		return "[object Object]"
	default:
		return "undefined"
	}
}

// DateField reports a numeric field of an ISO date string.
//
// A date too short for the field yields an empty slice, which converts to zero
// rather than to not a number. An unknown key has no value at all.
func DateField(date, key string) (float64, bool) {
	bounds := map[string][2]int{
		"year":   {0, 4},
		"month":  {5, 7},
		"day":    {8, 10},
		"hour":   {11, 13},
		"minute": {14, 16},
	}
	bound, ok := bounds[key]
	if !ok {
		return 0, false
	}
	return common.JSToNumber(sliceString(date, bound[0], bound[1])), true
}

// sliceString mirrors String.slice, which clamps rather than failing.
func sliceString(value string, start, end int) string {
	if start > len(value) {
		start = len(value)
	}
	if end > len(value) {
		end = len(value)
	}
	if end < start {
		end = start
	}
	return value[start:end]
}

// IsNumberText reports whether a value is written as a whole number.
func IsNumberText(value string) bool {
	return numberPattern.MatchString(value)
}

// IsFloatText reports whether a value is written as a number.
func IsFloatText(value string) bool {
	return floatPattern.MatchString(value)
}

// IsDateText reports whether a value is written as a date, which may name only
// its year or only its year and month.
func IsDateText(value string) bool {
	return datePattern.MatchString(value)
}

// Basename reports the part of a path after its last separator.
func Basename(file string) string {
	position := strings.LastIndex(file, "/")
	if position < 0 {
		return file
	}
	return file[position+1:]
}

// Dirname reports the part of a path before its last separator. A path with no
// separator has no directory.
func Dirname(file string) string {
	position := strings.LastIndex(file, "/")
	if position < 0 {
		return ""
	}
	return file[:position]
}

// Extension reports the part of a name after its last dot.
//
// A name with no dot reports the whole name, which differs from the extractor
// helper of the same purpose; a query for an extension therefore matches a
// file that has none by its full name.
func Extension(file string) string {
	position := strings.LastIndex(file, ".")
	if position < 0 {
		return file
	}
	return file[position+1:]
}

// MatchesValue reports whether an entry's text contains the needle, which is
// how a bare word in a query is applied.
func MatchesValue(text, needle string) bool {
	return strings.Contains(text, needle)
}

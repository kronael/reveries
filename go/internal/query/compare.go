package query

import (
	"regexp"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var (
	durationPattern = regexp.MustCompile(`^((\d+)|(((\d{1,2}:)?\d{1,2}:)?\d{1,2}))$`)
	ratioPattern    = regexp.MustCompile(`^((\d+(\.\d+)?)|(([1-9][0-9]*)/([1-9][0-9]*)))$`)
	bytesPattern    = regexp.MustCompile(`^(\d+)(([kKmMgGtT])[bB]?)?$`)
)

// ParseDuration reads a duration written as seconds, as minutes and seconds,
// or as hours, minutes and seconds.
func ParseDuration(value string) (float64, bool) {
	match := durationPattern.FindStringSubmatch(value)
	if match == nil {
		return 0, false
	}
	if match[2] != "" {
		return common.JSToNumber(match[2]), true
	}

	total := float64(0)
	for _, part := range strings.Split(match[3], ":") {
		total = total*60 + common.JSToNumber(part)
	}
	return total, true
}

// ParseRatio reads an aspect ratio written as a number or as a fraction.
func ParseRatio(value string) (float64, bool) {
	match := ratioPattern.FindStringSubmatch(value)
	if match == nil {
		return 0, false
	}
	if match[2] != "" {
		return common.JSToNumber(match[2]), true
	}
	return common.JSToNumber(match[5]) / common.JSToNumber(match[6]), true
}

// byteUnits are the size suffixes a query accepts.
var byteUnits = map[string]float64{
	"k": 1 << 10,
	"m": 1 << 20,
	"g": 1 << 30,
	"t": (1 << 30) * 1024,
}

// ParseBytes reads a file size written with an optional unit suffix.
func ParseBytes(value string) (float64, bool) {
	match := bytesPattern.FindStringSubmatch(value)
	if match == nil {
		return 0, false
	}
	factor := float64(1)
	if match[3] != "" {
		factor = byteUnits[strings.ToLower(match[3])]
	}
	return common.JSToNumber(match[1]) * factor, true
}

// CompareNumbers applies a comparison operator to two numbers. An unknown
// operator matches nothing.
func CompareNumbers(value float64, op string, right float64) bool {
	switch op {
	case "=":
		return value == right
	case ">":
		return value > right
	case ">=":
		return value >= right
	case "<":
		return value < right
	case "<=":
		return value <= right
	case "!=":
		return value != right
	default:
		return false
	}
}

// CompareText applies a comparison operator to two strings, where the loose
// operator asks whether the value contains the other.
func CompareText(value, op, right string) bool {
	switch op {
	case "=":
		return value == right
	case ">":
		return value > right
	case ">=":
		return value >= right
	case "<":
		return value < right
	case "<=":
		return value <= right
	case "!=":
		return value != right
	case "~":
		return strings.Contains(value, right)
	default:
		return false
	}
}

// CompareTextList applies a comparison to every value of a list, matching when
// any of them does.
//
// An entry without the list at all matches only the negated operator, so a
// query for what an entry is not includes entries that have nothing.
func CompareTextList(values []string, op, right string, present bool) bool {
	if !present {
		return op == "!="
	}

	if op == "!=" {
		for _, value := range values {
			if value == right {
				return false
			}
		}
		return true
	}

	for _, value := range values {
		if op == "~" {
			if strings.Contains(ToLower(value), ToLower(right)) {
				return true
			}
			continue
		}
		if CompareText(value, op, right) {
			return true
		}
	}
	return false
}

// CompareNumberList applies a numeric comparison to every value of a list.
func CompareNumberList(values []float64, op string, right float64, present bool) bool {
	if !present {
		return op == "!="
	}

	if op == "!=" {
		for _, value := range values {
			if value == right {
				return false
			}
		}
		return true
	}

	for _, value := range values {
		if CompareNumbers(value, op, right) {
			return true
		}
	}
	return false
}

// UnknownCompareMessage is what a comparison reports for a key, operator or
// value it cannot use.
//
// The message names the value through a misspelled property, so it always
// reads as undefined. See BUGS.md RV23.
func UnknownCompareMessage(key, op string) string {
	return "Unknown cmp mapping. key=" + key + ", op=" + op +
		" or value='undefined' is unknown"
}

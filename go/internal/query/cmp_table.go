package query

import (
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

// DateKeys are the parts of a date a query can compare.
var DateKeys = []string{"year", "month", "day", "hour", "minute"}

var (
	textOps    = []string{"=", "!=", "~"}
	numericOps = []string{"=", "<", "<=", ">", ">=", "!="}
	equalOps   = []string{"=", "!="}
)

// entryTest reports whether the fields of an entry satisfy one comparison.
type entryTest func(entry map[string]any) bool

// compareRule is what one key serves: its operators, the values it takes and
// how it reads an entry.
type compareRule struct {
	ops     []string
	accepts func(value string) bool
	matches func(entry map[string]any, key, op, value string) bool
}

var (
	lowerText = compareRule{ops: textOps, matches: matchLowerText}
	dateField = compareRule{ops: numericOps, accepts: IsNumberText, matches: matchDateField}
	wholeSize = compareRule{ops: numericOps, accepts: IsNumberText, matches: matchNumber}
	location  = compareRule{ops: numericOps, accepts: IsFloatText, matches: matchNumber}
)

var compareRules = map[string]compareRule{
	"id":          {ops: textOps, matches: matchID},
	"model":       lowerText,
	"make":        lowerText,
	"description": lowerText,
	"country":     lowerText,
	"state":       lowerText,
	"city":        lowerText,
	"road":        lowerText,
	"type":        {ops: equalOps, accepts: isEntryType, matches: matchExactText},
	"index":       matchFiles(func(file map[string]any) string { return fileText(file, "index") }),
	"file":        matchFiles(func(file map[string]any) string { return fileText(file, "filename") }),
	"path":        matchFiles(func(file map[string]any) string { return Dirname(fileText(file, "filename")) }),
	"filename":    matchFiles(func(file map[string]any) string { return Basename(fileText(file, "filename")) }),
	"ext":         {ops: textOps, matches: matchExtension},
	"filesize":    {ops: numericOps, accepts: parses(ParseBytes), matches: matchFileSize},
	"year":        dateField,
	"month":       dateField,
	"day":         dateField,
	"hour":        dateField,
	"minute":      dateField,
	"date":        {ops: numericOps, accepts: IsDateText, matches: matchDate},
	"width":       wholeSize,
	"height":      wholeSize,
	"iso":         wholeSize,
	"latitude":    location,
	"longitude":   location,
	"ratio":       {ops: numericOps, accepts: parses(ParseRatio), matches: matchRatio},
	"duration":    {ops: numericOps, accepts: parses(ParseDuration), matches: matchDuration},
	"tag":         {ops: textOps, matches: matchTag},
	"object":      {ops: textOps, matches: matchObject},
	"text":        {ops: textOps, matches: matchRecognizedText},
}

// newComparison builds the test of a comparison, or nil for a key, operator or
// value nothing serves.
func newComparison(key, op, value string) entryTest {
	rule, known := compareRules[key]
	if !known || !slices.Contains(rule.ops, op) || rule.accepts != nil && !rule.accepts(value) {
		return nil
	}
	return func(entry map[string]any) bool { return rule.matches(entry, key, op, value) }
}

// CompareEntry reports whether an entry satisfies a comparison.
//
// A comparison nothing serves matches everything, so an unusable query widens
// the result rather than emptying it.
func CompareEntry(entry map[string]any, key, op, value string) bool {
	test := newComparison(key, op, value)
	return test == nil || test(entry)
}

func isEntryType(value string) bool {
	return value == "image" || value == "rawImage" || value == "video"
}

func parses(parse func(string) (float64, bool)) func(string) bool {
	return func(value string) bool { _, ok := parse(value); return ok }
}

// matchID never matches a value shorter than five characters, so a stray word
// cannot select the whole library.
func matchID(entry map[string]any, _, op, value string) bool {
	if len([]rune(value)) < 5 {
		return false
	}
	id := ToLower(entry["id"])
	switch op {
	case "=":
		return strings.HasPrefix(id, value)
	case "!=":
		return !strings.HasPrefix(id, value)
	default:
		return strings.Contains(id, ToLower(value))
	}
}

func matchLowerText(entry map[string]any, key, op, value string) bool {
	return CompareText(ToLower(entry[key]), op, ToLower(value))
}

func matchExactText(entry map[string]any, key, op, value string) bool {
	text, _ := entry[key].(string)
	return CompareText(text, op, value)
}

func fileText(file map[string]any, field string) string {
	text, _ := file[field].(string)
	return text
}

// matchFiles compares one text of every file of an entry.
func matchFiles(read func(file map[string]any) string) compareRule {
	return compareRule{ops: textOps, matches: func(entry map[string]any, _, op, value string) bool {
		return compareFileTexts(entry, op, value, read)
	}}
}

func matchExtension(entry map[string]any, _, op, value string) bool {
	return compareFileTexts(entry, op, ToLower(value), func(file map[string]any) string {
		return ToLower(Extension(fileText(file, "filename")))
	})
}

func compareFileTexts(entry map[string]any, op, value string, read func(file map[string]any) string) bool {
	files, present := entryList(entry, "files")
	values := []string{}
	for _, file := range files {
		object, _ := file.(map[string]any)
		values = append(values, read(object))
	}
	return CompareTextList(values, op, value, present)
}

func matchFileSize(entry map[string]any, _, op, value string) bool {
	right, _ := ParseBytes(value)
	files, present := entryList(entry, "files")
	sizes := []float64{}
	for _, file := range files {
		object, _ := file.(map[string]any)
		size, _ := object["size"].(float64)
		sizes = append(sizes, size)
	}
	return CompareNumberList(sizes, op, right, present)
}

func matchDateField(entry map[string]any, key, op, value string) bool {
	date, _ := entry["date"].(string)
	field, _ := DateField(date, key)
	return CompareNumbers(field, op, jsNumber(value))
}

func matchDate(entry map[string]any, _, op, value string) bool {
	date, _ := entry["date"].(string)
	return CompareText(sliceString(date, 0, 10), op, value)
}

func matchNumber(entry map[string]any, key, op, value string) bool {
	number, ok := entry[key].(float64)
	if !ok {
		return op == "!="
	}
	return CompareNumbers(number, op, jsNumber(value))
}

func matchRatio(entry map[string]any, _, op, value string) bool {
	width, hasWidth := entry["width"].(float64)
	height, hasHeight := entry["height"].(float64)
	if !hasWidth || !hasHeight || width <= 0 || height <= 0 {
		return false
	}
	right, _ := ParseRatio(value)
	return CompareNumbers(width/height, op, right)
}

func matchDuration(entry map[string]any, key, op, value string) bool {
	duration, ok := entry[key].(float64)
	if !ok {
		return op == "!="
	}
	right, _ := ParseDuration(value)
	return CompareNumbers(duration, op, right)
}

func matchTag(entry map[string]any, _, op, value string) bool {
	tags, present := entryList(entry, "tags")
	if !present {
		return op == "!="
	}
	right := ToLower(value)
	for _, tag := range tags {
		text := ToLower(tag)
		if op == "!=" {
			if text == right {
				return false
			}
		} else if CompareText(text, op, right) {
			return true
		}
	}
	return op == "!="
}

func matchObject(entry map[string]any, _, op, value string) bool {
	objects, present := entryList(entry, "objects")
	values := make([]string, len(objects))
	for index, object := range objects {
		fields, _ := object.(map[string]any)
		values[index] = ToLower(fields["class"])
	}
	return CompareTextList(values, op, ToLower(value), present)
}

func matchRecognizedText(entry map[string]any, _, op, value string) bool {
	return compareRecognizedText(recognizedText(entry), op, foldPhrase(value))
}

func entryList(entry map[string]any, key string) ([]any, bool) {
	if entry == nil {
		return nil, false
	}
	value, exists := entry[key]
	if !exists || value == nil {
		return nil, false
	}
	list, ok := value.([]any)
	if !ok {
		return nil, true
	}
	return list, true
}

// jsNumber converts a written value the way the unary plus does.
func jsNumber(value string) float64 {
	return common.JSToNumber(value)
}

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

// lowerCache is ToLower of the texts of entries, each kept: a query of many
// terms reads the same entry values over and over. A nil cache keeps nothing.
type lowerCache map[string]string

func (cache lowerCache) text(text string) string {
	lowered, known := cache[text]
	if !known {
		lowered = strings.ToLower(text)
		if cache != nil {
			cache[text] = lowered
		}
	}
	return lowered
}

func (cache lowerCache) value(value any) string {
	if text, ok := value.(string); ok {
		return cache.text(text)
	}
	return ToLower(value)
}

// compareRule is what one key serves: its operators, the values it takes and
// its test. test reads the value of the query once, and the test it returns
// runs on every entry.
type compareRule struct {
	ops     []string
	accepts func(value string) bool
	test    func(key, op, value string, lower lowerCache) entryTest
}

var (
	lowerText = compareRule{ops: textOps, test: matchLowerText}
	dateField = compareRule{ops: numericOps, accepts: IsNumberText, test: matchDateField}
	wholeSize = compareRule{ops: numericOps, accepts: IsNumberText, test: matchNumber}
	location  = compareRule{ops: numericOps, accepts: IsFloatText, test: matchNumber}
)

var compareRules = map[string]compareRule{
	"id":          {ops: textOps, test: matchID},
	"model":       lowerText,
	"make":        lowerText,
	"description": lowerText,
	"country":     lowerText,
	"state":       lowerText,
	"city":        lowerText,
	"road":        lowerText,
	"type":        {ops: equalOps, accepts: isEntryType, test: matchExactText},
	"index":       matchFiles(func(file map[string]any) string { return fileText(file, "index") }),
	"file":        matchFiles(func(file map[string]any) string { return fileText(file, "filename") }),
	"path":        {ops: textOps, test: matchPath},
	"filename":    matchFiles(func(file map[string]any) string { return Basename(fileText(file, "filename")) }),
	"ext":         {ops: textOps, test: matchExtension},
	"filesize":    {ops: numericOps, accepts: parses(ParseBytes), test: matchFileSize},
	"year":        dateField,
	"month":       dateField,
	"day":         dateField,
	"hour":        dateField,
	"minute":      dateField,
	"date":        {ops: numericOps, accepts: IsDateText, test: matchDate},
	"width":       wholeSize,
	"height":      wholeSize,
	"iso":         wholeSize,
	"latitude":    location,
	"longitude":   location,
	"ratio":       {ops: numericOps, accepts: parses(ParseRatio), test: matchRatio},
	"duration":    {ops: numericOps, accepts: parses(ParseDuration), test: matchDuration},
	"tag":         {ops: textOps, test: matchTag},
	"object":      {ops: textOps, test: matchObject},
	"text":        {ops: textOps, test: matchRecognizedText},
}

// newComparison builds the test of a comparison, or nil for a key, operator or
// value nothing serves.
func newComparison(key, op, value string, lower lowerCache) entryTest {
	rule, known := compareRules[key]
	if !known || !slices.Contains(rule.ops, op) || rule.accepts != nil && !rule.accepts(value) {
		return nil
	}
	return rule.test(key, op, value, lower)
}

// CompareEntry reports whether an entry satisfies a comparison.
//
// A comparison nothing serves matches everything, so an unusable query widens
// the result rather than emptying it.
func CompareEntry(entry map[string]any, key, op, value string) bool {
	test := newComparison(key, op, value, nil)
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
func matchID(_, op, value string, lower lowerCache) entryTest {
	long := len([]rune(value)) >= 5
	lowered := ToLower(value)
	return func(entry map[string]any) bool {
		if !long {
			return false
		}
		id := lower.value(entry["id"])
		switch op {
		case "=":
			return strings.HasPrefix(id, value)
		case "!=":
			return !strings.HasPrefix(id, value)
		default:
			return strings.Contains(id, lowered)
		}
	}
}

func matchLowerText(key, op, value string, lower lowerCache) entryTest {
	right := ToLower(value)
	return func(entry map[string]any) bool { return CompareText(lower.value(entry[key]), op, right) }
}

func matchExactText(key, op, value string, _ lowerCache) entryTest {
	return func(entry map[string]any) bool {
		text, _ := entry[key].(string)
		return CompareText(text, op, value)
	}
}

func fileText(file map[string]any, field string) string {
	text, _ := file[field].(string)
	return text
}

// matchFiles compares one text of every file of an entry.
func matchFiles(read func(file map[string]any) string) compareRule {
	return compareRule{ops: textOps, test: func(_, op, value string, lower lowerCache) entryTest {
		if op != "~" {
			return compareFileTexts(op, value, read)
		}
		return compareFileTexts(op, ToLower(value), func(file map[string]any) string {
			return lower.text(read(file))
		})
	}}
}

// matchPath takes a photo below a folder as one of that folder.
func matchPath(key, op, value string, lower lowerCache) entryTest {
	folder := value
	// In a "contains" the slash counts: "trips/" is not in "trips-private".
	if op != "~" {
		folder = strings.TrimSuffix(value, "/")
	}
	return matchFiles(func(file map[string]any) string {
		path := Dirname(fileText(file, "filename"))
		if op != "~" && strings.HasPrefix(path, folder+"/") {
			return folder
		}
		return path
	}).test(key, op, folder, lower)
}

func matchExtension(_, op, value string, lower lowerCache) entryTest {
	return compareFileTexts(op, ToLower(value), func(file map[string]any) string {
		return lower.text(Extension(fileText(file, "filename")))
	})
}

func compareFileTexts(op, value string, read func(file map[string]any) string) entryTest {
	return func(entry map[string]any) bool {
		files, present := entryList(entry, "files")
		// Room for the files of most photos, so that a term allocates nothing.
		values := make([]string, 0, 4)
		for _, file := range files {
			object, _ := file.(map[string]any)
			values = append(values, read(object))
		}
		return CompareTextList(values, op, value, present)
	}
}

func matchFileSize(_, op, value string, _ lowerCache) entryTest {
	right, _ := ParseBytes(value)
	return func(entry map[string]any) bool {
		files, present := entryList(entry, "files")
		sizes := make([]float64, 0, 4)
		for _, file := range files {
			object, _ := file.(map[string]any)
			size, _ := object["size"].(float64)
			sizes = append(sizes, size)
		}
		return CompareNumberList(sizes, op, right, present)
	}
}

func matchDateField(key, op, value string, _ lowerCache) entryTest {
	right := jsNumber(value)
	return func(entry map[string]any) bool {
		date, _ := entry["date"].(string)
		field, _ := DateField(date, key)
		return CompareNumbers(field, op, right)
	}
}

func matchDate(_, op, value string, _ lowerCache) entryTest {
	return func(entry map[string]any) bool {
		date, _ := entry["date"].(string)
		return CompareText(sliceString(date, 0, 10), op, value)
	}
}

func matchNumber(key, op, value string, _ lowerCache) entryTest {
	right := jsNumber(value)
	return func(entry map[string]any) bool {
		number, ok := entry[key].(float64)
		if !ok {
			return op == "!="
		}
		return CompareNumbers(number, op, right)
	}
}

func matchRatio(_, op, value string, _ lowerCache) entryTest {
	right, _ := ParseRatio(value)
	return func(entry map[string]any) bool {
		width, hasWidth := entry["width"].(float64)
		height, hasHeight := entry["height"].(float64)
		if !hasWidth || !hasHeight || width <= 0 || height <= 0 {
			return false
		}
		return CompareNumbers(width/height, op, right)
	}
}

func matchDuration(key, op, value string, _ lowerCache) entryTest {
	right, _ := ParseDuration(value)
	return func(entry map[string]any) bool {
		duration, ok := entry[key].(float64)
		if !ok {
			return op == "!="
		}
		return CompareNumbers(duration, op, right)
	}
}

func matchTag(_, op, value string, lower lowerCache) entryTest {
	right := ToLower(value)
	return func(entry map[string]any) bool {
		tags, present := entryList(entry, "tags")
		if !present {
			return op == "!="
		}
		for _, tag := range tags {
			text := lower.value(tag)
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
}

func matchObject(_, op, value string, lower lowerCache) entryTest {
	right := ToLower(value)
	return func(entry map[string]any) bool {
		objects, present := entryList(entry, "objects")
		// Room for the objects of most photos, so that a term allocates nothing.
		values := make([]string, 0, 8)
		for _, object := range objects {
			fields, _ := object.(map[string]any)
			values = append(values, lower.value(fields["class"]))
		}
		return CompareTextList(values, op, right, present)
	}
}

func matchRecognizedText(_, op, value string, _ lowerCache) entryTest {
	right := foldPhrase(value)
	return func(entry map[string]any) bool {
		return compareRecognizedText(recognizedText(entry), op, right)
	}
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

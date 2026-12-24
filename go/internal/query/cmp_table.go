package query

import (
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

// DateKeys are the parts of a date a query can compare.
var DateKeys = []string{"year", "month", "day", "hour", "minute"}

// CompareKind is how a comparison reads an entry.
type CompareKind int

const (
	// CompareUnsupported marks a key, operator and value the table cannot
	// serve, which matches everything.
	CompareUnsupported CompareKind = iota
	CompareIDPrefix
	CompareIDNotPrefix
	CompareIDContains
	CompareLowerText
	CompareExactText
	CompareFileIndex
	CompareFileName
	CompareFilePath
	CompareFileBasename
	CompareFileExtension
	CompareFileSize
	CompareDateField
	CompareDate
	CompareNumericField
	CompareRatio
	CompareDuration
	CompareTag
	CompareObject
	CompareRecognizedText
)

var (
	textOps    = []string{"=", "!=", "~"}
	numericOps = []string{"=", "<", "<=", ">", ">=", "!="}
	equalOps   = []string{"=", "!="}
)

// compareRule binds a set of keys and operators to a way of reading an entry.
type compareRule struct {
	keys  []string
	ops   []string
	kind  CompareKind
	match func(value string) bool
}

// compareRules are tried in order, so an earlier rule wins for a key that
// several could serve.
var compareRules = []compareRule{
	{keys: []string{"id"}, ops: []string{"="}, kind: CompareIDPrefix},
	{keys: []string{"id"}, ops: []string{"!="}, kind: CompareIDNotPrefix},
	{keys: []string{"id"}, ops: []string{"~"}, kind: CompareIDContains},
	{
		keys: []string{"model", "make", "description", "country", "state", "city", "road"},
		ops:  textOps, kind: CompareLowerText,
	},
	{
		keys: []string{"type"}, ops: equalOps, kind: CompareExactText,
		match: func(value string) bool {
			return value == "image" || value == "rawImage" || value == "video"
		},
	},
	{keys: []string{"index"}, ops: textOps, kind: CompareFileIndex},
	{keys: []string{"file"}, ops: textOps, kind: CompareFileName},
	{keys: []string{"path"}, ops: textOps, kind: CompareFilePath},
	{keys: []string{"filename"}, ops: textOps, kind: CompareFileBasename},
	{keys: []string{"ext"}, ops: textOps, kind: CompareFileExtension},
	{
		keys: []string{"filesize"}, ops: numericOps, kind: CompareFileSize,
		match: func(value string) bool { _, ok := ParseBytes(value); return ok },
	},
	{
		keys: DateKeys, ops: numericOps, kind: CompareDateField,
		match: IsNumberText,
	},
	{keys: []string{"date"}, ops: numericOps, kind: CompareDate, match: IsDateText},
	{
		keys: []string{"width", "height", "iso"}, ops: numericOps,
		kind: CompareNumericField, match: IsNumberText,
	},
	{
		keys: []string{"ratio"}, ops: numericOps, kind: CompareRatio,
		match: func(value string) bool { _, ok := ParseRatio(value); return ok },
	},
	{
		keys: []string{"duration"}, ops: numericOps, kind: CompareDuration,
		match: func(value string) bool { _, ok := ParseDuration(value); return ok },
	},
	{
		keys: []string{"latitude", "longitude"}, ops: numericOps,
		kind: CompareNumericField, match: IsFloatText,
	},
	{keys: []string{"tag"}, ops: textOps, kind: CompareTag},
	{keys: []string{"object"}, ops: textOps, kind: CompareObject},
	{keys: []string{"text"}, ops: textOps, kind: CompareRecognizedText},
}

// CompareKindOf reports how a comparison reads an entry, or that it cannot.
func CompareKindOf(key, op, value string) CompareKind {
	for _, rule := range compareRules {
		if !containsText(rule.keys, key) || !containsText(rule.ops, op) {
			continue
		}
		if rule.match != nil && !rule.match(value) {
			continue
		}
		return rule.kind
	}
	return CompareUnsupported
}

func containsText(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

// CompareEntry reports whether an entry satisfies a comparison.
//
// A comparison the table cannot serve matches everything, so an unusable query
// widens the result rather than emptying it.
func CompareEntry(entry map[string]any, key, op, value string) bool {
	return compareEntry(entry, key, op, value, CompareKindOf(key, op, value))
}

func compareEntry(entry map[string]any, key, op, value string, kind CompareKind) bool {
	switch kind {
	case CompareIDPrefix, CompareIDNotPrefix, CompareIDContains:
		// An id shorter than five characters never matches, so a stray word
		// cannot select the whole library.
		if len([]rune(value)) < 5 {
			return false
		}
		id := ToLower(entry["id"])
		switch kind {
		case CompareIDPrefix:
			return strings.HasPrefix(id, value)
		case CompareIDNotPrefix:
			return !strings.HasPrefix(id, value)
		default:
			return strings.Contains(id, ToLower(value))
		}
	case CompareLowerText:
		return CompareText(ToLower(entry[key]), op, ToLower(value))
	case CompareExactText:
		text, _ := entry[key].(string)
		return CompareText(text, op, value)
	case CompareFileIndex:
		return compareFileField(entry, op, value, "index", false)
	case CompareFileName:
		return compareFileField(entry, op, value, "filename", false)
	case CompareFilePath:
		return compareFileField(entry, op, value, "dirname", false)
	case CompareFileBasename:
		return compareFileField(entry, op, value, "basename", false)
	case CompareFileExtension:
		return compareFileField(entry, op, ToLower(value), "ext", true)
	case CompareFileSize:
		right, _ := ParseBytes(value)
		files, present := entryList(entry, "files")
		sizes := []float64{}
		for _, file := range files {
			object, _ := file.(map[string]any)
			size, _ := object["size"].(float64)
			sizes = append(sizes, size)
		}
		return CompareNumberList(sizes, op, right, present)
	case CompareDateField:
		date, _ := entry["date"].(string)
		field, _ := DateField(date, key)
		return CompareNumbers(field, op, jsNumber(value))
	case CompareDate:
		date, _ := entry["date"].(string)
		return CompareText(sliceString(date, 0, 10), op, value)
	case CompareNumericField:
		number, ok := entry[key].(float64)
		if !ok {
			return op == "!="
		}
		return CompareNumbers(number, op, jsNumber(value))
	case CompareRatio:
		width, hasWidth := entry["width"].(float64)
		height, hasHeight := entry["height"].(float64)
		if !hasWidth || !hasHeight || width <= 0 || height <= 0 {
			return false
		}
		right, _ := ParseRatio(value)
		return CompareNumbers(width/height, op, right)
	case CompareDuration:
		duration, ok := entry["duration"].(float64)
		if !ok {
			return op == "!="
		}
		right, _ := ParseDuration(value)
		return CompareNumbers(duration, op, right)
	case CompareTag:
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
	case CompareObject:
		objects, present := entryList(entry, "objects")
		values := make([]string, len(objects))
		for index, object := range objects {
			entry, _ := object.(map[string]any)
			values[index] = ToLower(entry["class"])
		}
		return CompareTextList(values, op, ToLower(value), present)
	case CompareRecognizedText:
		return compareRecognizedText(recognizedText(entry), op, foldPhrase(value))
	default:
		return true
	}
}

// compareFileField compares a field of every file of an entry.
func compareFileField(
	entry map[string]any,
	op, value, field string,
	lower bool,
) bool {
	files, present := entryList(entry, "files")
	values := []string{}
	for _, file := range files {
		object, _ := file.(map[string]any)
		var text string
		switch field {
		case "index":
			text, _ = object["index"].(string)
		case "filename":
			text, _ = object["filename"].(string)
		case "dirname":
			name, _ := object["filename"].(string)
			text = Dirname(name)
		case "basename":
			name, _ := object["filename"].(string)
			text = Basename(name)
		case "ext":
			name, _ := object["filename"].(string)
			text = Extension(name)
		}
		if lower {
			text = ToLower(text)
		}
		values = append(values, text)
	}
	return CompareTextList(values, op, value, present)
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

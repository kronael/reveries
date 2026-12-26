package query

import "github.com/kronael/reveries/go/internal/common"

// existsTests say per key what counts as present.
var existsTests = map[string]func(value any) bool{
	"make":      common.JSTruthy,
	"model":     common.JSTruthy,
	"country":   common.JSTruthy,
	"state":     common.JSTruthy,
	"city":      common.JSTruthy,
	"road":      common.JSTruthy,
	"latitude":  isSetCoordinate,
	"longitude": isSetCoordinate,
	"tags":      isFilledList,
	"faces":     isFilledList,
	"objects":   isFilledList,
	"files":     isFilledList,
}

// isSetCoordinate counts the origin as unset, so an entry there is not located.
func isSetCoordinate(value any) bool {
	number, ok := value.(float64)
	return ok && number != 0
}

func isFilledList(value any) bool {
	length, ok := common.JSLength(value)
	return ok && length > 0
}

// UnknownExistsMessage is what an exists query reports for a key it cannot
// test. The query then matches everything.
func UnknownExistsMessage(key string) string {
	return "Unknown exists mapping. key=" + key + " is unknown"
}

// ExistsFilter reports whether an entry satisfies an exists query.
//
// A key the query cannot test matches everything, so an unusable query widens
// the result rather than emptying it.
func ExistsFilter(entry map[string]any, key string) bool {
	test, known := existsTests[key]
	return !known || test(entryValue(entry, key))
}

// UnknownInListMessage is what a list query reports for a key it cannot test.
func UnknownInListMessage(key string) string {
	return "Unknown inList compare mapping. key=" + key + " is unknown"
}

// InListFilter reports whether an entry carries any of the given tags.
//
// Only tags can be queried this way; any other key matches everything. The
// comparison is case insensitive on both sides.
func InListFilter(entry map[string]any, key string, values []string) bool {
	if key != "tags" {
		return true
	}

	tags, ok := entryValue(entry, "tags").([]any)
	if !ok || len(tags) == 0 {
		return false
	}

	lowered := make([]string, len(values))
	for index, value := range values {
		lowered[index] = ToLower(value)
	}
	for _, tag := range tags {
		candidate := ToLower(tag)
		for _, value := range lowered {
			if candidate == value {
				return true
			}
		}
	}
	return false
}

func entryValue(entry map[string]any, key string) any {
	if entry == nil {
		return nil
	}
	return entry[key]
}

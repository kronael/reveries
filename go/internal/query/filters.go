package query

import "github.com/reveries-gallery/reveries/go/internal/common"

// existsTextKeys hold a value that simply has to be set.
var existsTextKeys = []string{"make", "model", "country", "state", "city", "road"}

// existsCoordinateKeys hold a coordinate, where the origin counts as unset.
var existsCoordinateKeys = []string{"latitude", "longitude"}

// existsListKeys hold a list that has to have something in it.
var existsListKeys = []string{"tags", "faces", "objects", "files"}

// ExistsFilterKind is how an exists query tests a key.
type ExistsFilterKind int

const (
	// ExistsUnknown marks a key the query cannot test, which matches
	// everything and reports an error.
	ExistsUnknown ExistsFilterKind = iota
	ExistsText
	ExistsCoordinate
	ExistsList
)

// ExistsFilterKindOf reports how a key is tested.
func ExistsFilterKindOf(key string) ExistsFilterKind {
	for _, candidate := range existsTextKeys {
		if candidate == key {
			return ExistsText
		}
	}
	for _, candidate := range existsCoordinateKeys {
		if candidate == key {
			return ExistsCoordinate
		}
	}
	for _, candidate := range existsListKeys {
		if candidate == key {
			return ExistsList
		}
	}
	return ExistsUnknown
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
	value := entryValue(entry, key)

	switch ExistsFilterKindOf(key) {
	case ExistsText:
		return common.JSTruthy(value)
	case ExistsCoordinate:
		// The origin counts as unset, so an entry there is not located.
		number, ok := value.(float64)
		return ok && number != 0
	case ExistsList:
		length, ok := common.JSLength(value)
		return ok && length > 0
	default:
		return true
	}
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

	// A tags value that is not a list crashes the oracle, which has a length
	// but no find. The guard is kept here as the safe behaviour on input that
	// cannot legitimately occur. See BUGS.md RV22.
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

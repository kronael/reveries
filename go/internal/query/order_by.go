package query

import (
	"sort"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// OrderDirection is which way an ordering runs.
type OrderDirection string

const (
	OrderAscending  OrderDirection = "asc"
	OrderDescending OrderDirection = "desc"
)

// orderKeyDirections are the keys an entry can be ordered by, all of which
// read newest or largest first.
var orderKeyDirections = map[string]OrderDirection{
	"date":     OrderDescending,
	"updated":  OrderDescending,
	"duration": OrderDescending,
	"width":    OrderDescending,
	"height":   OrderDescending,
	"filesize": OrderDescending,
}

// orderCountKeys are the lists whose length an entry can be ordered by.
var orderCountKeys = []string{"files", "tags", "faces", "objects"}

// UnknownOrderKeyMessage is what an ordering reports for a key it cannot read.
func UnknownOrderKeyMessage(value string) string {
	return "Unknown orderByKey mapping. value='" + value + "' is unknown"
}

// UnknownOrderFnMessage is what an ordering reports for an unknown function.
func UnknownOrderFnMessage(fn string) string {
	return "Unknown orderByFn compare mapping. fn=" + fn + " is unknown"
}

// UnknownOrderCountMessage is what a count ordering reports for a key it
// cannot count.
func UnknownOrderCountMessage(fn, value string) string {
	return "Unknown orderByFn mapping for fn=" + fn + ". value='" + value + "' is unknown"
}

// OrderScore reports the value an entry is ordered by, and which way the
// ordering runs.
//
// A key that cannot be read scores every entry the same and orders ascending,
// so the result keeps its original order rather than being rejected.
func OrderScore(entry map[string]any, key string) (float64, OrderDirection, bool) {
	direction, known := orderKeyDirections[key]
	if !known {
		return 1, OrderAscending, false
	}

	if key == "filesize" {
		files, ok := entry["files"].([]any)
		if !ok || len(files) == 0 {
			return 0, direction, true
		}
		first, ok := files[0].(map[string]any)
		if !ok {
			return 0, direction, true
		}
		size, ok := first["size"].(float64)
		if !ok {
			return 0, direction, true
		}
		return size, direction, true
	}

	value, ok := entry[key].(float64)
	if !ok {
		return 0, direction, true
	}
	return value, direction, true
}

// OrderCountScore reports the length an entry is ordered by.
func OrderCountScore(entry map[string]any, key string) (float64, OrderDirection, bool) {
	for _, candidate := range orderCountKeys {
		if candidate != key {
			continue
		}
		length, ok := common.JSLength(entry[key])
		if !ok {
			return 0, OrderDescending, true
		}
		return float64(length), OrderDescending, true
	}
	return 1, OrderAscending, false
}

// SortEntries orders entries by their score.
//
// Entries with equal scores fall back to their date, and an entry without a
// score sorts after one that has it regardless of direction.
func SortEntries(
	entries []any,
	score func(entry any) float64,
	date func(entry any) string,
	direction OrderDirection,
) []any {
	// The direction constant is inverted: ascending compares as negative.
	value := 1
	if direction == OrderAscending {
		value = -1
	}

	ordered := make([]any, len(entries))
	copy(ordered, entries)
	sort.SliceStable(ordered, func(left, right int) bool {
		return compareEntries(
			score(ordered[left]), score(ordered[right]),
			date(ordered[left]), date(ordered[right]),
			value,
		) < 0
	})
	return ordered
}

// compareEntries mirrors the comparator, which never reports two entries as
// equal: a tie falls back to the date and still returns a direction.
func compareEntries(leftScore, rightScore float64, leftDate, rightDate string, value int) int {
	if leftScore == rightScore {
		if leftDate <= rightDate {
			return value
		}
		return -value
	}
	if leftScore != 0 && rightScore != 0 {
		if leftScore < rightScore {
			return value
		}
		return -value
	}
	if leftScore != 0 {
		return -value
	}
	if rightScore != 0 {
		return value
	}
	return value
}

package query

import (
	"slices"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

func TestDateSortMatchesGenericSort(t *testing.T) {
	values := []any{
		"2026-10-12T12:00:00Z", "2026-10-12T12:00:00Z",
		"2025-02-01T00:00:00Z", "", nil, float64(0), float64(2026),
		"é", "😀", "\uffff", "2026", "2026-10", true,
	}
	for _, direction := range []string{"asc", "desc"} {
		generic := sortBy(func(entry *Entry) any { return entry.field("date") }, direction)
		fast := sortDate(direction, generic)
		entries := []*Entry{{Fields: map[string]any{}}}
		for _, value := range values {
			entries = append(entries, &Entry{Fields: map[string]any{"date": value}})
		}
		for _, left := range entries {
			for _, right := range entries {
				if got, want := fast(left, right), generic(left, right); got != want {
					t.Fatalf("%v %s %v = %v, want %v", left.Fields, direction, right.Fields, got, want)
				}
			}
		}
		want, got := slices.Clone(entries), slices.Clone(entries)
		common.SortJS(want, generic)
		common.SortJS(got, fast)
		if !slices.Equal(want, got) {
			t.Fatalf("%s permutation differs", direction)
		}
	}
}

func TestPreparedTagComparisonMatchesListComparison(t *testing.T) {
	for _, tags := range [][]any{nil, {}, {"Beach", "é"}, {"beach", "BEACH"}, {nil, float64(2)}} {
		for _, op := range textOps {
			for _, value := range []string{"beach", "BEA", "é", "null", "2", ""} {
				fields := map[string]any{}
				if tags != nil {
					fields["tags"] = tags
				}
				values := make([]string, len(tags))
				for index, tag := range tags {
					values[index] = ToLower(tag)
				}
				want := CompareTextList(values, op, ToLower(value), tags != nil)
				got := compareEntry(fields, "tag", op, value, CompareTag)
				if got != want {
					t.Fatalf("%v %s %q = %v, want %v", tags, op, value, got, want)
				}
			}
		}
	}
}

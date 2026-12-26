package query

import (
	"cmp"
	"slices"
	"testing"
)

func TestDateSortMatchesGenericSort(t *testing.T) {
	values := []any{
		"2026-10-12T12:00:00Z", "2025-02-01T00:00:00Z",
		"é", "😀", "\uffff", "2026", "2026-10",
	}
	for _, direction := range []string{"asc", "desc"} {
		generic := sortBy(func(entry *Entry) any { return entry.field("date") }, direction)
		fast := sortDate(direction)
		entries := make([]*Entry, 0, len(values))
		for _, value := range values {
			entries = append(entries, &Entry{Fields: map[string]any{"date": value}})
		}
		for _, left := range entries {
			for _, right := range entries {
				if left == right {
					continue
				}
				if got, want := cmp.Compare(fast(left, right), 0), cmp.Compare(generic(left, right), 0); got != want {
					t.Fatalf("%v %s %v = %v, want %v", left.Fields, direction, right.Fields, got, want)
				}
			}
		}
		want, got := slices.Clone(entries), slices.Clone(entries)
		compareInt := func(fn func(*Entry, *Entry) float64) func(*Entry, *Entry) int {
			return func(left, right *Entry) int {
				value := fn(left, right)
				switch {
				case value < 0:
					return -1
				case value > 0:
					return 1
				default:
					return 0
				}
			}
		}
		slices.SortStableFunc(want, compareInt(generic))
		slices.SortStableFunc(got, compareInt(fast))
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

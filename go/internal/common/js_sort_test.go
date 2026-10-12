package common

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

func indices(length int) []int {
	order := make([]int, length)
	for index := range order {
		order[index] = index
	}
	return order
}

// The expected permutations were captured from Array.prototype.sort on Node 22.
func TestSortJSMatchesV8ForAnArbitraryComparator(t *testing.T) {
	order := indices(100)
	SortJS(order, func(left, right int) float64 {
		return float64((int64(left)*2654435761+int64(right)*40503)%7 - 3)
	})

	want := []int{
		0, 64, 71, 78, 92, 99, 4, 7, 19, 53, 60, 67, 74, 81, 88, 95, 22, 29, 33,
		36, 43, 47, 50, 51, 96, 89, 82, 75, 68, 61, 54, 85, 11, 18, 25, 52, 59,
		66, 73, 80, 87, 94, 1, 8, 2, 97, 90, 83, 76, 69, 62, 55, 5, 32, 39, 46,
		3, 98, 91, 84, 77, 70, 63, 56, 57, 9, 10, 16, 17, 23, 24, 30, 31, 37, 38,
		44, 45, 58, 65, 72, 79, 86, 93, 48, 41, 34, 27, 20, 13, 6, 12, 49, 42, 35,
		28, 21, 14, 15, 40, 26,
	}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v", order)
	}
}

func TestSortJSMatchesV8ForAComparatorThatNeverTies(t *testing.T) {
	items := [][2]int{
		{0, 5}, {2, 0}, {1, 1}, {3, 5}, {0, 1}, {1, 5}, {1, 1}, {1, 0}, {2, 3},
		{1, 5}, {1, 1}, {1, 0}, {3, 5}, {1, 1}, {0, 5}, {3, 1}, {1, 4}, {1, 2},
		{2, 3}, {3, 1}, {0, 4}, {3, 1}, {2, 2}, {0, 2}, {3, 2}, {0, 0}, {2, 3},
		{0, 3}, {3, 1}, {3, 2}, {1, 2}, {2, 3}, {2, 0}, {0, 2}, {2, 0}, {3, 2},
		{0, 3}, {1, 4}, {1, 2}, {1, 1}, {2, 4}, {0, 4}, {0, 0}, {1, 0}, {0, 0},
		{0, 5}, {2, 1}, {2, 5}, {0, 1}, {2, 0}, {0, 5}, {2, 0}, {3, 2}, {3, 4},
		{1, 4}, {2, 4}, {3, 5}, {2, 4}, {1, 0}, {0, 0}, {3, 5}, {2, 2}, {3, 3},
		{1, 0}, {1, 0}, {3, 4}, {3, 5}, {3, 3}, {1, 3}, {3, 0},
	}
	order := indices(len(items))
	SortJS(order, func(left, right int) float64 {
		a, b := items[left], items[right]
		if a[0] == b[0] {
			if a[1] <= b[1] {
				return -1
			}
			return 1
		}
		if a[0] < b[0] {
			return -1
		}
		return 1
	})

	want := []int{
		59, 44, 42, 25, 48, 4, 33, 23, 36, 27, 41, 20, 50, 45, 14, 0, 64, 63, 58,
		43, 11, 7, 39, 13, 10, 6, 2, 38, 30, 17, 68, 54, 37, 16, 9, 5, 51, 49, 34,
		32, 1, 46, 61, 22, 31, 26, 18, 8, 57, 55, 40, 47, 69, 28, 21, 19, 15, 52,
		35, 29, 24, 67, 62, 65, 53, 66, 60, 56, 12, 3,
	}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v", order)
	}
}

func TestSortJSKeepsStableOrderForAConsistentComparator(t *testing.T) {
	type item struct{ key, position int }
	state := 12345
	for _, length := range []int{0, 1, 2, 5, 64, 65, 1000, 3000} {
		items := make([]item, length)
		for index := range items {
			state = (state*1103515245 + 12345) & 0x7fffffff
			items[index] = item{key: state % 17, position: index}
		}
		SortJS(items, func(left, right item) float64 {
			return float64(left.key - right.key)
		})
		sorted := slices.IsSortedFunc(items, func(left, right item) int {
			if left.key != right.key {
				return left.key - right.key
			}
			return left.position - right.position
		})
		if !sorted {
			t.Errorf("%d items were not sorted stably", length)
		}
	}
}

func TestSortJSCountsNaNAsEqual(t *testing.T) {
	order := []int{3, 1, 2}
	SortJS(order, func(int, int) float64 { return math.NaN() })
	if !reflect.DeepEqual(order, []int{3, 1, 2}) {
		t.Errorf("order = %v", order)
	}
}

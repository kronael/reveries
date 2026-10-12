package common

import (
	"testing"
	"unicode/utf16"
)

func TestUTF16ComparisonMatchesEncodedUnits(t *testing.T) {
	values := []string{"", "a", "ab", "abcdef", "b", "2026-10", "2026-11", "é", "😀", "\uffff", "\x00", "a😀", "a\uffff"}
	for _, left := range values {
		for _, right := range values {
			want := CompareJSUnits(utf16.Encode([]rune(left)), utf16.Encode([]rune(right)))
			if got := CompareUTF16(left, right); got != want {
				t.Fatalf("%q vs %q = %d, want %d", left, right, got, want)
			}
		}
	}
}

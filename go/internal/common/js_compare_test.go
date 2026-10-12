package common

import (
	"math"
	"testing"
)

// Each row is one left value against every right value, one hex digit per
// pair: bit 1 is ==, bit 2 is <, bit 4 is <=, bit 8 is ===. The digits were
// captured from Node 22.
var jsCompareValues = []any{
	nil, Undefined{}, true, false, float64(0), float64(1), math.NaN(), "", "1",
	"abc", "2026-01-01", "2026-02-01", []any{}, []any{float64(1)},
	[]any{float64(1), float64(2)}, []any{"a"}, map[string]any{}, []any{nil},
	" 5 ", "0x10",
}

var jsCompareRows = []string{
	"d1644604600046000466",
	"19000000000000000000",
	"00d00500500005000066",
	"406d5605600056000566",
	"4065d605600056000566",
	"00500d00500005000066",
	"00000000000000000000",
	"4065560d666656666566",
	"00500500d66605666000",
	"000000000d0000000000",
	"0000000006d600066000",
	"00000000060d00066000",
	"406556056666d6666466",
	"0050050056660d666000",
	"00000000066600d66000",
	"000000000600000d0000",
	"0000000006000006d000",
	"40655605666646666d66",
	"000000006666066660d6",
	"0000000066660666600d",
}

func TestJSComparisonsMatchNode(t *testing.T) {
	for row, digits := range jsCompareRows {
		for column, digit := range digits {
			bits := int(digit-'0') & 0xf
			if digit >= 'a' {
				bits = int(digit-'a') + 10
			}
			left, right := jsCompareValues[row], jsCompareValues[column]
			sameEmptyArray := row == column && row == 12
			if !sameEmptyArray {
				if got := JSLooseEqual(left, right); got != (bits&1 != 0) {
					t.Errorf("%#v == %#v = %v", left, right, got)
				}
				if got := JSStrictEqual(left, right); got != (bits&8 != 0) {
					t.Errorf("%#v === %#v = %v", left, right, got)
				}
			}
			if got := JSLess(left, right); got != (bits&2 != 0) {
				t.Errorf("%#v < %#v = %v", left, right, got)
			}
			if got := JSLessOrEqual(left, right); got != (bits&4 != 0) {
				t.Errorf("%#v <= %#v = %v", left, right, got)
			}
		}
	}
}

func TestJSToNumberValue(t *testing.T) {
	tests := []struct {
		value any
		want  float64
	}{
		{nil, 0},
		{true, 1},
		{false, 0},
		{float64(3.5), 3.5},
		{"", 0},
		{" 5 ", 5},
		{"0x10", 16},
		{[]any{}, 0},
		{[]any{float64(7)}, 7},
		{[]float64{7}, 7},
		{"35", 35},
	}
	for _, test := range tests {
		if got := JSToNumberValue(test.value); got != test.want {
			t.Errorf("ToNumber(%#v) = %v, want %v", test.value, got, test.want)
		}
	}

	for _, value := range []any{Undefined{}, "abc", []any{float64(1), float64(2)}, map[string]any{}} {
		if got := JSToNumberValue(value); !math.IsNaN(got) {
			t.Errorf("ToNumber(%#v) = %v, want NaN", value, got)
		}
	}
}

func TestJSStringComparisonUsesUTF16Order(t *testing.T) {
	astral := "\U0001F30C"
	bmp := "Ａ"
	if !JSLess(astral, bmp) {
		t.Error("a surrogate pair does not sort before U+FF21")
	}
}

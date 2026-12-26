package common

import (
	"math"
	"testing"
)

func TestToFixedRoundsHalfAwayFromZero(t *testing.T) {
	tests := []struct {
		value  float64
		digits int
		want   string
	}{
		{value: 0, digits: 7, want: "0.0000000"},
		{value: 0.5, digits: 0, want: "1"},
		{value: -0.5, digits: 0, want: "-1"},
		{value: -0.4, digits: 0, want: "-0"},
		{value: 0.75, digits: 1, want: "0.8"},
		{value: 0.85, digits: 1, want: "0.8"},
		{value: 1.005, digits: 2, want: "1.00"},
		{value: 2.675, digits: 2, want: "2.67"},
		{value: 48.1234567891, digits: 7, want: "48.1234568"},
		{value: -11.5, digits: 7, want: "-11.5000000"},
		// A negative value keeps its sign even when it rounds to zero.
		{value: -4e-8, digits: 7, want: "-0.0000000"},
		{value: 1e-7, digits: 7, want: "0.0000001"},
		{value: 123456.789, digits: 2, want: "123456.79"},
	}

	for _, test := range tests {
		if got := ToFixed(test.value, test.digits); got != test.want {
			t.Errorf("ToFixed(%v, %d) = %q, want %q",
				test.value, test.digits, got, test.want)
		}
	}

	if got := ToFixed(math.NaN(), 7); got != "NaN" {
		t.Errorf("ToFixed(NaN) = %q", got)
	}
	if got := ToFixed(math.Inf(1), 2); got != "Infinity" {
		t.Errorf("ToFixed(Inf) = %q", got)
	}
}

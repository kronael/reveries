package common

import (
	"math"
	"testing"
)

func TestSemVerPreservesJavaScriptCoercion(t *testing.T) {
	t.Parallel()

	version := NewSemVer("0x10.0b10.0o10")
	if version.Major != 16 || version.Minor != 2 || version.Patch != 8 {
		t.Fatalf("unexpected coerced version: %#v", version)
	}
	if version.String() != "16.2.8" {
		t.Fatalf("unexpected version string: %q", version.String())
	}

	invalid := NewSemVer("invalid.2")
	if !math.IsNaN(invalid.Major) || invalid.String() != "NaN.2" {
		t.Fatalf("invalid major did not propagate: %#v", invalid)
	}
}

func TestSemVerPreservesPartialVersionOrdering(t *testing.T) {
	t.Parallel()

	short := NewSemVer("1")
	long := NewSemVer("1.0")
	if !short.GreaterThan(long) || long.GreaterThan(short) {
		t.Fatal("partial version ordering lost its depth behavior")
	}
	if !short.GreaterThanOrEqual(long) || !long.GreaterThanOrEqual(short) {
		t.Fatal("partial version equality lost its symmetric wildcard behavior")
	}
}

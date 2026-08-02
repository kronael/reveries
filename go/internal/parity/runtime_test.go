package parity

import (
	"math"
	"regexp"
	"testing"
)

func TestLiveRuntimeCallsEachFallbackOnce(t *testing.T) {
	runtime := Live()
	calls := 0
	if runtime.ISO("clock", func() string { calls++; return "live" }) != "live" {
		t.Fatal("ISO fallback result changed")
	}
	if runtime.Year("year", func() int { calls++; return 2026 }) != 2026 {
		t.Fatal("year fallback result changed")
	}
	if runtime.Random("rng", func() float64 { calls++; return .25 }) != .25 {
		t.Fatal("random fallback result changed")
	}
	if runtime.UUID("id", func() string { calls++; return "uuid" }) != "uuid" {
		t.Fatal("UUID fallback result changed")
	}
	runtime.Emit("site", "key", PhaseEffect, map[string]bool{"ignored": true})
	if calls != 4 {
		t.Fatalf("fallback calls = %d, want 4", calls)
	}
}

func TestDeterministicProviders(t *testing.T) {
	runtime := New(Config{
		Component: "common",
		Seed:      42,
		EpochMS:   1709247845678,
	})
	if value := runtime.ISO("created", func() string { return "unused" }); value != "2024-02-29T23:04:05.678Z" {
		t.Fatalf("ISO = %q", value)
	}
	if value := runtime.Year("year", func() int { return -1 }); value != 2024 {
		t.Fatalf("year = %d", value)
	}
	first := Float64Hex(runtime.Random("alpha", func() float64 { return -1 }))
	runtime.Random("beta", func() float64 { return -1 })
	second := Float64Hex(runtime.Random("alpha", func() float64 { return -1 }))
	replay := New(Config{Seed: 42})
	if actual := Float64Hex(replay.Random("alpha", func() float64 { return -1 })); actual != first {
		t.Fatalf("first replay = %s, want %s", actual, first)
	}
	if actual := Float64Hex(replay.Random("alpha", func() float64 { return -1 })); actual != second {
		t.Fatalf("second replay = %s, want %s", actual, second)
	}
	uuid := replay.UUID("ids", func() string { return "unused" })
	if matched, _ := regexp.MatchString(
		`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
		uuid,
	); !matched {
		t.Fatalf("invalid deterministic UUID %q", uuid)
	}
}

func TestFloat64HexCanonicalizesSpecialValues(t *testing.T) {
	cases := map[string]string{
		Float64Hex(math.NaN()):           "7ff8000000000000",
		Float64Hex(math.Inf(1)):          "7ff0000000000000",
		Float64Hex(math.Inf(-1)):         "fff0000000000000",
		Float64Hex(math.Copysign(0, -1)): "8000000000000000",
	}
	for actual, expected := range cases {
		if actual != expected {
			t.Errorf("float bits = %s, want %s", actual, expected)
		}
	}
}

func TestCanonicalJSONAndTraceBytes(t *testing.T) {
	type namedKey string
	value := map[string]any{
		"😀":  "astral",
		"2":  math.Copysign(0, -1),
		"1":  math.NaN(),
		"01": Undefined{},
		"z":  math.Inf(1),
		"a":  math.Inf(-1),
	}
	expected := `{"1":{"$f64":"7ff8000000000000"},` +
		`"2":{"$f64":"8000000000000000"},` +
		`"01":{"$undefined":true},` +
		`"a":{"$f64":"fff0000000000000"},` +
		`"z":{"$f64":"7ff0000000000000"},"😀":"astral"}`
	if actual := CanonicalJSON(value); actual != expected {
		t.Fatalf("canonical JSON = %s\nwant = %s", actual, expected)
	}
	if actual := CanonicalJSON(map[namedKey]int{"answer": 42}); actual !=
		`{"answer":{"$f64":"4045000000000000"}}` {
		t.Fatalf("named-key canonical JSON = %s", actual)
	}
	buffer := NewBuffer(Header{Run: "run", Component: "common"})
	buffer.Emit(Event{
		Component: "common",
		Site:      "site",
		Key:       "key",
		Phase:     PhaseFinal,
		Data:      Undefined{},
	})
	if actual := buffer.String(); actual[len(actual)-1] != '\n' {
		t.Fatalf("trace missing trailing newline: %q", actual)
	}
}

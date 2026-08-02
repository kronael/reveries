package common

import (
	"errors"
	"math"
	"testing"
)

func TestPersistenceFormatting(t *testing.T) {
	t.Parallel()
	if HumanizeBytes(786.5) != "0.8KB" {
		t.Fatal("byte threshold or rounding changed")
	}
	if HumanizeDuration(3600) != "00:00" ||
		HumanizeDuration(3600.1) != "1:00:00" {
		t.Fatal("duration hour boundary changed")
	}
}

func TestSerializePreservesJavaScriptValues(t *testing.T) {
	t.Parallel()
	value := JSObject{Properties: []Property{
		{Name: "u", Value: Undefined{}},
		{Name: "n", Value: math.NaN()},
		{Name: "z", Value: math.Copysign(0, -1)},
		{Name: "s", Value: JSString{0xd800}},
	}}
	if got := Serialize(value); got !=
		`{"n":null,"s":"\ud800","u":null,"z":0}` {
		t.Fatalf("unexpected serialization: %s", got)
	}
}

func TestLRUCachePreservesFalsyReloads(t *testing.T) {
	t.Parallel()
	loads := 0
	cache := NewLRUCache[any, string](
		func(any) string { return "key" },
		func(_ any, callback func(error, any)) {
			loads++
			if loads == 1 {
				callback(nil, false)
				return
			}
			callback(nil, true)
		},
		2,
	)
	cache.GetItem(nil, func(error, any) {})
	cache.GetItem(nil, func(error, any) {})
	cache.GetItem(nil, func(error, any) {})
	if loads != 2 {
		t.Fatalf("falsy cache entry did not reload: %d loads", loads)
	}
	cache = NewLRUCache[any, string](
		func(any) string { return "key" },
		func(_ any, callback func(error, any)) { callback(errors.New("boom"), nil) },
		2,
	)
	cache.GetItem(nil, func(err error, _ any) {
		if err == nil {
			t.Fatal("loader error was swallowed")
		}
	})
}

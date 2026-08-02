package common

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
	got, err := Serialize(value)
	if err != nil {
		t.Fatal(err)
	}
	if got !=
		`{"n":null,"s":"\ud800","u":null,"z":0}` {
		t.Fatalf("unexpected serialization: %s", got)
	}
}

func TestSerializeNativeGoValues(t *testing.T) {
	t.Parallel()
	type Metadata struct {
		Date string `json:"date"`
	}
	type file struct {
		Index  int    `json:"index"`
		Name   string `json:"name"`
		Empty  string `json:"empty,omitempty"`
		Hidden string `json:"-"`
	}
	type details struct{}
	type media struct {
		Metadata
		Hash  string  `json:"hash"`
		Size  int64   `json:"size"`
		Files []file  `json:"files"`
		Info  details `json:"info,omitempty"`
		Pixel [1]int  `json:"pixel,omitempty"`
	}
	value := media{
		Metadata: Metadata{Date: "2024-01-01"},
		Hash:     "old", Size: 9007199254740993,
		Files: []file{{Index: 1, Name: "photo.jpg", Hidden: "secret"}},
	}
	got, err := Serialize(value, map[string]bool{"hash": true})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"date":"2024-01-01","files":[{"index":1,"name":"photo.jpg"}],` +
		`"info":{},"pixel":[0],"size":9007199254740992}`
	if got != want {
		t.Fatalf("unexpected native serialization: %s", got)
	}
}

func TestSerializeNativeMap(t *testing.T) {
	t.Parallel()
	got, err := Serialize(map[string]int{"b": 1, "a": 2})
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"a":2,"b":1}` {
		t.Fatalf("unexpected map serialization: %s", got)
	}
}

func TestSerializeRejectsUnsupportedAndCyclicValues(t *testing.T) {
	t.Parallel()
	if _, err := Serialize(func() {}); err == nil {
		t.Fatal("function serialization did not fail")
	}
	if _, err := Serialize(map[int]string{1: "one"}); err == nil {
		t.Fatal("non-string map key did not fail")
	}
	type node struct {
		Next *node `json:"next"`
	}
	value := &node{}
	value.Next = value
	if _, err := Serialize(value); err == nil {
		t.Fatal("cyclic value did not fail")
	}
	object := &JSObject{}
	object.Properties = []Property{{Name: "self", Value: object}}
	if _, err := Serialize(object); err == nil {
		t.Fatal("cyclic JS object did not fail")
	}
	excludeMap := make(map[string]any)
	excludeMap["self"] = excludeMap
	if _, err := Serialize(map[string]int{"value": 1}, excludeMap); err == nil {
		t.Fatal("cyclic exclusion map did not fail")
	}
	excludeSlice := make([]any, 1)
	excludeSlice[0] = excludeSlice
	if _, err := Serialize(map[string]int{"value": 1}, excludeSlice); err == nil {
		t.Fatal("cyclic exclusion slice did not fail")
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

func TestLRUCacheAllowsConcurrentAndReentrantCallbacks(t *testing.T) {
	t.Parallel()
	var loads atomic.Int64
	cache := NewLRUCache[string, string](
		func(item string) string { return item },
		func(item string, callback func(error, string)) {
			loads.Add(1)
			callback(nil, item)
		},
		8,
	)
	var group sync.WaitGroup
	for i := 0; i < 100; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			cache.GetItem("shared", func(err error, value string) {
				if err != nil || value != "shared" {
					t.Errorf("unexpected callback: %q, %v", value, err)
				}
			})
		}()
		if i%10 == 0 {
			group.Add(1)
			go func() {
				defer group.Done()
				cache.Clear()
			}()
		}
	}
	group.Wait()
	if loads.Load() == 0 {
		t.Fatal("loader was never called")
	}

	completed := false
	cache.GetItem("outer", func(err error, _ string) {
		if err != nil {
			t.Error(err)
			return
		}
		cache.Clear()
		cache.GetItem("inner", func(err error, value string) {
			completed = err == nil && value == "inner"
		})
	})
	if !completed {
		t.Fatal("reentrant callback did not complete")
	}
}

func TestFormatDateUsesLocalTime(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	previous := time.Local
	time.Local = location
	t.Cleanup(func() { time.Local = previous })

	if got := FormatDate(
		"%Y-%m-%d %H:%M:%S",
		time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC),
	); got != "2023-12-31 19:00:00" {
		t.Fatalf("unexpected local date: %s", got)
	}
	cases := map[string]string{
		"2024-03-10T02:30": "2024-03-10 03:30:00",
		"2024-11-03T01:30": "2024-11-03 01:30:00",
		"2024-01-01T24:00": "2024-01-02 00:00:00",
		"2024-02-30T12:00": "2024-03-01 12:00:00",
		"2024-2":           "2024-02-01 00:00:00",
		"2024-01-01 00:00": "2024-01-01 00:00:00",
	}
	for value, expected := range cases {
		if actual := FormatDate("%Y-%m-%d %H:%M:%S", value); actual != expected {
			t.Errorf("FormatDate(%q) = %q, want %q", value, actual, expected)
		}
	}
}

func TestCreateHashNormalizesInvalidUTF8(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw        string
		normalized string
	}{
		{raw: "a\xffb", normalized: "a\ufffdb"},
		{raw: "\xff\xfe", normalized: "\ufffd\ufffd"},
		{raw: "\xed\xa0\x80", normalized: "\ufffd\ufffd\ufffd"},
	}
	for _, test := range cases {
		if got, want := CreateHash(test.raw), CreateHash(test.normalized); got != want {
			t.Errorf("unexpected invalid UTF-8 hash: %s != %s", got, want)
		}
	}
}

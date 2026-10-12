package common

import (
	"math"
	"testing"
)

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

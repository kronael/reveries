package storage

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"time"
	"unicode/utf16"
)

type Clock func() time.Time

type StoragePaths struct {
	Dir    string `json:"dir"`
	Prefix string `json:"prefix"`
}

type Entry struct {
	IndexName string   `json:"indexName"`
	Filename  string   `json:"filename"`
	SHA1Sum   string   `json:"sha1sum"`
	Files     []string `json:"files"`
	Meta      Metadata `json:"meta"`
}

type EntryFiles struct {
	Files []string `json:"files"`
	Meta  Metadata `json:"meta"`
}

type rawProperty struct {
	name  string
	value json.RawMessage
}

type rawObject struct {
	properties []rawProperty
	indices    map[string]int
}

func compactRaw(value json.RawMessage) (json.RawMessage, error) {
	var output bytes.Buffer
	if err := json.Compact(&output, value); err != nil {
		return nil, err
	}
	return append(json.RawMessage(nil), output.Bytes()...), nil
}

func (object *rawObject) set(name string, value json.RawMessage) {
	if object.indices == nil {
		object.indices = make(map[string]int)
	}
	if index, ok := object.indices[name]; ok {
		object.properties[index].value = append(json.RawMessage(nil), value...)
		return
	}
	object.indices[name] = len(object.properties)
	object.properties = append(object.properties, rawProperty{
		name: name, value: append(json.RawMessage(nil), value...),
	})
}

func (object rawObject) get(name string) (json.RawMessage, bool) {
	index, ok := object.indices[name]
	if !ok {
		return nil, false
	}
	return append(json.RawMessage(nil), object.properties[index].value...), true
}

func (object rawObject) names() []string {
	properties := append([]rawProperty(nil), object.properties...)
	sort.SliceStable(properties, func(left, right int) bool {
		leftIndex, leftOK := jsArrayIndex(properties[left].name)
		rightIndex, rightOK := jsArrayIndex(properties[right].name)
		switch {
		case leftOK && rightOK:
			return leftIndex < rightIndex
		case leftOK:
			return true
		case rightOK:
			return false
		default:
			return false
		}
	})
	result := make([]string, len(properties))
	for index, property := range properties {
		result[index] = property.name
	}
	return result
}

func jsArrayIndex(value string) (uint64, bool) {
	if value == "" || value != "0" && value[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(value, 10, 32)
	return index, err == nil && index < 0xffffffff
}

func compareUTF16(left, right string) int {
	leftUnits := utf16.Encode([]rune(left))
	rightUnits := utf16.Encode([]rune(right))
	for index := 0; index < min(len(leftUnits), len(rightUnits)); index++ {
		if leftUnits[index] < rightUnits[index] {
			return -1
		}
		if leftUnits[index] > rightUnits[index] {
			return 1
		}
	}
	return len(leftUnits) - len(rightUnits)
}

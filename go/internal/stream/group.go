package stream

import (
	"fmt"
	"sort"
	"strconv"
)

type GroupOptions[T any] struct {
	Key      func(T) (string, error)
	Eager    bool
	MaxCount float64
}

type PrototypeKeyError struct {
	Key string
}

func (err *PrototypeKeyError) Error() string {
	return fmt.Sprintf("stream group key %q resolves through Object.prototype", err.Key)
}

func Group[T any](options GroupOptions[T]) *Stage[T, []T] {
	groups := make(map[string][]T)
	order := make([]string, 0)
	lastKey := ""
	count := float64(0)

	flush := func(emit Emit[[]T]) error {
		keys := objectValueKeys(order)
		for _, key := range keys {
			group := groups[key]
			if len(group) > 0 {
				if err := emit(group); err != nil {
					return err
				}
			}
		}
		groups = make(map[string][]T)
		order = order[:0]
		lastKey = ""
		count = 0
		return nil
	}

	return NewStage(func(entry T, emit Emit[[]T]) error {
		key, err := options.Key(entry)
		if err != nil {
			return err
		}
		if objectPrototypeKeys[key] {
			return &PrototypeKeyError{Key: key}
		}
		if options.Eager && lastKey != "" && lastKey != key {
			if err := flush(emit); err != nil {
				return err
			}
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], entry)
		lastKey = key
		count++
		if options.MaxCount > 0 && count == options.MaxCount {
			return flush(emit)
		}
		return nil
	}, flush)
}

func objectValueKeys(order []string) []string {
	indices := make([]string, 0, len(order))
	stringsInOrder := make([]string, 0, len(order))
	for _, key := range order {
		if _, ok := arrayIndex(key); ok {
			indices = append(indices, key)
		} else {
			stringsInOrder = append(stringsInOrder, key)
		}
	}
	sort.Slice(indices, func(left, right int) bool {
		leftIndex, _ := arrayIndex(indices[left])
		rightIndex, _ := arrayIndex(indices[right])
		return leftIndex < rightIndex
	})
	return append(indices, stringsInOrder...)
}

func arrayIndex(value string) (uint64, bool) {
	if value == "" || value != "0" && value[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(value, 10, 32)
	return index, err == nil && index < 0xffffffff
}

var objectPrototypeKeys = map[string]bool{
	"__defineGetter__":     true,
	"__defineSetter__":     true,
	"hasOwnProperty":       true,
	"__lookupGetter__":     true,
	"__lookupSetter__":     true,
	"isPrototypeOf":        true,
	"propertyIsEnumerable": true,
	"toString":             true,
	"valueOf":              true,
	"__proto__":            true,
	"toLocaleString":       true,
	"constructor":          true,
}

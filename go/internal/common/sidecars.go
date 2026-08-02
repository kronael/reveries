package common

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type SidecarKeyed interface {
	SidecarFilename() string
	SidecarSize() float64
}

type SidecarGroupable[T any] interface {
	SidecarKeyed
	SidecarList() *[]T
	SetSidecarList(*[]T)
}

type SidecarMap[T SidecarKeyed] struct {
	byName map[string]*[]T
	order  []string
}

type PrototypeGroupError struct {
	Property string
}

func (err *PrototypeGroupError) Error() string {
	return fmt.Sprintf("sidecar group %q resolves through Object.prototype", err.Property)
}

func MapNameToSidecars[T SidecarKeyed](entries []T) (*SidecarMap[T], error) {
	sortSidecarsBySize(entries)
	result := &SidecarMap[T]{byName: make(map[string]*[]T)}
	for _, entry := range entries {
		name, extension := parseNameExtension(entry.SidecarFilename())
		if err := result.rejectPrototype(name); err != nil {
			return nil, err
		}
		if extension == "" {
			result.append(name, entry)
			continue
		}

		name2, extension2 := parseNameExtension(name)
		if _, ok := result.byName[name]; ok {
			result.append(name, entry)
		} else if extension2 != "" {
			if err := result.rejectPrototype(name2); err != nil {
				return nil, err
			}
			if _, ok := result.byName[name2]; ok {
				result.append(name2, entry)
			} else {
				result.append(name, entry)
			}
		} else {
			result.append(name, entry)
		}
	}
	return result, nil
}

func GroupSidecarFiles[T SidecarGroupable[T]](entries []T) ([]T, error) {
	groups, err := MapNameToSidecars(entries)
	if err != nil {
		return nil, err
	}
	values := groups.Values()
	result := make([]T, 0, len(values))
	for _, group := range values {
		primary := (*group)[0]
		if len(*group) > 1 {
			sidecars := append([]T(nil), (*group)[1:]...)
			primary.SetSidecarList(&sidecars)
		}
		result = append(result, primary)
	}
	sortSidecarsByFilename(result)
	return result, nil
}

func GetSidecarsByFilename[T SidecarKeyed](
	groups *SidecarMap[T], filename string,
) (*[]T, bool, error) {
	name, extension := parseNameExtension(filename)
	name2, extension2 := parseNameExtension(name)
	if extension != "" {
		if err := groups.rejectPrototype(name); err != nil {
			return nil, false, err
		}
		if group, ok := groups.byName[name]; ok {
			return group, true, nil
		}
	}
	if extension2 != "" {
		if err := groups.rejectPrototype(name2); err != nil {
			return nil, false, err
		}
		if group, ok := groups.byName[name2]; ok {
			return group, true, nil
		}
	}
	return nil, false, nil
}

func UngroupSidecarFiles[T SidecarGroupable[T]](entry T) []T {
	result := make([]T, 0, 1)
	if sidecars := entry.SidecarList(); sidecars != nil && len(*sidecars) > 0 {
		result = append(result, (*sidecars)...)
		*sidecars = (*sidecars)[:0]
	}
	result = append(result, entry)
	sortSidecarsByFilename(result)
	return result
}

func (groups *SidecarMap[T]) Keys() []string {
	indices := make([]string, 0, len(groups.order))
	stringsInOrder := make([]string, 0, len(groups.order))
	for _, key := range groups.order {
		if _, ok := jsArrayIndex(key); ok {
			indices = append(indices, key)
		} else {
			stringsInOrder = append(stringsInOrder, key)
		}
	}
	sort.Slice(indices, func(left, right int) bool {
		leftIndex, _ := jsArrayIndex(indices[left])
		rightIndex, _ := jsArrayIndex(indices[right])
		return leftIndex < rightIndex
	})
	return append(indices, stringsInOrder...)
}

func (groups *SidecarMap[T]) Values() []*[]T {
	keys := groups.Keys()
	values := make([]*[]T, len(keys))
	for index, key := range keys {
		values[index] = groups.byName[key]
	}
	return values
}

func (groups *SidecarMap[T]) append(name string, entry T) {
	group, ok := groups.byName[name]
	if !ok {
		entries := []T{entry}
		groups.byName[name] = &entries
		groups.order = append(groups.order, name)
		return
	}
	*group = append(*group, entry)
}

func (groups *SidecarMap[T]) rejectPrototype(name string) error {
	if objectPrototypeProperties[name] {
		return &PrototypeGroupError{Property: name}
	}
	return nil
}

func sortSidecarsBySize[T SidecarKeyed](entries []T) {
	type indexedEntry struct {
		entry T
		index int
	}
	indexed := make([]indexedEntry, len(entries))
	for index, entry := range entries {
		indexed[index] = indexedEntry{entry: entry, index: index}
	}
	sort.Slice(indexed, func(left, right int) bool {
		leftSize := indexed[left].entry.SidecarSize()
		rightSize := indexed[right].entry.SidecarSize()
		if leftSize > rightSize {
			return true
		}
		if leftSize < rightSize {
			return false
		}
		return indexed[left].index > indexed[right].index
	})
	for index, entry := range indexed {
		entries[index] = entry.entry
	}
}

func sortSidecarsByFilename[T SidecarKeyed](entries []T) {
	sort.SliceStable(entries, func(left, right int) bool {
		return compareUTF16(
			entries[left].SidecarFilename(),
			entries[right].SidecarFilename(),
		) < 0
	})
}

func parseNameExtension(filename string) (name string, extension string) {
	lastSlash := strings.LastIndexByte(filename, '/')
	lastBackslash := strings.LastIndexByte(filename, '\\')
	basename := filename[max(lastSlash, lastBackslash)+1:]
	lastDot := strings.LastIndexByte(basename, '.')
	if lastDot < 1 {
		return basename, ""
	}
	return basename[:lastDot], basename[lastDot+1:]
}

func jsArrayIndex(value string) (uint64, bool) {
	if value == "" || value != "0" && value[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(value, 10, 32)
	return index, err == nil && index < 0xffffffff
}

var objectPrototypeProperties = map[string]bool{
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

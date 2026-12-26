package common

import (
	"sort"
	"strings"
)

type SidecarKeyed interface {
	SidecarFilename() string
	SidecarSize() float64
}

type SidecarGroupable[T any] interface {
	SidecarKeyed
	SetSidecarList(*[]T)
}

type SidecarMap[T SidecarKeyed] struct {
	byName map[string]*[]T
	order  []string
}

func MapNameToSidecars[T SidecarKeyed](entries []T) (*SidecarMap[T], error) {
	sortSidecarsBySize(entries)
	result := &SidecarMap[T]{byName: make(map[string]*[]T)}
	for _, entry := range entries {
		name, extension := parseNameExtension(entry.SidecarFilename())
		if extension == "" {
			result.append(name, entry)
			continue
		}

		name2, extension2 := parseNameExtension(name)
		if _, ok := result.byName[name]; ok {
			result.append(name, entry)
		} else if extension2 != "" {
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
		if group, ok := groups.byName[name]; ok {
			return group, true, nil
		}
	}
	if extension2 != "" {
		if group, ok := groups.byName[name2]; ok {
			return group, true, nil
		}
	}
	return nil, false, nil
}

func (groups *SidecarMap[T]) Keys() []string {
	return append([]string(nil), groups.order...)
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

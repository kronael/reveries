package storage

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var sha1Pattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

type EntryFilesCacheItem struct {
	SHA1Sum string
	Value   EntryFiles
}

type EntryFilesCacheEntries struct {
	items   []EntryFilesCacheItem
	indices map[string]int
}

func (entries *EntryFilesCacheEntries) Set(sha1sum string, value EntryFiles) {
	if entries.indices == nil {
		entries.indices = make(map[string]int)
	}
	if index, ok := entries.indices[sha1sum]; ok {
		entries.items[index].Value = value
		return
	}
	entries.indices[sha1sum] = len(entries.items)
	entries.items = append(entries.items, EntryFilesCacheItem{
		SHA1Sum: sha1sum, Value: value,
	})
}

func (entries EntryFilesCacheEntries) Get(sha1sum string) (EntryFiles, bool) {
	index, ok := entries.indices[sha1sum]
	if !ok {
		return EntryFiles{}, false
	}
	return entries.items[index].Value, true
}

func (entries EntryFilesCacheEntries) Keys() []string {
	result := make([]string, len(entries.items))
	for index, item := range entries.items {
		result[index] = item.SHA1Sum
	}
	return result
}

func (entries EntryFilesCacheEntries) MarshalJSON() ([]byte, error) {
	var output bytes.Buffer
	output.WriteByte('{')
	for index, item := range entries.items {
		if index > 0 {
			output.WriteByte(',')
		}
		appendJSONString(&output, item.SHA1Sum)
		output.WriteByte(':')
		value, err := item.Value.MarshalJSON()
		if err != nil {
			return nil, err
		}
		output.Write(value)
	}
	output.WriteByte('}')
	return output.Bytes(), nil
}

func (entries *EntryFilesCacheEntries) UnmarshalJSON(data []byte) error {
	object, err := parseRawObject(data)
	if err != nil {
		return err
	}
	result := EntryFilesCacheEntries{indices: make(map[string]int)}
	for _, name := range object.names() {
		raw, _ := object.get(name)
		var value EntryFiles
		if err := unmarshalJSON(raw, &value); err != nil {
			return fmt.Errorf("decode cache entry %q: %w", name, err)
		}
		result.Set(name, value)
	}
	*entries = result
	return nil
}

func (entry EntryFiles) MarshalJSON() ([]byte, error) {
	var output bytes.Buffer
	output.WriteString(`{"files":`)
	appendStringArray(&output, entry.Files)
	output.WriteString(`,"meta":`)
	metadata, err := entry.Meta.MarshalJSON()
	if err != nil {
		return nil, err
	}
	output.Write(metadata)
	output.WriteByte('}')
	return output.Bytes(), nil
}

type EntryFilesCache struct {
	Type    string                 `json:"type"`
	Version float64                `json:"version"`
	Created string                 `json:"created"`
	Entries EntryFilesCacheEntries `json:"entries"`
}

func (cache EntryFilesCache) MarshalJSON() ([]byte, error) {
	entries, err := cache.Entries.MarshalJSON()
	if err != nil {
		return nil, err
	}
	version, err := common.Serialize(cache.Version)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	output.WriteString(`{"type":`)
	appendJSONString(&output, cache.Type)
	output.WriteString(`,"version":`)
	output.WriteString(version)
	output.WriteString(`,"created":`)
	appendJSONString(&output, cache.Created)
	output.WriteString(`,"entries":`)
	output.Write(entries)
	output.WriteByte('}')
	return output.Bytes(), nil
}

type EntryFilesCacheUpdate struct {
	Cache   *EntryFilesCache
	Entries []Entry
}

func (update EntryFilesCacheUpdate) Written() bool {
	return update.Cache != nil
}

func CreateEntryFilesCache(clock Clock) *EntryFilesCache {
	return &EntryFilesCache{
		Type: "entryFilesCache", Version: 1, Created: isoTime(clock),
		Entries: EntryFilesCacheEntries{indices: make(map[string]int)},
	}
}

func ReadEntryFilesCache(
	storageDir, cacheFilename string,
) (*EntryFilesCache, error) {
	filename, err := resolveStoragePath(storageDir, cacheFilename)
	if err != nil {
		return nil, err
	}
	var cache EntryFilesCache
	if err := readJSONGzipFile(filename, &cache); err != nil {
		return nil, err
	}
	if cache.Entries.indices == nil {
		return nil, errors.New("entry files cache is missing entries")
	}
	return &cache, nil
}

func ReadOrCreateEntryFilesCache(
	storageDir, cacheFilename string,
	clock Clock,
) (*EntryFilesCache, error) {
	cache, err := ReadEntryFilesCache(storageDir, cacheFilename)
	if errors.Is(err, os.ErrNotExist) {
		return CreateEntryFilesCache(clock), nil
	}
	return cache, err
}

func WriteEntryFilesCache(
	storageDir, cacheFilename string,
	cache *EntryFilesCache,
	clock Clock,
) (*EntryFilesCache, error) {
	filename, err := resolveStoragePath(storageDir, cacheFilename)
	if err != nil {
		return nil, err
	}
	cache.Created = isoTime(clock)
	data, err := cache.MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("serialize entry files cache: %w", err)
	}
	if err := writeJSONGzipFile(filename, data); err != nil {
		return nil, err
	}
	return cache, nil
}

func UpdateEntryFilesCache(
	storageDir, cacheFilename string,
	entries []Entry,
	clock Clock,
) (EntryFilesCacheUpdate, error) {
	if len(entries) == 0 {
		return EntryFilesCacheUpdate{Entries: []Entry{}}, nil
	}
	cache, err := ReadOrCreateEntryFilesCache(storageDir, cacheFilename, clock)
	if err != nil {
		return EntryFilesCacheUpdate{}, err
	}
	for _, entry := range entries {
		if !sha1Pattern.MatchString(entry.SHA1Sum) {
			return EntryFilesCacheUpdate{}, fmt.Errorf(
				"invalid SHA-1 storage id %q", entry.SHA1Sum,
			)
		}
		cache.Entries.Set(entry.SHA1Sum, EntryFiles{
			Files: entry.Files, Meta: entry.Meta,
		})
	}
	written, err := WriteEntryFilesCache(
		storageDir, cacheFilename, cache, clock,
	)
	if err != nil {
		return EntryFilesCacheUpdate{}, err
	}
	return EntryFilesCacheUpdate{Cache: written}, nil
}

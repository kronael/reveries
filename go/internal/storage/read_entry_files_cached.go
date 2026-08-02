package storage

import (
	"errors"
	"fmt"
	"os"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type cachedEntryFiles struct {
	entry Entry
	cache *EntryFilesCache
}

type CachedEntryFilesReader struct {
	storageDir string
	cache      *common.LRUCache[*cachedEntryFiles, string]
}

func NewCachedEntryFilesReader(
	storageDir string,
	directoryCacheSize int,
) *CachedEntryFilesReader {
	if directoryCacheSize == 0 {
		directoryCacheSize = 8
	}
	reader := &CachedEntryFilesReader{storageDir: storageDir}
	reader.cache = common.NewLRUCache[*cachedEntryFiles, string](
		func(item *cachedEntryFiles) string {
			return GetEntryFilesCacheKey(item.entry)
		},
		func(item *cachedEntryFiles, callback func(error, *cachedEntryFiles)) {
			filename := GetEntryFilesCacheFilename(item.entry)
			cache, err := ReadEntryFilesCache(storageDir, filename)
			if err != nil {
				callback(err, nil)
				return
			}
			callback(nil, &cachedEntryFiles{entry: item.entry, cache: cache})
		},
		directoryCacheSize,
	)
	return reader
}

func (reader *CachedEntryFilesReader) Read(entry Entry) (EntryFiles, error) {
	var loaded *cachedEntryFiles
	var loadErr error
	reader.cache.GetItem(&cachedEntryFiles{entry: entry}, func(
		err error,
		data *cachedEntryFiles,
	) {
		loadErr = err
		loaded = data
	})
	if loadErr == nil && loaded != nil {
		if files, ok := loaded.cache.Entries.Get(entry.SHA1Sum); ok {
			return files, nil
		}
	}
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		return EntryFiles{}, fmt.Errorf(
			"read entry files cache for %s: %w", entry.SHA1Sum, loadErr,
		)
	}
	return ReadEntryFiles(entry, reader.storageDir)
}

func (reader *CachedEntryFilesReader) Clear() {
	reader.cache.Clear()
}

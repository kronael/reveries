package storage

import (
	"github.com/reveries-gallery/reveries/go/internal/common"
)

func GetEntryFilesCacheKey(entry Entry) string {
	return entry.IndexName + ":" + nodeDirname(entry.Filename)
}

func GetEntryFilesCacheID(entry Entry) string {
	return common.SHA1Hex(GetEntryFilesCacheKey(entry))
}

func GetEntryFilesCacheFilename(entry Entry) string {
	cacheID := GetEntryFilesCacheID(entry)
	paths := GetStoragePaths(cacheID)
	return nodePathJoin(paths.Dir, paths.Prefix+"-meta.cache")
}

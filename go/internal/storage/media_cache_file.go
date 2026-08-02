package storage

import (
	"errors"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var ErrMediaFilesMissing = errors.New("media files array is missing or empty")

func GetMediaCacheKey(media *Media) (string, error) {
	file, err := media.firstFile()
	if err != nil {
		return "", err
	}
	if file.Filename == nil {
		return "", fmt.Errorf("%w: filename is required", ErrMediaFilesMissing)
	}
	indexName := "undefined"
	if file.IndexName != nil {
		indexName = *file.IndexName
	}
	return indexName + ":" + nodeDirname(*file.Filename), nil
}

func GetMediaCacheID(media *Media) (string, error) {
	key, err := GetMediaCacheKey(media)
	if err != nil {
		return "", err
	}
	return common.SHA1Hex(key), nil
}

func GetMediaCacheFilename(media *Media) (string, error) {
	cacheID, err := GetMediaCacheID(media)
	if err != nil {
		return "", err
	}
	paths := GetStoragePaths(cacheID)
	return nodePathJoin(paths.Dir, paths.Prefix+"-media.cache"), nil
}

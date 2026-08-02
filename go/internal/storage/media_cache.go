package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var MediaCacheFileType = common.NewGalleryFileType(
	"home-galler/mediaCache@1.0", nil,
)

type MediaFile struct {
	Index     *string `json:"index"`
	IndexName *string `json:"indexName"`
	Filename  *string `json:"filename"`
}

type Media struct {
	raw   json.RawMessage
	Files []MediaFile
}

func NewMedia(data []byte) (*Media, error) {
	compact, err := compactRaw(data)
	if err != nil {
		return nil, err
	}
	object, err := parseRawObject(compact)
	if err != nil {
		return nil, err
	}
	filesJSON, ok := object.get("files")
	if !ok || len(filesJSON) == 0 || filesJSON[0] != '[' {
		return nil, ErrMediaFilesMissing
	}
	var files []MediaFile
	if err := unmarshalJSON(filesJSON, &files); err != nil {
		return nil, fmt.Errorf("decode media files: %w", err)
	}
	return &Media{raw: compact, Files: files}, nil
}

func (media *Media) MarshalJSON() ([]byte, error) {
	if media == nil || len(media.raw) == 0 {
		return nil, errors.New("media has no JSON value")
	}
	return append([]byte(nil), media.raw...), nil
}

func (media *Media) UnmarshalJSON(data []byte) error {
	parsed, err := NewMedia(data)
	if err != nil {
		return err
	}
	*media = *parsed
	return nil
}

func (media *Media) firstFile() (MediaFile, error) {
	if media == nil || len(media.Files) == 0 {
		return MediaFile{}, ErrMediaFilesMissing
	}
	return media.Files[0], nil
}

type MediaCacheItem struct {
	Key   string
	Media *Media
}

type MediaCacheData struct {
	items   []MediaCacheItem
	indices map[string]int
}

func (data *MediaCacheData) Set(key string, media *Media) {
	if data.indices == nil {
		data.indices = make(map[string]int)
	}
	if index, ok := data.indices[key]; ok {
		data.items[index].Media = media
		return
	}
	data.indices[key] = len(data.items)
	data.items = append(data.items, MediaCacheItem{Key: key, Media: media})
}

func (data MediaCacheData) Get(key string) (*Media, bool) {
	index, ok := data.indices[key]
	if !ok {
		return nil, false
	}
	return data.items[index].Media, true
}

func (data MediaCacheData) Keys() []string {
	result := make([]string, len(data.items))
	for index, item := range data.items {
		result[index] = item.Key
	}
	return result
}

func (data MediaCacheData) MarshalJSON() ([]byte, error) {
	var output bytes.Buffer
	output.WriteByte('{')
	for index, item := range data.items {
		if index > 0 {
			output.WriteByte(',')
		}
		appendJSONString(&output, item.Key)
		output.WriteByte(':')
		value, err := item.Media.MarshalJSON()
		if err != nil {
			return nil, err
		}
		output.Write(value)
	}
	output.WriteByte('}')
	return output.Bytes(), nil
}

func (data *MediaCacheData) UnmarshalJSON(value []byte) error {
	object, err := parseRawObject(value)
	if err != nil {
		return err
	}
	result := MediaCacheData{indices: make(map[string]int)}
	for _, name := range object.names() {
		raw, _ := object.get(name)
		media, err := NewMedia(raw)
		if err != nil {
			return fmt.Errorf("decode cached media %q: %w", name, err)
		}
		result.Set(name, media)
	}
	*data = result
	return nil
}

type MediaCache struct {
	Type    string         `json:"type"`
	Created string         `json:"created"`
	Data    MediaCacheData `json:"data"`
}

func (cache MediaCache) MarshalJSON() ([]byte, error) {
	data, err := cache.Data.MarshalJSON()
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	output.WriteString(`{"type":`)
	appendJSONString(&output, cache.Type)
	output.WriteString(`,"created":`)
	appendJSONString(&output, cache.Created)
	output.WriteString(`,"data":`)
	output.Write(data)
	output.WriteByte('}')
	return output.Bytes(), nil
}

func CreateMediaCache(clock Clock) *MediaCache {
	return &MediaCache{
		Type: MediaCacheFileType.String(), Created: isoTime(clock),
		Data: MediaCacheData{indices: make(map[string]int)},
	}
}

func ReadMediaCache(storageDir, cacheFilename string) (*MediaCache, error) {
	filename, err := resolveStoragePath(storageDir, cacheFilename)
	if err != nil {
		return nil, err
	}
	var cache MediaCache
	if err := readJSONGzipFile(filename, &cache); err != nil {
		return nil, err
	}
	if cache.Data.indices == nil {
		return nil, errors.New("media cache is missing data")
	}
	return &cache, nil
}

func ReadOrCreateMediaCache(
	storageDir, cacheFilename string,
	clock Clock,
) (*MediaCache, error) {
	cache, err := ReadMediaCache(storageDir, cacheFilename)
	if errors.Is(err, os.ErrNotExist) {
		return CreateMediaCache(clock), nil
	}
	if err != nil {
		//lint:ignore ST1005 The exported contract preserves the production error text.
		return nil, fmt.Errorf(
			"Failed to read MediaCache %s from storage: %w",
			cacheFilename,
			err,
		)
	}
	if !MediaCacheFileType.IsCompatibleType(cache.Type) {
		//lint:ignore ST1005 The exported contract preserves the production error text.
		return nil, fmt.Errorf(
			"Incompatible data type %s. Expected %s",
			cache.Type,
			MediaCacheFileType,
		)
	}
	return cache, nil
}

func writeMediaCache(
	storageDir, cacheFilename string,
	cache *MediaCache,
	clock Clock,
) (*MediaCache, error) {
	filename, err := resolveStoragePath(storageDir, cacheFilename)
	if err != nil {
		return nil, err
	}
	cache.Created = isoTime(clock)
	data, err := cache.MarshalJSON()
	if err != nil {
		return nil, fmt.Errorf("serialize media cache: %w", err)
	}
	if err := writeJSONGzipFile(filename, data); err != nil {
		return nil, err
	}
	return cache, nil
}

func UpdateMediaCache(
	storageDir, cacheFilename string,
	media []*Media,
	clock Clock,
) (*MediaCache, error) {
	if len(media) == 0 {
		return CreateMediaCache(clock), nil
	}
	cache, err := ReadOrCreateMediaCache(
		storageDir, cacheFilename, clock,
	)
	if err != nil {
		return nil, err
	}
	for _, item := range media {
		file, err := item.firstFile()
		if err != nil {
			return nil, err
		}
		index := "undefined"
		if file.Index != nil {
			index = *file.Index
		}
		filename := "unknownFile"
		if file.Filename != nil && *file.Filename != "" {
			filename = *file.Filename
		}
		cache.Data.Set(index+":"+filename, item)
	}
	return writeMediaCache(storageDir, cacheFilename, cache, clock)
}

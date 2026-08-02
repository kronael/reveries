package main

import (
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	storagepkg "github.com/reveries-gallery/reveries/go/internal/storage"
)

type storageRequest struct {
	Operation      string             `json:"operation"`
	Value          string             `json:"value"`
	Entry          storagepkg.Entry   `json:"entry"`
	Entries        []storagepkg.Entry `json:"entries"`
	Media          []json.RawMessage  `json:"media"`
	StorageDir     string             `json:"storageDir"`
	CacheFilename  string             `json:"cacheFilename"`
	FixedTime      string             `json:"fixedTime"`
	Writes         []storageWrite     `json:"writes"`
	DatabaseFile   string             `json:"databaseFile"`
	FileIndexFiles []string           `json:"fileIndexFiles"`
	DryRun         bool               `json:"dryRun"`
}

type storageWrite struct {
	Filename string `json:"filename"`
	Data     []int  `json:"data"`
}

func handleStorage(decoder *json.Decoder) (any, error) {
	var request storageRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode storage request: %w", err)
	}
	clock, err := storageClock(request.FixedTime)
	if err != nil {
		return nil, err
	}
	switch request.Operation {
	case "path":
		return storagepkg.GetStoragePaths(request.Value), nil
	case "metaKey":
		return map[string]string{
			"name": storagepkg.GetMetaKeyName(request.Value),
		}, nil
	case "entryCacheName":
		return map[string]string{
			"key":      storagepkg.GetEntryFilesCacheKey(request.Entry),
			"id":       storagepkg.GetEntryFilesCacheID(request.Entry),
			"filename": storagepkg.GetEntryFilesCacheFilename(request.Entry),
		}, nil
	case "mediaCacheName":
		if len(request.Media) != 1 {
			return nil, errors.New("mediaCacheName requires one media value")
		}
		media, err := storagepkg.NewMedia(request.Media[0])
		if err != nil {
			return map[string]string{"error": "TypeError"}, nil
		}
		key, err := storagepkg.GetMediaCacheKey(media)
		if err != nil {
			return map[string]string{"error": "TypeError"}, nil
		}
		id, err := storagepkg.GetMediaCacheID(media)
		if err != nil {
			return nil, err
		}
		filename, err := storagepkg.GetMediaCacheFilename(media)
		if err != nil {
			return nil, err
		}
		return map[string]string{
			"key": key, "id": id, "filename": filename,
		}, nil
	case "entryCacheUpdate":
		return runEntryCacheUpdate(request, clock)
	case "mediaCacheUpdate":
		return runMediaCacheUpdate(request, clock)
	case "writeRead":
		return runStorageWriteRead(request)
	case "readEntryFiles":
		return storagepkg.ReadEntryFiles(request.Entry, request.StorageDir)
	case "purge":
		if _, err := storagepkg.PurgeOrphanFiles(storagepkg.PurgeOptions{
			StorageDir: request.StorageDir, DatabaseFile: request.DatabaseFile,
			FileIndexFiles: request.FileIndexFiles, DryRun: request.DryRun,
		}); err != nil {
			return nil, err
		}
		files, err := listStorageFiles(request.StorageDir)
		if err != nil {
			return nil, err
		}
		return map[string]any{"files": files}, nil
	default:
		return nil, fmt.Errorf("unknown storage operation %q", request.Operation)
	}
}

func runEntryCacheUpdate(
	request storageRequest,
	clock storagepkg.Clock,
) (any, error) {
	update, err := storagepkg.UpdateEntryFilesCache(
		request.StorageDir,
		request.CacheFilename,
		request.Entries,
		clock,
	)
	if err != nil {
		return nil, err
	}
	resultJSON := `{"entries":[]}`
	if update.Cache != nil {
		data, err := update.Cache.MarshalJSON()
		if err != nil {
			return nil, err
		}
		resultJSON = string(data)
	}
	return cacheUpdateSnapshot(
		request.StorageDir,
		request.CacheFilename,
		resultJSON,
	)
}

func runMediaCacheUpdate(
	request storageRequest,
	clock storagepkg.Clock,
) (any, error) {
	media := make([]*storagepkg.Media, len(request.Media))
	for index, raw := range request.Media {
		parsed, err := storagepkg.NewMedia(raw)
		if err != nil {
			return nil, err
		}
		media[index] = parsed
	}
	cache, err := storagepkg.UpdateMediaCache(
		request.StorageDir,
		request.CacheFilename,
		media,
		clock,
	)
	if err != nil {
		return nil, err
	}
	data, err := cache.MarshalJSON()
	if err != nil {
		return nil, err
	}
	return cacheUpdateSnapshot(
		request.StorageDir,
		request.CacheFilename,
		string(data),
	)
}

func cacheUpdateSnapshot(
	storageDir, cacheFilename, resultJSON string,
) (map[string]any, error) {
	filename := filepath.Join(storageDir, cacheFilename)
	compressed, err := os.ReadFile(filename)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{
			"exists": false, "resultJSON": resultJSON,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	data, err := gunzipParity(compressed)
	if err != nil {
		return nil, err
	}
	headerSize := min(10, len(compressed))
	return map[string]any{
		"exists": true, "resultJSON": resultJSON,
		"fileJSON":   string(data),
		"gzipHeader": hex.EncodeToString(compressed[:headerSize]),
	}, nil
}

func runStorageWriteRead(request storageRequest) (any, error) {
	entry := request.Entry
	for _, write := range request.Writes {
		data := make([]byte, len(write.Data))
		for index, value := range write.Data {
			if value < 0 || value > 255 {
				return nil, fmt.Errorf("write byte %d is outside uint8", value)
			}
			data[index] = byte(value)
		}
		if err := storagepkg.WriteStorageFile(
			&entry,
			request.StorageDir,
			write.Filename,
			data,
		); err != nil {
			return nil, err
		}
	}
	discovered, err := storagepkg.ReadEntryFiles(entry, request.StorageDir)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"entry": entry, "discovered": discovered,
	}, nil
}

func storageClock(value string) (storagepkg.Clock, error) {
	if value == "" {
		return nil, nil
	}
	date, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, fmt.Errorf("parse fixed storage time: %w", err)
	}
	return func() time.Time { return date }, nil
}

func gunzipParity(data []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	result, readErr := io.ReadAll(reader)
	closeErr := reader.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return result, nil
}

func listStorageFiles(root string) ([]string, error) {
	files := make([]string, 0)
	err := filepath.WalkDir(root, func(
		filename string,
		entry os.DirEntry,
		err error,
	) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, filename)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

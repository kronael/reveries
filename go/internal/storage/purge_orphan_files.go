package storage

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

var storageFilenamePattern = regexp.MustCompile(`^[a-z0-9]{36}-.*`)

type PurgeOptions struct {
	StorageDir     string
	DatabaseFile   string
	FileIndexFiles []string
	DryRun         bool
}

type PurgeStats struct {
	Level0TotalDirs int     `json:"level0TotalDirs"`
	Level0Dirs      int     `json:"level0Dirs"`
	Directories     int     `json:"directories"`
	Files           int     `json:"files"`
	FileSize        float64 `json:"fileSize"`
	RemovedFiles    int     `json:"removedFiles"`
	RemovedFileSize float64 `json:"removedFileSize"`
}

type databaseDocument struct {
	Data *[]databaseEntry `json:"data"`
}

type databaseEntry struct {
	Files *[]databaseFile `json:"files"`
}

type databaseFile struct {
	ID        *string `json:"id"`
	Index     *string `json:"index"`
	IndexName *string `json:"indexName"`
	Filename  *string `json:"filename"`
}

type indexDocument struct {
	Data *[]indexFile `json:"data"`
}

type indexFile struct {
	SHA1Sum *string `json:"sha1sum"`
}

func PurgeOrphanFiles(options PurgeOptions) (PurgeStats, error) {
	validIDs, err := getAllValidIDs(
		options.DatabaseFile,
		options.FileIndexFiles,
	)
	if err != nil {
		return PurgeStats{}, err
	}
	stats := PurgeStats{}
	if err := walkStorage(
		options.StorageDir,
		"",
		0,
		validIDs,
		options.DryRun,
		&stats,
	); err != nil {
		return stats, err
	}
	return stats, nil
}

func getAllValidIDs(
	databaseFilename string,
	indexFilenames []string,
) (map[string]bool, error) {
	var database databaseDocument
	if err := readJSONGzipFile(databaseFilename, &database); err != nil {
		return nil, fmt.Errorf("read database %s: %w", databaseFilename, err)
	}
	if database.Data == nil {
		return nil, errors.New("database is missing data")
	}
	validIDs := make(map[string]bool)
	for entryIndex, entry := range *database.Data {
		if entry.Files == nil {
			return nil, fmt.Errorf(
				"database entry %d is missing files", entryIndex,
			)
		}
		for fileIndex, file := range *entry.Files {
			if file.Filename == nil {
				return nil, fmt.Errorf(
					"database file %d:%d is missing filename",
					entryIndex,
					fileIndex,
				)
			}
			id := "undefined"
			if file.ID != nil {
				id = *file.ID
			}
			validIDs[id] = true
			indexName := "undefined"
			if file.Index != nil {
				indexName = *file.Index
			}
			if file.IndexName != nil {
				indexName = *file.IndexName
			}
			cacheEntry := Entry{
				IndexName: indexName,
				Filename:  *file.Filename,
			}
			validIDs[GetEntryFilesCacheID(cacheEntry)] = true
			media := &Media{Files: []MediaFile{{
				IndexName: &indexName,
				Filename:  file.Filename,
			}}}
			mediaCacheID, err := GetMediaCacheID(media)
			if err != nil {
				return nil, err
			}
			validIDs[mediaCacheID] = true
		}
	}
	for _, filename := range indexFilenames {
		var index indexDocument
		if err := readJSONGzipFile(filename, &index); err != nil {
			return nil, fmt.Errorf("read file index %s: %w", filename, err)
		}
		if index.Data == nil {
			return nil, fmt.Errorf("file index %s is missing data", filename)
		}
		for _, file := range *index.Data {
			if file.SHA1Sum != nil && *file.SHA1Sum != "" {
				validIDs[*file.SHA1Sum] = true
			}
		}
	}
	return validIDs, nil
}

func walkStorage(
	base, directory string,
	depth int,
	validIDs map[string]bool,
	dryRun bool,
	stats *PurgeStats,
) error {
	resolved, err := resolveStoragePath(base, directory)
	if err != nil {
		return err
	}
	files, err := readDirectoryNames(resolved)
	if err != nil {
		return err
	}
	sort.SliceStable(files, func(left, right int) bool {
		return compareUTF16(files[left], files[right]) < 0
	})
	if depth == 0 {
		stats.Level0TotalDirs = len(files)
	} else if depth == 1 {
		stats.Level0Dirs++
	}
	stats.Directories++
	for _, file := range files {
		filePath := nodePathJoin(directory, file)
		resolvedFile, err := resolveStoragePath(base, filePath)
		if err != nil {
			return err
		}
		info, err := os.Stat(resolvedFile)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if depth >= 2 {
				continue
			}
			if err := walkStorage(
				base, filePath, depth+1, validIDs, dryRun, stats,
			); err != nil {
				return err
			}
			continue
		}
		if info.Mode().IsRegular() {
			if err := removeOrphan(
				base,
				directory,
				file,
				info,
				depth+1,
				validIDs,
				dryRun,
				stats,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeOrphan(
	base, directory, filename string,
	info os.FileInfo,
	depth int,
	validIDs map[string]bool,
	dryRun bool,
	stats *PurgeStats,
) error {
	if depth != 3 {
		return nil
	}
	stats.Files++
	stats.FileSize += float64(info.Size())
	if strings.HasPrefix(filename, writeTemporaryPrefix) {
		if time.Since(info.ModTime()) < time.Hour {
			return nil
		}
	} else {
		if !storageFilenamePattern.MatchString(filename) {
			return nil
		}
		idPrefix := strings.NewReplacer("/", "", "\\", "").Replace(directory)
		if validIDs[idPrefix+filename[:36]] {
			return nil
		}
	}
	if !dryRun {
		path, err := resolveStoragePath(base, nodePathJoin(directory, filename))
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove orphan file %s: %w", path, err)
		}
	}
	stats.RemovedFiles++
	stats.RemovedFileSize += float64(info.Size())
	return nil
}

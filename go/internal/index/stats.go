package index

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type TypeStats struct {
	Count int   `json:"count"`
	Size  int64 `json:"size"`
}

type Stats struct {
	Header            File                 `json:"header"`
	Entries           int                  `json:"entries"`
	Directories       int                  `json:"directories"`
	Files             int                  `json:"files"`
	SymbolicLinks     int                  `json:"symbolicLinks"`
	Others            int                  `json:"others"`
	TotalSize         int64                `json:"totalSize"`
	FileTypes         map[string]TypeStats `json:"fileTypes"`
	Extensions        []string             `json:"extensions"`
	UnknownExtensions []string             `json:"unknownExtensions"`
}

func ReadStats(filename string) (Stats, error) {
	index, _, err := Read(filename)
	if err != nil {
		return Stats{}, err
	}
	stats := Stats{Header: index, FileTypes: map[string]TypeStats{}}
	extensions := map[string]bool{}
	unknown := map[string]bool{}
	for _, entry := range index.Data {
		stats.Entries++
		switch entry.FileType {
		case "d":
			stats.Directories++
		case "l":
			stats.SymbolicLinks++
		case "f":
			stats.Files++
			stats.TotalSize += entry.Size
			extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(entry.Filename)), ".")
			if extension == "" {
				continue
			}
			extensions[extension] = true
			fileType := mediaType(extension)
			if fileType == "unknown" {
				unknown[extension] = true
			}
			value := stats.FileTypes[fileType]
			value.Count++
			value.Size += entry.Size
			stats.FileTypes[fileType] = value
		default:
			stats.Others++
		}
	}
	for extension := range extensions {
		stats.Extensions = append(stats.Extensions, extension)
	}
	for extension := range unknown {
		stats.UnknownExtensions = append(stats.UnknownExtensions, extension)
	}
	sort.Strings(stats.Extensions)
	sort.Strings(stats.UnknownExtensions)
	stats.Header.Data = nil
	return stats, nil
}

func FormatStats(stats Stats) string {
	return fmt.Sprintf(
		"directories: %d\nfiles: %d\nsymbolic links: %d\nothers: %d\nsize: %d\n",
		stats.Directories, stats.Files, stats.SymbolicLinks, stats.Others,
		stats.TotalSize,
	)
}

func mediaType(extension string) string {
	switch extension {
	case "jpg", "jpeg", "png", "gif", "webp", "heic", "heif", "avif":
		return "image"
	case "dng", "cr2", "cr3", "nef", "arw", "orf", "rw2", "raf":
		return "rawImage"
	case "mp4", "mov", "m4v", "avi", "mkv", "webm":
		return "video"
	default:
		return "unknown"
	}
}

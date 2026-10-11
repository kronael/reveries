package storage

import (
	"path"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// EntryFilename returns the local artifact path for a SHA-1 and suffix.
func EntryFilename(storageDir, sha1sum, suffix string) string {
	paths := GetStoragePaths(sha1sum)
	return filepath.Join(storageDir, filepath.FromSlash(paths.Dir), paths.Prefix+"-"+suffix)
}

// EntryStorageName returns the slash-separated artifact name stored in caches.
func EntryStorageName(sha1sum, suffix string) string {
	paths := GetStoragePaths(sha1sum)
	return nodePathJoin(paths.Dir, paths.Prefix+"-"+suffix)
}

func GetStoragePaths(sha1sum string) StoragePaths {
	units := utf16.Encode([]rune(sha1sum))
	dir := nodePathJoin(
		string(utf16.Decode(units[:min(2, len(units))])),
		string(utf16.Decode(units[min(2, len(units)):min(4, len(units))])),
	)
	prefix := string(utf16.Decode(units[min(4, len(units)):]))
	return StoragePaths{Dir: dir, Prefix: prefix}
}

func nodePathJoin(elements ...string) string {
	nonempty := make([]string, 0, len(elements))
	trailing := false
	for _, element := range elements {
		if element == "" {
			continue
		}
		nonempty = append(nonempty, element)
		trailing = strings.HasSuffix(element, "/")
	}
	if len(nonempty) == 0 {
		return "."
	}
	result := path.Clean(strings.Join(nonempty, "/"))
	if trailing && result != "/" && result != "." {
		result += "/"
	}
	return result
}

func nodeDirname(value string) string {
	if value == "" {
		return "."
	}
	hasRoot := value[0] == '/'
	end := -1
	matchedSlash := true
	for index := len(value) - 1; index >= 1; index-- {
		if value[index] == '/' {
			if !matchedSlash {
				end = index
				break
			}
		} else {
			matchedSlash = false
		}
	}
	if end == -1 {
		if hasRoot {
			return "/"
		}
		return "."
	}
	if hasRoot && end == 1 {
		return "//"
	}
	return value[:end]
}

func nodeBasename(value string) string {
	end := -1
	start := 0
	matchedSlash := true
	for index := len(value) - 1; index >= 0; index-- {
		if value[index] == '/' {
			if !matchedSlash {
				start = index + 1
				break
			}
		} else if end == -1 {
			matchedSlash = false
			end = index + 1
		}
	}
	if end == -1 {
		return ""
	}
	return value[start:end]
}

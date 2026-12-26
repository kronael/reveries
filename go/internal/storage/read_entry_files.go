package storage

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

var sha1Pattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

func ReadEntryFiles(entry Entry, storageDir string) (EntryFiles, error) {
	if !sha1Pattern.MatchString(entry.SHA1Sum) {
		return EntryFiles{}, fmt.Errorf(
			"invalid SHA-1 storage id %q", entry.SHA1Sum,
		)
	}
	paths := GetStoragePaths(entry.SHA1Sum)
	directory, err := resolveStoragePath(storageDir, paths.Dir)
	if err != nil {
		return EntryFiles{}, err
	}
	files, err := readDirectoryNames(directory)
	if errors.Is(err, os.ErrNotExist) {
		return EntryFiles{Files: []string{}, Meta: NewMetadata()}, nil
	}
	if err != nil {
		return EntryFiles{}, err
	}
	slices.Sort(files)
	filenames := make([]string, 0, len(files))
	for _, file := range files {
		if strings.HasPrefix(file, paths.Prefix) {
			filenames = append(filenames, nodePathJoin(paths.Dir, file))
		}
	}
	metadata := NewMetadata()
	for _, filename := range filenames {
		if !strings.HasSuffix(filename, ".json") {
			continue
		}
		fullFilename, err := resolveStoragePath(storageDir, filename)
		if err != nil {
			return EntryFiles{}, err
		}
		data, err := os.ReadFile(fullFilename)
		if err != nil {
			return EntryFiles{}, fmt.Errorf("read metadata %s: %w", filename, err)
		}
		if err := metadata.Set(GetMetaKeyName(filename), data); err != nil {
			return EntryFiles{}, fmt.Errorf("parse metadata %s: %w", filename, err)
		}
	}
	return EntryFiles{Files: filenames, Meta: metadata}, nil
}

func readDirectoryNames(dirname string) ([]string, error) {
	directory, err := os.Open(dirname)
	if err != nil {
		return nil, err
	}
	files, readErr := directory.Readdirnames(-1)
	closeErr := directory.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return files, nil
}

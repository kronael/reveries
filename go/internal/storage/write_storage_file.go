package storage

import (
	"fmt"
	"slices"
	"strings"
)

func WriteStorageFile(
	entry *Entry,
	storageDir, filename string,
	data []byte,
) error {
	fullFilename, err := resolveStoragePath(storageDir, filename)
	if err != nil {
		return err
	}
	var metadata []byte
	var metadataKey string
	if strings.HasSuffix(filename, ".json") {
		metadata, err = compactRaw(data)
		if err != nil {
			return fmt.Errorf("parse metadata %s before write: %w", filename, err)
		}
		metadataKey = GetMetaKeyName(filename)
		if metadataKey == "__proto__" {
			return ErrUnsafeMetadataKey
		}
	}
	if err := writeSafe(fullFilename, data); err != nil {
		return err
	}
	if !slices.Contains(entry.Files, filename) {
		entry.Files = append(entry.Files, filename)
	}
	if metadata != nil {
		if err := entry.Meta.Set(metadataKey, metadata); err != nil {
			return err
		}
	}
	return nil
}

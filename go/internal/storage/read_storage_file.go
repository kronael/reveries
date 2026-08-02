package storage

import "os"

func ReadStorageFile(storageDir, entryFile string) ([]byte, error) {
	filename, err := resolveStoragePath(storageDir, entryFile)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filename)
}

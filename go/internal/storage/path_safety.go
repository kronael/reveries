package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrStoragePathEscape = errors.New("storage path escapes configured root")
	ErrStorageSymlink    = errors.New("storage path contains a symbolic link")
)

func resolveStoragePath(storageDir, filename string) (string, error) {
	if filepath.IsAbs(filename) {
		return "", fmt.Errorf("%w: %s", ErrStoragePathEscape, filename)
	}
	root, err := filepath.Abs(storageDir)
	if err != nil {
		return "", fmt.Errorf("resolve storage root: %w", err)
	}
	root, err = resolveStorageRoot(root)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(root, filename)
	relative, err := filepath.Rel(root, candidate)
	if err != nil {
		return "", fmt.Errorf("resolve storage path: %w", err)
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %s", ErrStoragePathEscape, filename)
	}
	current := root
	for _, element := range strings.Split(relative, string(filepath.Separator)) {
		if element == "" || element == "." {
			continue
		}
		current = filepath.Join(current, element)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("inspect storage path %s: %w", current, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: %s", ErrStorageSymlink, current)
		}
	}
	return candidate, nil
}

func resolveStorageRoot(root string) (string, error) {
	current := root
	missing := make([]string, 0)
	for {
		_, err := os.Lstat(current)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				return "", fmt.Errorf("resolve storage root symlinks: %w", err)
			}
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("inspect storage root %s: %w", current, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("resolve storage root %s: %w", root, err)
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

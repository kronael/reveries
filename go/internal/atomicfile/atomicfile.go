// Package atomicfile creates the temporaries that writers rename into place.
package atomicfile

import (
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
)

// Create opens a new write-only temporary named prefix plus a random suffix in
// the directory of filename. The caller writes it and renames it over
// filename, and removes it on failure. The mode is the existing filename's
// mode without the world-write bit, or 0666 under the umask when filename is
// new.
func Create(filename, prefix string) (*os.File, error) {
	name := filepath.Join(filepath.Dir(filename), prefix+strconv.FormatUint(rand.Uint64(), 36))
	file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return file, nil
	}
	if err == nil {
		err = file.Chmod(info.Mode().Perm() &^ 0o002)
	}
	if err != nil {
		return nil, errors.Join(err, file.Close(), os.Remove(name))
	}
	return file, nil
}

// WriteFile writes data to filename through a synced temporary file in the same
// directory and renames it into place. A non-zero mode sets the file's mode;
// zero keeps Create's mode.
func WriteFile(filename string, data []byte, mode os.FileMode) (resultErr error) {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	file, err := Create(filename, "."+filepath.Base(filename)+".")
	if err != nil {
		return err
	}
	temporary := file.Name()
	succeeded := false
	defer func() {
		if !succeeded {
			resultErr = errors.Join(resultErr, os.Remove(temporary))
		}
	}()
	if mode != 0 {
		if err := file.Chmod(mode); err != nil {
			return errors.Join(err, file.Close())
		}
	}
	if _, err := file.Write(data); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Sync(); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary, filename); err != nil {
		return err
	}
	succeeded = true
	return nil
}

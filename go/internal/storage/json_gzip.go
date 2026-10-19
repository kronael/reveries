package storage

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/reveries-gallery/reveries/go/internal/atomicfile"
)

func readJSONGzipFile(filename string, target any) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		// The gzip-header error is primary; a read-only close cannot recover it.
		_ = file.Close()
		return fmt.Errorf("open gzip %s: %w", filename, err)
	}
	data, readErr := io.ReadAll(reader)
	gzipCloseErr := reader.Close()
	fileCloseErr := file.Close()
	if readErr != nil {
		return fmt.Errorf("read gzip %s: %w", filename, readErr)
	}
	if gzipCloseErr != nil {
		return fmt.Errorf("close gzip %s: %w", filename, gzipCloseErr)
	}
	if fileCloseErr != nil {
		return fmt.Errorf("close file %s: %w", filename, fileCloseErr)
	}
	if err := unmarshalJSON(data, target); err != nil {
		return fmt.Errorf("parse JSON %s: %w", filename, err)
	}
	return nil
}

func writeJSONGzipFile(filename string, data []byte) error {
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	writer.Header.OS = 3
	if _, err := writer.Write(data); err != nil {
		return fmt.Errorf("compress JSON %s: %w", filename, err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish JSON gzip %s: %w", filename, err)
	}
	return writeSafe(filename, compressed.Bytes())
}

const writeTemporaryPrefix = ".gallery-write-"

func writeSafe(filename string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o777); err != nil {
		return err
	}
	temporary, err := atomicfile.Create(filename, writeTemporaryPrefix)
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	written := false
	defer func() {
		if !written {
			// Best-effort cleanup; the primary write error is returned to the caller.
			_ = os.Remove(temporaryName)
		}
	}()
	if _, err := temporary.Write(data); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Sync(); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryName, filename); err != nil {
		return err
	}
	written = true
	return nil
}

func unmarshalJSON(data []byte, target any) error {
	decoder := jsonDecoder(bytes.NewReader(data))
	return decodeOneJSON(decoder, target)
}

package storage

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

func writeSafe(filename string, data []byte) error {
	err := os.WriteFile(filename, data, 0o666)
	if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(filename), 0o777); err != nil {
		return err
	}
	return os.WriteFile(filename, data, 0o666)
}

func unmarshalJSON(data []byte, target any) error {
	decoder := jsonDecoder(bytes.NewReader(data))
	return decodeOneJSON(decoder, target)
}

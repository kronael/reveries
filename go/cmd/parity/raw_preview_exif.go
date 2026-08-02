package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/extractor"
)

type rawPreviewExifRequest struct {
	Cases []struct {
		Filename  string   `json:"filename"`
		Existing  []string `json:"existing"`
		ReadFails bool     `json:"readFails"`
	} `json:"cases"`
}

// recordingStorage reports which files exist and records what is written.
type recordingStorage struct {
	existing map[string]bool
	written  []map[string]any
	released []string
}

func (storage *recordingStorage) HasFile(_ *extractor.Entry, suffix string) bool {
	return storage.existing[suffix]
}

func (storage *recordingStorage) ReadFile(
	_ *extractor.Entry, _ string,
) ([]byte, error) {
	return nil, fmt.Errorf("not read by this stage")
}

func (storage *recordingStorage) WriteFile(
	_ *extractor.Entry, suffix string, data any,
) error {
	storage.written = append(storage.written, map[string]any{
		"suffix": suffix, "data": data,
	})
	return nil
}

func (storage *recordingStorage) CreateLocalFile(
	_ *extractor.Entry, suffix string,
) (extractor.LocalFile, error) {
	return &recordingLocalFile{storage: storage, suffix: suffix}, nil
}

type recordingLocalFile struct {
	storage *recordingStorage
	suffix  string
}

func (file *recordingLocalFile) File() string { return "/local/" + file.suffix }

func (file *recordingLocalFile) Release() error {
	file.storage.released = append(file.storage.released, file.suffix)
	return nil
}

// fixedExifReader returns the same tags for every file, or fails.
type fixedExifReader struct{ fails bool }

func (reader fixedExifReader) Read(file string) (any, error) {
	if reader.fails {
		return nil, fmt.Errorf("cannot read %s", file)
	}
	return map[string]any{"SourceFile": file, "Make": "TestCam"}, nil
}

func handleRawPreviewExif(decoder *json.Decoder) (any, error) {
	var request rawPreviewExifRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode raw preview exif request: %w", err)
	}

	results := []map[string]any{}
	for _, testCase := range request.Cases {
		storage := &recordingStorage{existing: map[string]bool{}}
		for _, suffix := range testCase.Existing {
			storage.existing[suffix] = true
		}

		filename := testCase.Filename
		if filename == "" {
			filename = "a.raw"
		}
		entry := &extractor.Entry{Filename: filename}

		selected := extractor.RawPreviewExifTest(storage, entry)
		failure := any(nil)
		if selected {
			err := extractor.RawPreviewExifTask(
				storage, fixedExifReader{fails: testCase.ReadFails}, entry,
			)
			if err != nil {
				failure = "Error"
			}
		}

		written := storage.written
		if written == nil {
			written = []map[string]any{}
		}
		released := storage.released
		if released == nil {
			released = []string{}
		}
		results = append(results, map[string]any{
			"selected": selected,
			"written":  written,
			"released": released,
			"failure":  failure,
		})
	}
	return map[string]any{"results": results}, nil
}

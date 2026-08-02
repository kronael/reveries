package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"

	"github.com/reveries-gallery/reveries/go/internal/logging"
)

type loggingRequest struct {
	Operation    string  `json:"operation"`
	Separator    string  `json:"separator"`
	Chunks       [][]int `json:"chunks"`
	Destinations []int   `json:"destinations"`
}

type loggingStreamSnapshot struct {
	Level  int      `json:"level"`
	Writes []string `json:"writes"`
}

type recordingWriter struct {
	writes [][]byte
}

func (writer *recordingWriter) Write(data []byte) (int, error) {
	writer.writes = append(writer.writes, append([]byte(nil), data...))
	return len(data), nil
}

type parityChunkReader struct {
	chunks [][]byte
	index  int
	offset int
}

func (reader *parityChunkReader) Read(buffer []byte) (int, error) {
	for reader.index < len(reader.chunks) &&
		reader.offset == len(reader.chunks[reader.index]) {
		reader.index++
		reader.offset = 0
	}
	if reader.index == len(reader.chunks) {
		return 0, io.EOF
	}
	written := copy(buffer, reader.chunks[reader.index][reader.offset:])
	reader.offset += written
	return written, nil
}

func handleLogging(decoder *json.Decoder) (any, error) {
	var request loggingRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode logging request: %w", err)
	}
	chunks, err := loggingChunks(request.Chunks)
	if err != nil {
		return nil, err
	}

	switch request.Operation {
	case "split":
		separator := []byte(request.Separator)
		if request.Separator == "" {
			return map[string]string{"error": "empty separator"}, nil
		}
		splitter, err := logging.NewSplitter(separator)
		if err != nil {
			return nil, err
		}
		lines := make([][]byte, 0)
		for _, chunk := range chunks {
			splitter.Append(chunk)
			for {
				line, ok := splitter.Next()
				if !ok {
					break
				}
				lines = append(lines, line)
			}
		}
		return map[string][]string{"lines": encodeLoggingWrites(lines)}, nil
	case "route", "merge":
		router, streams, err := parityLoggingRouter(request.Destinations)
		if err != nil {
			return nil, err
		}
		if request.Operation == "route" {
			for _, chunk := range chunks {
				if err := router.WriteRaw(chunk); err != nil {
					return nil, err
				}
			}
		} else if err := router.Merge(&parityChunkReader{chunks: chunks}); err != nil {
			return nil, err
		}
		return map[string]any{
			"streams": snapshotLoggingStreams(request.Destinations, streams),
		}, nil
	default:
		return nil, fmt.Errorf("unknown logging operation %q", request.Operation)
	}
}

func loggingChunks(chunks [][]int) ([][]byte, error) {
	result := make([][]byte, len(chunks))
	for chunkIndex, chunk := range chunks {
		result[chunkIndex] = make([]byte, len(chunk))
		for byteIndex, value := range chunk {
			if value < 0 || value > 255 {
				return nil, fmt.Errorf(
					"chunk %d byte %d is outside byte range",
					chunkIndex,
					byteIndex,
				)
			}
			result[chunkIndex][byteIndex] = byte(value)
		}
	}
	return result, nil
}

func parityLoggingRouter(
	levels []int,
) (*logging.Router, []*recordingWriter, error) {
	router := logging.NewRouter()
	streams := make([]*recordingWriter, len(levels))
	for index, level := range levels {
		streams[index] = &recordingWriter{}
		if err := router.Add(logging.Destination{
			MinLevel: logging.Level(level),
			Writer:   streams[index],
		}); err != nil {
			return nil, nil, err
		}
	}
	return router, streams, nil
}

func snapshotLoggingStreams(
	levels []int,
	streams []*recordingWriter,
) []loggingStreamSnapshot {
	result := make([]loggingStreamSnapshot, len(levels))
	for index, level := range levels {
		result[index] = loggingStreamSnapshot{
			Level:  level,
			Writes: encodeLoggingWrites(streams[index].writes),
		}
	}
	return result
}

func encodeLoggingWrites(writes [][]byte) []string {
	result := make([]string, len(writes))
	for index, write := range writes {
		result[index] = base64.StdEncoding.EncodeToString(write)
	}
	return result
}

package extractor

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestMalformedJPEGReturnsError(t *testing.T) {
	frame := vibrantJPEGSegment(0xc0, []byte{
		8, 0, 1, 0, 1, 1, 1, 0x11, 0,
	})
	tests := []struct {
		name string
		data []byte
	}{
		{
			name: "truncated quantization table",
			data: vibrantJPEGData(vibrantJPEGSegment(0xdb, []byte{0})),
		},
		{
			name: "quantization selector outside decoder tables",
			data: vibrantJPEGData(vibrantJPEGSegment(
				0xdb,
				append([]byte{4}, bytes.Repeat([]byte{1}, 64)...),
			)),
		},
		{
			name: "truncated frame component",
			data: vibrantJPEGData(vibrantJPEGSegment(
				0xc0,
				[]byte{8, 0, 1, 0, 1, 1},
			)),
		},
		{
			name: "zero sampling factor",
			data: vibrantJPEGData(vibrantJPEGSegment(
				0xc0,
				[]byte{8, 0, 1, 0, 1, 1, 1, 0, 0},
			)),
		},
		{
			name: "truncated Huffman table",
			data: vibrantJPEGData(vibrantJPEGSegment(0xc4, []byte{0})),
		},
		{
			name: "Huffman selector outside decoder tables",
			data: vibrantJPEGData(vibrantJPEGSegment(
				0xc4,
				append([]byte{4}, make([]byte, 16)...),
			)),
		},
		{
			name: "scan component absent from frame",
			data: vibrantJPEGData(
				frame,
				vibrantJPEGSegment(0xda, []byte{1, 2, 0, 0, 63, 0}),
			),
		},
		{
			name: "scan selector outside decoder tables",
			data: vibrantJPEGData(
				frame,
				vibrantJPEGSegment(0xda, []byte{1, 1, 0x40, 0, 63, 0}),
			),
		},
		{
			name: "scan spectral range outside coefficient blocks",
			data: vibrantJPEGData(
				vibrantJPEGSegment(0xc2, []byte{8, 0, 1, 0, 1, 1, 1, 0x11, 0}),
				vibrantJPEGSegment(0xda, []byte{1, 1, 0, 1, 64, 0}),
			),
		},
		{
			name: "frame without scan",
			data: vibrantJPEGData(frame),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeVibrantJPEG(test.data); err == nil {
				t.Fatal("decode succeeded")
			}
		})
	}
}

func TestJPEGMemoryLimitRejectsFrameBeforeAllocation(t *testing.T) {
	data := vibrantJPEGData(vibrantJPEGSegment(0xc0, []byte{
		8, 0x27, 0x10, 0x27, 0x10, 3,
		1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0,
	}))
	_, err := decodeVibrantJPEG(data)
	if err == nil || !strings.Contains(err.Error(), "memory limit") {
		t.Fatalf("large frame: %v", err)
	}
}

func FuzzDecodeVibrantJPEGReturnsWithoutPanic(f *testing.F) {
	valid, err := base64.StdEncoding.DecodeString(vibrantSyntheticJPEG)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(valid)
	f.Add([]byte{0xff, 0xd8, 0xff, 0xd9})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		_, _ = decodeVibrantJPEG(data)
	})
}

func vibrantJPEGData(segments ...[]byte) []byte {
	data := []byte{0xff, 0xd8}
	for _, segment := range segments {
		data = append(data, segment...)
	}
	return append(data, 0xff, 0xd9)
}

func vibrantJPEGSegment(marker byte, payload []byte) []byte {
	length := len(payload) + 2
	segment := []byte{0xff, marker, byte(length >> 8), byte(length)}
	return append(segment, payload...)
}

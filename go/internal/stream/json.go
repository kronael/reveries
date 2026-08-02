package stream

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type ParseJSONError struct {
	Cause error
}

func (err *ParseJSONError) Error() string {
	return fmt.Sprintf("Could not parse JSON: %v", err.Cause)
}

func (err *ParseJSONError) Unwrap() error {
	return err.Cause
}

func ParseJSON[T any]() *Stage[[]byte, T] {
	chunks := make([][]byte, 0)
	return NewStage(
		func(chunk []byte, _ Emit[T]) error {
			chunks = append(chunks, chunk)
			return nil
		},
		func(emit Emit[T]) error {
			data := concatJSONChunks(chunks)
			chunks = chunks[:0]
			data = decodeNodeUTF8(data)
			if isJSONNull(data) {
				return nil
			}
			var value T
			if err := json.Unmarshal(data, &value); err != nil {
				return &ParseJSONError{Cause: err}
			}
			return emit(value)
		},
	)
}

func concatJSONChunks(chunks [][]byte) []byte {
	total := 0
	for _, chunk := range chunks {
		total += len(chunk)
	}
	result := make([]byte, 0, total)
	for _, chunk := range chunks {
		result = append(result, chunk...)
	}
	return result
}

func isJSONNull(data []byte) bool {
	data = bytes.Trim(data, " \t\r\n")
	return bytes.Equal(data, []byte("null"))
}

func decodeNodeUTF8(data []byte) []byte {
	result := make([]byte, 0, len(data))
	for index := 0; index < len(data); {
		lead := data[index]
		if lead < 0x80 {
			result = append(result, lead)
			index++
			continue
		}
		width, lower, upper := utf8Sequence(lead)
		if width == 0 {
			result = append(result, '\xef', '\xbf', '\xbd')
			index++
			continue
		}
		consumed := 1
		valid := true
		for offset := 1; offset < width; offset++ {
			if index+offset >= len(data) {
				valid = false
				break
			}
			value := data[index+offset]
			minimum, maximum := byte(0x80), byte(0xbf)
			if offset == 1 {
				minimum, maximum = lower, upper
			}
			if value < minimum || value > maximum {
				valid = false
				break
			}
			consumed++
		}
		if valid {
			result = append(result, data[index:index+width]...)
			index += width
			continue
		}
		result = append(result, '\xef', '\xbf', '\xbd')
		index += consumed
	}
	return result
}

func utf8Sequence(lead byte) (width int, lower byte, upper byte) {
	switch {
	case lead >= 0xc2 && lead <= 0xdf:
		return 2, 0x80, 0xbf
	case lead == 0xe0:
		return 3, 0xa0, 0xbf
	case lead >= 0xe1 && lead <= 0xec || lead >= 0xee && lead <= 0xef:
		return 3, 0x80, 0xbf
	case lead == 0xed:
		return 3, 0x80, 0x9f
	case lead == 0xf0:
		return 4, 0x90, 0xbf
	case lead >= 0xf1 && lead <= 0xf3:
		return 4, 0x80, 0xbf
	case lead == 0xf4:
		return 4, 0x80, 0x8f
	default:
		return 0, 0, 0
	}
}

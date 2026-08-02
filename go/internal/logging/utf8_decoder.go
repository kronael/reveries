package logging

const replacementCharacter = "\ufffd"

type utf8Decoder struct {
	pending []byte
}

func (decoder *utf8Decoder) Decode(data []byte, final bool) []byte {
	input := make([]byte, 0, len(decoder.pending)+len(data))
	input = append(input, decoder.pending...)
	input = append(input, data...)
	decoder.pending = decoder.pending[:0]

	output := make([]byte, 0, len(input))
	for index := 0; index < len(input); {
		length, validSecond := utf8Sequence(input[index])
		if length == 1 {
			if input[index] < 0x80 {
				output = append(output, input[index])
			} else {
				output = append(output, replacementCharacter...)
			}
			index++
			continue
		}

		available := len(input) - index
		if available < 2 {
			if !final {
				decoder.pending = append(decoder.pending, input[index:]...)
				break
			}
			output = append(output, replacementCharacter...)
			break
		}
		if !validSecond(input[index+1]) {
			output = append(output, replacementCharacter...)
			index++
			continue
		}

		consumed := 2
		for consumed < length && consumed < available &&
			isContinuation(input[index+consumed]) {
			consumed++
		}
		if consumed == length {
			output = append(output, input[index:index+length]...)
			index += length
			continue
		}
		if consumed == available && !final {
			decoder.pending = append(decoder.pending, input[index:]...)
			break
		}
		output = append(output, replacementCharacter...)
		index += consumed
	}
	return output
}

func utf8Sequence(first byte) (int, func(byte) bool) {
	switch {
	case first >= 0xc2 && first <= 0xdf:
		return 2, isContinuation
	case first == 0xe0:
		return 3, func(value byte) bool { return value >= 0xa0 && value <= 0xbf }
	case first >= 0xe1 && first <= 0xec:
		return 3, isContinuation
	case first == 0xed:
		return 3, func(value byte) bool { return value >= 0x80 && value <= 0x9f }
	case first >= 0xee && first <= 0xef:
		return 3, isContinuation
	case first == 0xf0:
		return 4, func(value byte) bool { return value >= 0x90 && value <= 0xbf }
	case first >= 0xf1 && first <= 0xf3:
		return 4, isContinuation
	case first == 0xf4:
		return 4, func(value byte) bool { return value >= 0x80 && value <= 0x8f }
	default:
		return 1, nil
	}
}

func isContinuation(value byte) bool {
	return value >= 0x80 && value <= 0xbf
}

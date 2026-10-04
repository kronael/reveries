package common

const base64Invalid = 64

func base64Value(c byte) byte {
	switch {
	case c >= 'A' && c <= 'Z':
		return c - 'A'
	case c >= 'a' && c <= 'z':
		return c - 'a' + 26
	case c >= '0' && c <= '9':
		return c - '0' + 52
	case c == '+' || c == '-':
		return 62
	case c == '/' || c == '_':
		return 63
	default:
		return base64Invalid
	}
}

func base64DecodedSize(text string) int {
	size := len(text)
	if size < 2 {
		return 0
	}
	if text[size-1] == '=' {
		size--
	}
	if text[size-1] == '=' {
		size--
	}
	return size/4*3 + (size%4+1)/2
}

type base64Decoder struct {
	text   string
	out    []byte
	offset int
	count  int
}

// group decodes one group of four characters, skipping the invalid ones. It
// reports false when the text or the output ends, or a padding character is
// reached.
func (decoder *base64Decoder) group() bool {
	var high, low byte
	for position := range 4 {
		for {
			c := decoder.text[decoder.offset]
			low = base64Value(c)
			decoder.offset++
			if low < base64Invalid {
				break
			}
			if c == '=' || decoder.offset >= len(decoder.text) {
				return false
			}
		}
		switch position {
		case 1:
			decoder.put(high<<2 | (low&0x30)>>4)
		case 2:
			decoder.put((high&0x0f)<<4 | (low&0x3c)>>2)
		case 3:
			decoder.put((high&0x03)<<6 | low&0x3f)
		}
		if decoder.offset >= len(decoder.text) || decoder.count >= len(decoder.out) {
			return false
		}
		high = low
	}
	return true
}

func (decoder *base64Decoder) put(value byte) {
	decoder.out[decoder.count] = value
	decoder.count++
}

// DecodeBase64Node decodes text the way Buffer.from(text, 'base64') does. It
// accepts both alphabets, skips characters outside them, tolerates missing
// padding and stops at the first padding character that follows a partial
// group, so no input is an error.
func DecodeBase64Node(text string) []byte {
	decoder := &base64Decoder{text: text, out: make([]byte, base64DecodedSize(text))}
	limitText := len(text) / 4 * 4
	limitOut := len(decoder.out) / 3 * 3

	for decoder.offset < limitText && decoder.count < limitOut {
		offset := decoder.offset
		first := base64Value(text[offset])
		second := base64Value(text[offset+1])
		third := base64Value(text[offset+2])
		fourth := base64Value(text[offset+3])
		if first|second|third|fourth >= base64Invalid {
			if !decoder.group() {
				return decoder.out[:decoder.count]
			}
			limitText = decoder.offset + (len(text)-decoder.offset)/4*4
			continue
		}
		decoder.put(first<<2 | second>>4)
		decoder.put(second<<4 | third>>2)
		decoder.put(third<<6 | fourth)
		decoder.offset += 4
	}
	if decoder.offset < len(text) && decoder.count < len(decoder.out) {
		decoder.group()
	}
	return decoder.out[:decoder.count]
}

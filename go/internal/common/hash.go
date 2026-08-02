package common

import (
	"crypto/sha1" //nolint:gosec // Compatibility hash, not a security primitive.
	"encoding/hex"
	"strings"
)

func CreateHash(value string) string {
	digest := sha1.Sum(nodeStringBytes(value)) //nolint:gosec // Matches the persisted JS hash.
	return hex.EncodeToString(digest[:])
}

func SHA1Hex(value string) string {
	return CreateHash(value)
}

func nodeStringBytes(value string) []byte {
	var normalized strings.Builder
	normalized.Grow(len(value))
	for i := 0; i < len(value); {
		lead := value[i]
		if lead < 0x80 {
			normalized.WriteByte(lead)
			i++
			continue
		}

		length, lower, upper := utf8Sequence(lead)
		if length == 0 {
			normalized.WriteRune('\ufffd')
			i++
			continue
		}
		valid := 1
		for valid < length && i+valid < len(value) {
			current := value[i+valid]
			minimum, maximum := byte(0x80), byte(0xbf)
			if valid == 1 {
				minimum, maximum = lower, upper
			}
			if current < minimum || current > maximum {
				break
			}
			valid++
		}
		if valid != length {
			normalized.WriteRune('\ufffd')
			i += valid
			continue
		}
		normalized.WriteString(value[i : i+length])
		i += length
	}
	return []byte(normalized.String())
}

func utf8Sequence(lead byte) (length int, lower byte, upper byte) {
	switch {
	case 0xc2 <= lead && lead <= 0xdf:
		return 2, 0x80, 0xbf
	case lead == 0xe0:
		return 3, 0xa0, 0xbf
	case 0xe1 <= lead && lead <= 0xec:
		return 3, 0x80, 0xbf
	case lead == 0xed:
		return 3, 0x80, 0x9f
	case 0xee <= lead && lead <= 0xef:
		return 3, 0x80, 0xbf
	case lead == 0xf0:
		return 4, 0x90, 0xbf
	case 0xf1 <= lead && lead <= 0xf3:
		return 4, 0x80, 0xbf
	case lead == 0xf4:
		return 4, 0x80, 0x8f
	default:
		return 0, 0, 0
	}
}

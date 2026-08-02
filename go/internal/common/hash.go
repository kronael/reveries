package common

import (
	"crypto/sha1" //nolint:gosec // Compatibility hash, not a security primitive.
	"encoding/hex"
)

func CreateHash(value string) string {
	digest := sha1.Sum([]byte(value)) //nolint:gosec // Matches the persisted JS hash.
	return hex.EncodeToString(digest[:])
}

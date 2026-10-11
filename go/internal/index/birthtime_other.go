//go:build !linux || !amd64

package index

func birthtimeMillis(_ string, fallback float64) float64 {
	return fallback
}

package extractor

import "math"

// RawPreviewSuffix is the preview a raw image is rendered to first.
const RawPreviewSuffix = "raw-preview.jpg"

// MaxImageSizeBy reports the longest edge the exif data names, or zero.
func MaxImageSizeBy(width, height float64) float64 {
	if width == 0 || height == 0 {
		return 0
	}
	return math.Max(width, height)
}

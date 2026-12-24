package extractor

import "math"

// VideoPosterSuffix is the still image that represents a video.
const VideoPosterSuffix = "video-poster.jpg"

// MaxVideoSize reports the longest edge of any video stream, falling back to
// the given size when the entry has no usable stream.
//
// A stream without both dimensions is ignored, and an entry whose streams are
// all unusable reduces to zero, which is falsy and takes the fallback.
func MaxVideoSize(streams []any, defaultSize float64) float64 {
	size := float64(0)
	for _, entry := range streams {
		stream, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if codec, _ := stream["codec_type"].(string); codec != "video" {
			continue
		}
		width, hasWidth := numericStreamValue(stream["width"])
		height, hasHeight := numericStreamValue(stream["height"])
		if !hasWidth || !hasHeight {
			continue
		}
		size = math.Max(size, math.Max(width, height))
	}
	if size == 0 {
		return defaultSize
	}
	return size
}

// numericStreamValue reads a dimension, treating a zero as absent the way the
// truthiness test in the filter does.
func numericStreamValue(value any) (float64, bool) {
	number, ok := value.(float64)
	if !ok || number == 0 {
		return 0, false
	}
	return number, true
}

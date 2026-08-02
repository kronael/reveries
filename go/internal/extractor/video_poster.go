package extractor

import "math"

// VideoPosterLogModule is the @home-gallery/logger module name the poster
// stage logs under.
const VideoPosterLogModule = "extractor.video.poster"

// VideoPosterSuffix is the still image that represents a video.
const VideoPosterSuffix = "video-poster.jpg"

// VideoPosterTest reports whether a video still needs its poster.
func VideoPosterTest(storage FrameStorage, entry *Entry) bool {
	return entry.Type == "video" && !storage.HasFile(entry, VideoPosterSuffix)
}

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

// PosterPreviewSizes reports the preview sizes worth rendering for a poster:
// those no larger than the video itself.
func PosterPreviewSizes(imagePreviewSizes []float64, videoSize float64) []float64 {
	sizes := []float64{}
	for _, size := range imagePreviewSizes {
		if size <= videoSize {
			sizes = append(sizes, size)
		}
	}
	return sizes
}

// MaxPreviewSize reports the largest configured preview size, which is the
// fallback when a video reports no usable dimensions.
func MaxPreviewSize(imagePreviewSizes []float64) float64 {
	if len(imagePreviewSizes) == 0 {
		return math.Inf(-1)
	}
	largest := imagePreviewSizes[0]
	for _, size := range imagePreviewSizes[1:] {
		largest = math.Max(largest, size)
	}
	return largest
}

package extractor

// FFProbeLogModule is the @home-gallery/logger module name the video metadata
// extractor logs under.
const FFProbeLogModule = "extractor.video.ffprobe"

// FFProbeSuffix is the storage suffix of extracted video metadata.
const FFProbeSuffix = "ffprobe.json"

// FFProbeGalleryVersion is stamped into every extraction so an older result
// can be recognised and redone.
const FFProbeGalleryVersion = 2

// FFProbeNeedsUpgrade reports whether stored video metadata must be redone.
//
// Absent metadata is always redone, and a missing or falsy stored version
// counts as version one, which predates the current format.
func FFProbeNeedsUpgrade(metadata any) (bool, bool) {
	if !truthyJSValue(metadata) {
		return true, false
	}

	object, _ := metadata.(map[string]any)
	gallery, _ := object["_gallery"].(map[string]any)
	version := float64(1)
	if gallery != nil {
		if stored, ok := gallery["version"].(float64); ok && truthyJSValue(stored) {
			version = stored
		}
	}
	if version == 1 {
		// The caller logs the upgrade, which the second result reports.
		return true, true
	}
	return false, false
}

// FFProbeTest reports whether an entry needs its video metadata extracted.
func FFProbeTest(entry *Entry, metadata any) (bool, bool) {
	if entry.Type != "video" {
		return false, false
	}
	return FFProbeNeedsUpgrade(metadata)
}

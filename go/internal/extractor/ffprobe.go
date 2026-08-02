package extractor

import (
	"encoding/json"
	"fmt"
	"os/exec"
)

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

// ffprobeArguments are the flags the extractor probes a video with.
var ffprobeArguments = []string{
	"-v", "quiet", "-print_format", "json", "-show_format", "-show_streams",
}

// ReadFFProbe probes a video and returns the metadata that is stored,
// including the gallery version that marks the format of this extraction.
func ReadFFProbe(ffprobe, file string) (map[string]any, error) {
	output, err := exec.Command(ffprobe, append(ffprobeArguments, file)...).Output()
	if err != nil {
		return nil, err
	}

	var data map[string]any
	if err := json.Unmarshal(output, &data); err != nil {
		//lint:ignore ST1005 This error is part of the extraction contract.
		return nil, fmt.Errorf("Failed to parse out as json: %s", string(output))
	}
	if data == nil {
		data = map[string]any{}
	}

	data["_gallery"] = map[string]any{"version": float64(FFProbeGalleryVersion)}
	return data, nil
}

// FFProbeVolatileFields carry the probed file's own path rather than anything
// about the media, so they are not compared.
var FFProbeVolatileFields = []string{"filename"}

// FFProbeFeatures strips the fields that describe where the file happened to
// be rather than what it contains.
func FFProbeFeatures(data map[string]any) map[string]any {
	features := map[string]any{}
	for key, value := range data {
		if key != "format" {
			features[key] = value
			continue
		}
		format, ok := value.(map[string]any)
		if !ok {
			features[key] = value
			continue
		}
		stripped := map[string]any{}
		for name, entry := range format {
			if !isVolatileFFProbeField(name) {
				stripped[name] = entry
			}
		}
		features[key] = stripped
	}
	return features
}

func isVolatileFFProbeField(name string) bool {
	for _, volatile := range FFProbeVolatileFields {
		if volatile == name {
			return true
		}
	}
	return false
}

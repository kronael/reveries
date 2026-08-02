package extractor

import (
	"math"
	"regexp"
	"strings"
)

// ImagePreviewLogModule is the @home-gallery/logger module name the preview
// stage logs under.
const ImagePreviewLogModule = "extractor.image.preview"

// RawPreviewSuffix is the preview a raw image is rendered to first.
const RawPreviewSuffix = "raw-preview.jpg"

// supportedImagePattern lists the extensions the stage renders from. It is
// deliberately unanchored, matching the source: an extension that merely
// contains one of these names is accepted.
var supportedImagePattern = regexp.MustCompile(`(jpe?g|jpe|png|tiff?|gif|thm|webp|avif)`)

// FileExtension reports the lower cased extension of a filename. A name with
// no dot, or one starting with it, has none.
func FileExtension(filename string) string {
	position := strings.LastIndex(filename, ".")
	if position <= 0 {
		return ""
	}
	return strings.ToLower(filename[position+1:])
}

// IsSupportedImage reports whether the stage can render a preview from a file.
func IsSupportedImage(filename string) bool {
	return supportedImagePattern.MatchString(FileExtension(filename))
}

// MaxImageSizeBy reports the longest edge the exif data names, or zero.
func MaxImageSizeBy(width, height float64) float64 {
	if width == 0 || height == 0 {
		return 0
	}
	return math.Max(width, height)
}

// PreviewStep is one preview the stage would render.
type PreviewStep struct {
	Size float64
	// FromSize is the preview this one is rendered from, or zero when it is
	// rendered from the original file.
	FromSize float64
	// Existing marks a preview that is already stored and only reused as the
	// source of the next one.
	Existing bool
}

// PreviewPlan is what the stage would do for one entry.
type PreviewPlan struct {
	// Skipped marks an entry whose previews all exist.
	Skipped bool
	Steps   []PreviewStep
	Created []float64
}

// PlanImagePreviews reports which previews the stage renders and what each is
// rendered from.
//
// Rendering starts at the first missing size, and each preview is rendered
// from the one before it, so a large original is only read once. A size that
// already exists is reused as the source of the next.
func PlanImagePreviews(
	has func(size float64) bool,
	previewSizes []float64,
) PreviewPlan {
	firstMissing := -1
	for index, size := range previewSizes {
		if !has(size) {
			firstMissing = index
			break
		}
	}
	if firstMissing < 0 {
		return PreviewPlan{Skipped: true, Steps: []PreviewStep{}, Created: []float64{}}
	}

	plan := PreviewPlan{Steps: []PreviewStep{}, Created: []float64{}}
	from := float64(0)
	if firstMissing > 0 {
		from = previewSizes[firstMissing-1]
	}

	for _, size := range previewSizes[firstMissing:] {
		if has(size) {
			plan.Steps = append(plan.Steps, PreviewStep{
				Size: size, FromSize: from, Existing: true,
			})
			from = size
			continue
		}
		plan.Steps = append(plan.Steps, PreviewStep{Size: size, FromSize: from})
		plan.Created = append(plan.Created, size)
		from = size
	}
	return plan
}

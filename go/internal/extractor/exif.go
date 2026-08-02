package extractor

// ExifLogModule is the @home-gallery/logger module name the exif extractor
// logs under.
const ExifLogModule = "extractor.image.exif"

// ExifSuffix is the storage suffix of extracted exif data.
const ExifSuffix = "exif.json"

// ExifTypes are the entry types exif data is read from.
var ExifTypes = []string{"image", "rawImage", "video", "meta"}

// ExifTest reports whether an entry still needs its exif data read.
func ExifTest(storage Storage, entry *Entry) bool {
	supported := false
	for _, exifType := range ExifTypes {
		if entry.Type == exifType {
			supported = true
			break
		}
	}
	return supported && !storage.HasFile(entry, ExifSuffix)
}

package plugins

import "github.com/reveries-gallery/reveries/go/internal/storage"

// GalleryArtifactSuffixes are the artifact suffixes the gallery keeps for
// itself: what its own extractors write, and the legacy similarity embeddings
// its database build reads. A service capability cannot declare one of them.
var GalleryArtifactSuffixes = map[string]bool{
	"exif.json":                  true,
	"ffprobe.json":               true,
	"geo-reverse.json":           true,
	"raw-preview-exif.json":      true,
	"similarity-embeddings.json": true,
	"vibrant.json":               true,
}

func metaKey(entrySuffix string) string {
	return storage.GetMetaKeyName("0-" + entrySuffix)
}

func isReservedSuffix(entrySuffix string) bool {
	for reserved := range GalleryArtifactSuffixes {
		if metaKey(reserved) == metaKey(entrySuffix) {
			return true
		}
	}
	return false
}

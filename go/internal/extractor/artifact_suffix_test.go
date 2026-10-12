package extractor

import (
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func TestEveryJSONArtifactThePipelineWritesIsReservedFromServices(t *testing.T) {
	for _, suffix := range []string{
		ExifSuffix, FFProbeSuffix, GeoReverseSuffix, RawPreviewExifSuffix, VibrantSuffix,
	} {
		if !plugins.GalleryArtifactSuffixes[suffix] {
			t.Errorf("%s is written by the pipeline but a service may declare it", suffix)
		}
	}
}

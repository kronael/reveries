package extractor

import "testing"

func TestBlackPixelsProduceLiteralNodeSwatch(t *testing.T) {
	swatches := vibrantQuantize([]uint8{0, 0, 0, 255, 0, 0, 0, 255})
	if len(swatches) != 1 {
		t.Fatalf("swatches: %+v", swatches)
	}
	swatch := swatches[0]
	if len(swatch.RGB) != 3 || swatch.RGB[0] != 4 || swatch.RGB[1] != 4 ||
		swatch.RGB[2] != 4 || swatch.Population != 2 {
		t.Fatalf("black swatch: %+v", swatch)
	}
}

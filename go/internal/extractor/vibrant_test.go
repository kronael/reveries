package extractor

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

const vibrantSyntheticJPEG = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAMCAgICAgMCAgIDAwMDBAYEBAQEBAgG" +
	"BgUGCQgKCgkICQkKDA8MCgsOCwkJDRENDg8QEBEQCgwSExIQEw8QEBD/2wBDAQMD" +
	"AwQDBAgEBAgQCwkLEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEB" +
	"AQEBAQEBAQEBAQEBAQEBD/wAARCABAAEADAREAAhEBAxEB/8QAGAABAQEBAQAAAA" +
	"AAAAAAAAAAAAUJBgj/xAAUEAEAAAAAAAAAAAAAAAAAAAAA/8QAGAEBAQEBAQAAAA" +
	"AAAAAAAAAAAAgJBwb/xAAUEQEAAAAAAAAAAAAAAAAAAAAA/9oADAMBAAIRAxEAPw" +
	"Dj3glxgAALrrrIcAABCcia8AAALrrrIcAABCcia8AAALrrrIcAABCcia8AAALrrr" +
	"IcAAB6bTI0QAAAZjqbSuAAA04TIqgAABmOptK4AADThMiqAAAGY6m0rgAANOEyK" +
	"oAAAZjqbSuAAA//2Q=="

func TestSyntheticJPEGProducesValidVibrantPalette(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(vibrantSyntheticJPEG)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "quadrants.jpg")
	if err := os.WriteFile(filename, data, 0o600); err != nil {
		t.Fatal(err)
	}
	assertValidVibrantPalette(t, filename)
}

func TestLicensedJPEGsProduceValidVibrantPalettes(t *testing.T) {
	root := filepath.Join("..", "..", "..", "tests", "fixtures", "gallery", "storage")
	files := map[string]string{
		"golden retriever": "4f/e2/4e1a255936f2c307194bd57e5f6a38cacda3-image-preview-128.jpg",
		"beach sunset":     "67/84/274f53a6c8e20461ea2077cddda4dae3e916-image-preview-128.jpg",
		"mountain lake":    "40/3e/b372e8727ba9a6b3509f54721a20a900dea6-image-preview-128.jpg",
		"city night":       "1e/ff/d5b35d539e47090dfe3a81dd17e70556a00d-image-preview-128.jpg",
		"sunflower field":  "e5/5e/5daf1533c6fd4665b00d3a440ae1753d9e92-image-preview-128.jpg",
		"desert dunes":     "cc/c9/180113ee2806b402f174ed7bdd43ab6c9f54-image-preview-128.jpg",
		"cat window":       "a9/b8/66ad8d32b8b70e7eeb9786f9e3d3664505b6-image-preview-128.jpg",
		"butterfly flower": "35/20/be683f79f729faa1d19877d064b35d2bbce7-image-preview-128.jpg",
	}
	for name, filename := range files {
		t.Run(name, func(t *testing.T) {
			assertValidVibrantPalette(t, filepath.Join(root, filename))
		})
	}
}

func assertValidVibrantPalette(t *testing.T, filename string) {
	t.Helper()
	palette, err := extractVibrantPalette(filename)
	if err != nil {
		t.Fatal(err)
	}
	swatches := []*vibrantSwatch{
		palette.Vibrant, palette.LightVibrant, palette.DarkVibrant,
		palette.Muted, palette.LightMuted, palette.DarkMuted,
	}
	present := 0
	for _, swatch := range swatches {
		if swatch == nil {
			continue
		}
		present++
		if len(swatch.RGB) != 3 {
			t.Fatalf("swatch rgb len = %d, want 3", len(swatch.RGB))
		}
		for _, channel := range swatch.RGB {
			if channel < 0 || channel > 255 {
				t.Fatalf("swatch rgb channel out of range: %v", swatch.RGB)
			}
		}
	}
	if present == 0 {
		t.Fatal("vibrant palette has no swatches")
	}
}

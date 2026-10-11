package extractor

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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

func TestDownsampledRGBAProducesLiteralJimpPixels(t *testing.T) {
	const width = 13
	const height = 11
	source := make([]uint8, width*height*4)
	for index := range width * height {
		source[index*4] = uint8(index*17 + 3)
		source[index*4+1] = uint8(index*29 + 5)
		source[index*4+2] = uint8(index*43 + 7)
		source[index*4+3] = 255
	}
	expected := []uint8{
		133, 118, 126, 255, 113, 128, 125, 255, 115, 122, 124, 255,
		128, 133, 117, 255, 108, 122, 131, 255, 153, 138, 133, 255,
	}
	resized := resizeJimp(source, width, height)
	if resized.width != 3 || resized.height != 2 ||
		!bytes.Equal(resized.data, expected) {
		t.Fatalf("size=%dx%d pixels=%v", resized.width, resized.height, resized.data)
	}
}

func TestSyntheticJPEGProducesLiteralNodeVibrantArtifact(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(vibrantSyntheticJPEG)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "quadrants.jpg")
	if err := os.WriteFile(filename, data, 0o600); err != nil {
		t.Fatal(err)
	}
	expected := `{"Vibrant":{"rgb":[228,60,68],"population":36},` +
		`"LightVibrant":{"rgb":[244,164,100],"population":36},` +
		`"DarkVibrant":{"rgb":[36,68,84],"population":36},` +
		`"Muted":{"rgb":[140,116,92],"population":6},` +
		`"LightMuted":{"rgb":[142.86144578313252,69.1265060240964,10.13855421686747],"population":0},` +
		`"DarkMuted":{"rgb":[45.9,86.69999999999997,107.1],"population":0}}`
	assertVibrantArtifact(t, filename, expected)
}

func TestLicensedJPEGsProduceLiteralNodeVibrantArtifacts(t *testing.T) {
	root := filepath.Join("..", "..", "..", "tests", "fixtures", "gallery", "storage")
	tests := []struct {
		name     string
		filename string
		expected string
	}{
		{
			name:     "golden retriever",
			filename: "4f/e2/4e1a255936f2c307194bd57e5f6a38cacda3-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[172.5,127.5,82.49999999999999],"population":0},` +
				`"LightVibrant":{"rgb":[212.1,188.7,165.29999999999998],"population":0},` +
				`"DarkVibrant":{"rgb":[92,68,44],"population":1},` +
				`"Muted":{"rgb":[155,134,115],"population":35},` +
				`"LightMuted":{"rgb":[201,189,176],"population":33},` +
				`"DarkMuted":{"rgb":[79,55,46],"population":9}}`,
		},
		{
			name:     "beach sunset",
			filename: "67/84/274f53a6c8e20461ea2077cddda4dae3e916-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[228,92,52],"population":1},` +
				`"LightVibrant":{"rgb":[241,139,92],"population":11},` +
				`"DarkVibrant":{"rgb":[117.03391304347826,38.62695652173913,15.566086956521746],"population":0},` +
				`"Muted":{"rgb":[164,88,79],"population":23},` +
				`"LightMuted":{"rgb":[140.89830508474574,52.728813559322035,12.101694915254244],"population":0},` +
				`"DarkMuted":{"rgb":[43,44,68],"population":10}}`,
		},
		{
			name:     "mountain lake",
			filename: "40/3e/b372e8727ba9a6b3509f54721a20a900dea6-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[33,104,185],"population":20},` +
				`"LightVibrant":{"rgb":[142,172,212],"population":3},` +
				`"DarkVibrant":{"rgb":[71,81,28],"population":7},` +
				`"Muted":{"rgb":[93,115,147],"population":19},` +
				`"LightMuted":{"rgb":[137,154,178],"population":22},` +
				`"DarkMuted":{"rgb":[72,81,43],"population":24}}`,
		},
		{
			name:     "city night",
			filename: "1e/ff/d5b35d539e47090dfe3a81dd17e70556a00d-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[76,94,164],"population":17},` +
				`"LightVibrant":{"rgb":[164.39000000000001,174.335,213.01],"population":0},` +
				`"DarkVibrant":{"rgb":[108,52,28],"population":1},` +
				`"Muted":{"rgb":[87,103,164],"population":18},` +
				`"LightMuted":{"rgb":[116,132,180],"population":4},` +
				`"DarkMuted":{"rgb":[80,50,40],"population":23}}`,
		},
		{
			name:     "sunflower field",
			filename: "e5/5e/5daf1533c6fd4665b00d3a440ae1753d9e92-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[105.2380952380952,119.40476190476188,149.7619047619048],"population":0},` +
				`"LightVibrant":{"rgb":[177.1238095238095,184.49047619047616,200.2761904761905],"population":0},` +
				`"DarkVibrant":{"rgb":[54.723809523809514,62.09047619047618,77.87619047619049],"population":0},` +
				`"Muted":{"rgb":[68,76,92],"population":52},` +
				`"LightMuted":{"rgb":[63.14285714285712,71.6428571428571,89.85714285714288],"population":0},` +
				`"DarkMuted":{"rgb":[52,59,74],"population":61}}`,
		},
		{
			name:     "desert dunes",
			filename: "cc/c9/180113ee2806b402f174ed7bdd43ab6c9f54-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[164,100,68],"population":10},` +
				`"LightVibrant":{"rgb":[159,192,234],"population":24},` +
				`"DarkVibrant":{"rgb":[89,57,42],"population":16},` +
				`"Muted":{"rgb":[171,115,83],"population":24},` +
				`"LightMuted":{"rgb":[207,174,151],"population":12},` +
				`"DarkMuted":{"rgb":[104,66,49],"population":21}}`,
		},
		{
			name:     "cat window",
			filename: "a9/b8/66ad8d32b8b70e7eeb9786f9e3d3664505b6-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[172,124,76],"population":1},` +
				`"LightVibrant":{"rgb":[214.36451612903224,188.7,163.03548387096777],"population":0},` +
				`"DarkVibrant":{"rgb":[84,52,28],"population":2},` +
				`"Muted":{"rgb":[145,114,84],"population":24},` +
				`"LightMuted":{"rgb":[180,188,201],"population":25},` +
				`"DarkMuted":{"rgb":[93,73,56],"population":26}}`,
		},
		{
			name:     "butterfly flower",
			filename: "35/20/be683f79f729faa1d19877d064b35d2bbce7-image-preview-128.jpg",
			expected: `{"Vibrant":{"rgb":[200.35714285714295,200.35714285714297,54.64285714285703],"population":0},` +
				`"LightVibrant":{"rgb":[252,252,244],"population":8},` +
				`"DarkVibrant":{"rgb":[104.18571428571433,104.18571428571434,28.414285714285658],"population":0},` +
				`"Muted":{"rgb":[118,153,105],"population":24},` +
				`"LightMuted":{"rgb":[188,212,172],"population":1},` +
				`"DarkMuted":{"rgb":[62,105,66],"population":6}}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertVibrantArtifact(t, filepath.Join(root, test.filename), test.expected)
		})
	}
}

func assertVibrantArtifact(t *testing.T, filename, expected string) {
	t.Helper()
	palette, err := extractVibrantPalette(filename)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(palette)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != expected {
		t.Fatalf("artifact mismatch\nwant %s\n got %s", expected, data)
	}
}

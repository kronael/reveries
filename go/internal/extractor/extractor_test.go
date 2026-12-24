package extractor

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/storage"
)

func TestAcceptLanguageBuildsQualityValues(t *testing.T) {
	tests := []struct {
		languages []string
		want      string
	}{
		{languages: []string{"en"}, want: "en,*;q=0.5"},
		{languages: []string{"en", "de"}, want: "en,de;q=0.8,*;q=0.5"},
		{languages: []string{"de", "en", "fr"}, want: "de,en;q=0.8,fr;q=0.7,*;q=0.5"},
		{languages: nil, want: "*;q=0.5"},
	}

	for _, test := range tests {
		if got := AcceptLanguage(test.languages); got != test.want {
			t.Errorf("AcceptLanguage(%v) = %q, want %q", test.languages, got, test.want)
		}
	}
}

func TestParseGeoPositionFormatsAndValidates(t *testing.T) {
	tests := []struct {
		position  string
		latitude  string
		longitude string
		valid     bool
	}{
		{position: "48.1234567 11.5", latitude: "48.1234567", longitude: "11.5000000", valid: true},
		{position: "-33.8688 151.2093", latitude: "-33.8688000", longitude: "151.2093000", valid: true},
		{position: "4.8e1 1.15e1", latitude: "48.0000000", longitude: "11.5000000", valid: true},
		// The origin and anything within a thousandth of it is discarded.
		{position: "0 0", latitude: "0.0000000", longitude: "0.0000000"},
		{position: "0.0001 0.0002", latitude: "0.0001000", longitude: "0.0002000"},
		{position: "48.1, 11.5"},
		{position: "48.1"},
		{position: ""},
		{position: "abc def"},
	}

	for _, test := range tests {
		parsed, valid := ParseGeoPosition(test.position)
		if valid != test.valid {
			t.Errorf("ParseGeoPosition(%q) valid = %v, want %v",
				test.position, valid, test.valid)
		}
		if test.latitude != "" && parsed.Latitude != test.latitude {
			t.Errorf("ParseGeoPosition(%q) lat = %q, want %q",
				test.position, parsed.Latitude, test.latitude)
		}
		if test.longitude != "" && parsed.Longitude != test.longitude {
			t.Errorf("ParseGeoPosition(%q) lon = %q, want %q",
				test.position, parsed.Longitude, test.longitude)
		}
	}
}

func TestGeoURLCarriesTheFixedCoordinates(t *testing.T) {
	position := GeoPosition{Latitude: "48.1000000", Longitude: "11.5000000"}
	want := "http://geo.test/reverse?format=jsonv2&lat=48.1000000" +
		"&lon=11.5000000&polygon_geojson=1"
	if got := GeoURL("http://geo.test", position); got != want {
		t.Errorf("GeoURL = %q, want %q", got, want)
	}
	if got := position.String(); got != "48.1000000/11.5000000" {
		t.Errorf("String = %q", got)
	}
}

func TestIsGeoResponseSuccessfulAcceptsInformational(t *testing.T) {
	for _, status := range []int{100, 200, 204, 299} {
		if !IsGeoResponseSuccessful(status) {
			t.Errorf("%d rejected", status)
		}
	}
	for _, status := range []int{99, 300, 404, 429, 500} {
		if IsGeoResponseSuccessful(status) {
			t.Errorf("%d accepted", status)
		}
	}
}

func TestUsesNativeCommandMatchesExactly(t *testing.T) {
	tests := []struct {
		useNative []string
		tool      string
		want      bool
	}{
		{useNative: []string{"ffmpeg"}, tool: "ffmpeg", want: true},
		{useNative: []string{"ffmpeg", "ffprobe"}, tool: "ffprobe", want: true},
		{useNative: []string{"ffprobe"}, tool: "ffmpeg"},
		{useNative: nil, tool: "ffmpeg"},
		{useNative: []string{"FFMPEG"}, tool: "ffmpeg"},
		{useNative: []string{"ffmpeg2"}, tool: "ffmpeg"},
	}

	for _, test := range tests {
		if got := UsesNativeCommand(test.useNative, test.tool); got != test.want {
			t.Errorf("UsesNativeCommand(%v, %q) = %v, want %v",
				test.useNative, test.tool, got, test.want)
		}
	}
}

func TestParseGPSCoordinateConvertsToDecimalDegrees(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{value: `48 deg 7' 24.44" N`, want: 48 + 7.0/60 + 24.44/3600, ok: true},
		{value: `11 deg 30' 0.00" E`, want: 11.5, ok: true},
		// A southern or western coordinate is negative.
		{value: `33 deg 52' 7.68" S`, want: -(33 + 52.0/60 + 7.68/3600), ok: true},
		{value: `151 deg 12' 33.48" W`, want: -(151 + 12.0/60 + 33.48/3600), ok: true},
		{value: "48.1234"},
		{value: ""},
		{value: `48 deg 7' 24.44"`},
	}

	for _, test := range tests {
		got, ok := ParseGPSCoordinate(test.value)
		if ok != test.ok {
			t.Errorf("ParseGPSCoordinate(%q) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && math.Abs(got-test.want) > 1e-9 {
			t.Errorf("ParseGPSCoordinate(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestParseGPSPositionTagJoinsWithASpace(t *testing.T) {
	position, ok := ParseGPSPositionTag(`48 deg 7' 24.44" N, 11 deg 30' 0.00" E`)
	if !ok {
		t.Fatal("a printed position was not converted")
	}
	if !strings.HasPrefix(position, "48.123") || !strings.HasSuffix(position, " 11.5") {
		t.Errorf("position = %q", position)
	}

	if _, ok := ParseGPSPositionTag("48.1 11.5"); ok {
		t.Error("a decimal pair was treated as a printed position")
	}
}

func TestExtractVideoReportsAMissingFFProbe(t *testing.T) {
	options := PipelineOptions{FFProbe: filepath.Join(t.TempDir(), "ffprobe")}
	setPipelineDefaults(&options)
	err := extractVideo(t.Context(), options, "video.mp4", &storage.Entry{})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing ffprobe: got %v, want %v", err, os.ErrNotExist)
	}
}

func TestMaxVideoSizeReadsTheLongestEdge(t *testing.T) {
	stream := func(codec string, width, height float64) any {
		entry := map[string]any{"codec_type": codec}
		if width != 0 {
			entry["width"] = width
		}
		if height != 0 {
			entry["height"] = height
		}
		return entry
	}

	tests := []struct {
		label   string
		streams []any
		want    float64
	}{
		{label: "a landscape video", streams: []any{stream("video", 1920, 1080)}, want: 1920},
		{label: "a portrait video", streams: []any{stream("video", 480, 854)}, want: 854},
		{
			label:   "an audio stream is ignored",
			streams: []any{stream("audio", 0, 0), stream("video", 320, 240)},
			want:    320,
		},
		{
			label:   "a stream without dimensions is ignored",
			streams: []any{stream("video", 0, 0), stream("video", 800, 600)},
			want:    800,
		},
		{
			label:   "a zero dimension is ignored",
			streams: []any{stream("video", 0, 1080)},
			want:    1920,
		},
		// Every stream unusable reduces to zero, which takes the fallback.
		{label: "no usable stream", streams: []any{stream("audio", 0, 0)}, want: 1920},
		{label: "no streams at all", want: 1920},
	}

	for _, test := range tests {
		if got := MaxVideoSize(test.streams, 1920); got != test.want {
			t.Errorf("%s: size = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestMaxImageSizeByNeedsBothDimensions(t *testing.T) {
	if got := MaxImageSizeBy(1920, 1080); got != 1920 {
		t.Errorf("size = %v", got)
	}
	if got := MaxImageSizeBy(480, 854); got != 854 {
		t.Errorf("portrait size = %v", got)
	}
	for _, dimensions := range [][2]float64{{0, 1080}, {1920, 0}, {0, 0}} {
		if got := MaxImageSizeBy(dimensions[0], dimensions[1]); got != 0 {
			t.Errorf("MaxImageSizeBy(%v) = %v, want zero", dimensions, got)
		}
	}
}

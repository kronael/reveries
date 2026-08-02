package extractor

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type stubStorage struct {
	files   map[string]map[string]bool
	preview string
	writes  []string
	readErr error
}

func newStubStorage(entry *Entry, suffixes ...string) *stubStorage {
	files := map[string]bool{}
	for _, suffix := range suffixes {
		files[suffix] = true
	}
	return &stubStorage{
		files:   map[string]map[string]bool{entry.String(): files},
		preview: "preview",
	}
}

func (storage *stubStorage) HasFile(entry *Entry, suffix string) bool {
	return storage.files[entry.String()][suffix]
}

func (storage *stubStorage) ReadFile(entry *Entry, suffix string) ([]byte, error) {
	if storage.readErr != nil {
		return nil, storage.readErr
	}
	return []byte(storage.preview), nil
}

func (storage *stubStorage) WriteFile(entry *Entry, suffix string, data any) error {
	storage.writes = append(storage.writes, suffix)
	storage.files[entry.String()][suffix] = true
	return nil
}

type stubLog struct {
	messages []string
}

func (log *stubLog) Debug(message string) { log.messages = append(log.messages, "debug: "+message) }
func (log *stubLog) Info(message string)  { log.messages = append(log.messages, "info: "+message) }
func (log *stubLog) Warn(message string)  { log.messages = append(log.messages, "warn: "+message) }
func (log *stubLog) Error(message string) { log.messages = append(log.messages, "error: "+message) }

func testEntry(mediaType string) *Entry {
	return &Entry{
		SHA1Sum:   "0123456789abcdef",
		IndexName: "files",
		Filename:  "photo.jpg",
		Type:      mediaType,
	}
}

func TestEntryStringsLikeAStorageEntry(t *testing.T) {
	entry := testEntry("image")
	if entry.String() != "0123456:files:photo.jpg" {
		t.Errorf("String() = %q", entry.String())
	}

	short := &Entry{SHA1Sum: "abc", IndexName: "i", Filename: "f"}
	if short.String() != "abc:i:f" {
		t.Errorf("short String() = %q", short.String())
	}
}

func testOptions() APIServerOptions {
	return APIServerOptions{
		Name:                 "similarity embeddings",
		APIPath:              "/embeddings",
		ImagePreviewSuffixes: []string{"image-preview-320.jpg", "image-preview-800.jpg"},
		EntrySuffix:          "semantic-embeddings.json",
		Concurrent:           1,
		Timeout:              5,
	}
}

func TestTestAcceptsOnlyImagesNeedingTheResult(t *testing.T) {
	tests := []struct {
		label    string
		entry    *Entry
		suffixes []string
		want     bool
	}{
		{
			label:    "image with a preview",
			entry:    testEntry("image"),
			suffixes: []string{"image-preview-800.jpg"},
			want:     true,
		},
		{
			label:    "raw image with a preview",
			entry:    testEntry("rawImage"),
			suffixes: []string{"image-preview-320.jpg"},
			want:     true,
		},
		{
			label:    "video",
			entry:    testEntry("video"),
			suffixes: []string{"image-preview-800.jpg"},
		},
		{
			label:    "unknown type",
			entry:    testEntry(""),
			suffixes: []string{"image-preview-800.jpg"},
		},
		{
			label: "no preview",
			entry: testEntry("image"),
		},
		{
			label:    "result already stored",
			entry:    testEntry("image"),
			suffixes: []string{"image-preview-800.jpg", "semantic-embeddings.json"},
		},
	}

	for _, test := range tests {
		storage := newStubStorage(test.entry, test.suffixes...)
		api := NewAPIServerEntry(storage, testOptions(), nil, nil)
		if got := api.Test(test.entry); got != test.want {
			t.Errorf("%s: Test = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestEntryFileBySuffixesReturnsTheFirstMatch(t *testing.T) {
	entry := testEntry("image")
	storage := newStubStorage(entry, "image-preview-320.jpg", "image-preview-800.jpg")

	suffix, ok := EntryFileBySuffixes(storage, entry, testOptions().ImagePreviewSuffixes)
	if !ok || suffix != "image-preview-320.jpg" {
		t.Errorf("suffix = %q/%v, want the first configured suffix", suffix, ok)
	}

	empty := newStubStorage(entry)
	if _, ok := EntryFileBySuffixes(empty, entry, testOptions().ImagePreviewSuffixes); ok {
		t.Error("reported a suffix without any stored preview")
	}
}

// scriptedServer replays statuses and bodies in order.
func scriptedServer(t *testing.T, responses ...[2]string) *httptest.Server {
	t.Helper()
	served := 0
	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			response := [2]string{"200", "{}"}
			if served < len(responses) {
				response = responses[served]
			}
			served++
			status := 200
			fmt.Sscanf(response[0], "%d", &status)
			writer.WriteHeader(status)
			fmt.Fprint(writer, response[1])
		},
	))
	t.Cleanup(server.Close)
	return server
}

func TestProcessStoresTheResponse(t *testing.T) {
	entry := testEntry("image")
	storage := newStubStorage(entry, "image-preview-800.jpg")
	server := scriptedServer(t, [2]string{"200", `{"model":"siglip","version":"1","data":[0.5]}`})

	options := testOptions()
	options.APIServerURL = server.URL
	options.ValidateResponse = ValidateSigLIPEmbedding
	log := &stubLog{}
	api := NewAPIServerEntry(storage, options, nil, log)

	api.Process(entry)

	if !reflect.DeepEqual(storage.writes, []string{"semantic-embeddings.json"}) {
		t.Errorf("writes = %v, want the entry suffix", storage.writes)
	}
	if api.CurrentErrors() != 0 {
		t.Errorf("errors = %d, want none", api.CurrentErrors())
	}
	want := "debug: Fetched similarity embeddings for 0123456:files:photo.jpg"
	if !reflect.DeepEqual(log.messages, []string{want}) {
		t.Errorf("messages = %v, want [%q]", log.messages, want)
	}
}

func TestProcessRecordsFailures(t *testing.T) {
	tests := []struct {
		label    string
		status   string
		body     string
		validate func(any) error
		want     string
	}{
		{
			label:  "server error",
			status: "500",
			body:   "boom",
			want: "warn: Failed to fetch similarity embeddings for " +
				"0123456:files:photo.jpg: Error: Request was not successful: 500",
		},
		{
			label:  "unparsable body",
			status: "200",
			body:   "not json",
			want: "warn: Failed to fetch similarity embeddings for " +
				"0123456:files:photo.jpg: Error: Failed to parse response body as json",
		},
		{
			label:    "invalid embedding",
			status:   "200",
			body:     `{"model":"clip"}`,
			validate: ValidateSigLIPEmbedding,
			want: "warn: Failed to fetch similarity embeddings for " +
				"0123456:files:photo.jpg: Error: Invalid SigLIP embedding response",
		},
	}

	for _, test := range tests {
		entry := testEntry("image")
		storage := newStubStorage(entry, "image-preview-800.jpg")
		server := scriptedServer(t, [2]string{test.status, test.body})

		options := testOptions()
		options.APIServerURL = server.URL
		options.ValidateResponse = test.validate
		log := &stubLog{}
		api := NewAPIServerEntry(storage, options, nil, log)

		api.Process(entry)

		if len(storage.writes) != 0 {
			t.Errorf("%s: stored %v despite a failure", test.label, storage.writes)
		}
		if api.CurrentErrors() != 1 {
			t.Errorf("%s: errors = %d, want 1", test.label, api.CurrentErrors())
		}
		if !reflect.DeepEqual(log.messages, []string{test.want}) {
			t.Errorf("%s: messages = %v, want [%q]", test.label, log.messages, test.want)
		}
	}
}

func TestProcessRepaysTheErrorBudgetOnSuccess(t *testing.T) {
	entry := testEntry("image")
	storage := newStubStorage(entry, "image-preview-800.jpg")
	server := scriptedServer(t,
		[2]string{"500", ""},
		[2]string{"200", `{"model":"siglip","version":"1","data":[0.5]}`},
	)

	options := testOptions()
	options.APIServerURL = server.URL
	api := NewAPIServerEntry(storage, options, nil, nil)

	api.Process(entry)
	if api.CurrentErrors() != 1 {
		t.Fatalf("errors after failure = %d, want 1", api.CurrentErrors())
	}

	// The entry suffix is stored by the first success, so use a fresh entry.
	second := &Entry{SHA1Sum: "abcdef0", IndexName: "files", Filename: "other.jpg", Type: "image"}
	storage.files[second.String()] = map[string]bool{"image-preview-800.jpg": true}
	api.Process(second)

	if api.CurrentErrors() != 0 {
		t.Errorf("errors after success = %d, want 0", api.CurrentErrors())
	}
}

func TestProcessStopsAfterTheErrorThreshold(t *testing.T) {
	server := scriptedServer(t)
	options := testOptions()
	options.APIServerURL = server.URL

	storage := &stubStorage{files: map[string]map[string]bool{}, preview: "preview"}
	log := &stubLog{}

	entries := make([]*Entry, 9)
	for index := range entries {
		entries[index] = &Entry{
			SHA1Sum:   fmt.Sprintf("sha%05d", index),
			IndexName: "files",
			Filename:  fmt.Sprintf("photo-%d.jpg", index),
			Type:      "image",
		}
		storage.files[entries[index].String()] = map[string]bool{
			"image-preview-800.jpg": true,
		}
	}

	// A failing validator makes every processed entry spend the budget.
	options.ValidateResponse = func(any) error { return errInvalidSigLIP }
	api := NewAPIServerEntry(storage, options, nil, log)
	for _, entry := range entries {
		api.Process(entry)
	}

	if api.CurrentErrors() != ErrorThreshold+1 {
		t.Errorf("errors = %d, want %d", api.CurrentErrors(), ErrorThreshold+1)
	}
	threshold := 0
	for _, message := range log.messages {
		if message == "warn: Too many errors. Skip processing of similarity embeddings" {
			threshold++
		}
	}
	if threshold != 1 {
		t.Errorf("threshold warnings = %d, want exactly one", threshold)
	}
	if api.Test(entries[0]) {
		t.Error("extractor still accepts entries past the threshold")
	}
}

func TestValidateSigLIPEmbedding(t *testing.T) {
	valid := []string{
		`{"model":"siglip","version":"1","data":[0.5,-0.25]}`,
		`{"model":"siglip","version":"","data":[0]}`,
	}
	invalid := []string{
		`{"model":"siglip","version":"1","data":[]}`,
		`{"model":"siglip","version":"1"}`,
		`{"model":"siglip","version":1,"data":[0.5]}`,
		`{"model":"clip","version":"1","data":[0.5]}`,
		`{"version":"1","data":[0.5]}`,
		`{"model":"siglip","version":"1","data":[0.5,"x"]}`,
		`{"model":"siglip","version":"1","data":[0.5,null]}`,
		`{"model":"siglip","version":"1","data":{}}`,
		`{}`,
		`null`,
		`"text"`,
		`[]`,
	}

	for _, body := range valid {
		var data any
		if err := json.Unmarshal([]byte(body), &data); err != nil {
			t.Fatalf("fixture %s: %v", body, err)
		}
		if err := ValidateSigLIPEmbedding(data); err != nil {
			t.Errorf("%s rejected: %v", body, err)
		}
	}
	for _, body := range invalid {
		var data any
		if err := json.Unmarshal([]byte(body), &data); err != nil {
			t.Fatalf("fixture %s: %v", body, err)
		}
		if err := ValidateSigLIPEmbedding(data); err == nil {
			t.Errorf("%s accepted", body)
		} else if err.Error() != "Invalid SigLIP embedding response" {
			t.Errorf("%s error = %q", body, err.Error())
		}
	}
}

func TestParseResponseBodyReportsInvalidJSON(t *testing.T) {
	data, err := ParseResponseBody([]byte(`{"a":1}`))
	if err != nil {
		t.Fatalf("valid body returned %v", err)
	}
	if object, ok := data.(map[string]any); !ok || object["a"] != float64(1) {
		t.Errorf("data = %v", data)
	}

	if _, err := ParseResponseBody([]byte("not json")); err == nil {
		t.Error("invalid body accepted")
	} else if err.Error() != "Failed to parse response body as json" {
		t.Errorf("error = %q", err.Error())
	}
}

// IsDisabled and APIServerPreviewSizeFilter are not exported by the TypeScript
// module, so they carry no differential fixture and are pinned here.
func TestIsDisabledAcceptsAListOrASingleName(t *testing.T) {
	tests := []struct {
		disable any
		feature string
		want    bool
	}{
		{disable: []any{"similarDetection"}, feature: "similarDetection", want: true},
		{disable: []any{"objectDetection"}, feature: "similarDetection"},
		{disable: []any{"a", "similarDetection"}, feature: "similarDetection", want: true},
		{disable: []any{}, feature: "similarDetection"},
		{disable: "similarDetection", feature: "similarDetection", want: true},
		{disable: "other", feature: "similarDetection"},
		{disable: nil, feature: "similarDetection"},
		{disable: float64(1), feature: "similarDetection"},
		{disable: []any{float64(1)}, feature: "similarDetection"},
	}

	for _, test := range tests {
		if got := IsDisabled(test.disable, test.feature); got != test.want {
			t.Errorf("IsDisabled(%v, %q) = %v, want %v",
				test.disable, test.feature, got, test.want)
		}
	}
}

func TestAPIServerPreviewSizeFilterKeepsSmallPreviews(t *testing.T) {
	for _, size := range []float64{0, 320, 800} {
		if !APIServerPreviewSizeFilter(size) {
			t.Errorf("size %v rejected", size)
		}
	}
	for _, size := range []float64{801, 1024, 1920} {
		if APIServerPreviewSizeFilter(size) {
			t.Errorf("size %v accepted", size)
		}
	}
}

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

// The accepted range is wider than the media api client's.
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

func TestExifTestAcceptsMetadataTypes(t *testing.T) {
	tests := []struct {
		mediaType string
		files     []string
		want      bool
	}{
		{mediaType: "image", want: true},
		{mediaType: "rawImage", want: true},
		{mediaType: "video", want: true},
		{mediaType: "meta", want: true},
		{mediaType: "other"},
		{mediaType: ""},
		{mediaType: "Image"},
		{mediaType: "image", files: []string{"exif.json"}},
		{mediaType: "image", files: []string{"image-preview-800.jpg"}, want: true},
	}

	for _, test := range tests {
		entry := testEntry(test.mediaType)
		storage := newStubStorage(entry, test.files...)
		if got := ExifTest(storage, entry); got != test.want {
			t.Errorf("ExifTest(%q, %v) = %v, want %v",
				test.mediaType, test.files, got, test.want)
		}
	}
}

func TestFFProbeTestUpgradesOldMetadata(t *testing.T) {
	version := func(value float64) map[string]any {
		return map[string]any{"_gallery": map[string]any{"version": value}}
	}

	tests := []struct {
		label     string
		mediaType string
		metadata  any
		want      bool
		logged    bool
	}{
		{label: "no metadata", mediaType: "video", want: true},
		{label: "empty metadata", mediaType: "video", metadata: map[string]any{}, want: true, logged: true},
		{label: "version one", mediaType: "video", metadata: version(1), want: true, logged: true},
		{label: "current version", mediaType: "video", metadata: version(2)},
		{label: "newer version", mediaType: "video", metadata: version(3)},
		// A falsy stored version falls back to one.
		{label: "zero version", mediaType: "video", metadata: version(0), want: true, logged: true},
		{label: "an image is never probed", mediaType: "image", want: false},
		{label: "an image with old metadata is still skipped", mediaType: "image", metadata: version(1)},
		{label: "an unknown type", mediaType: ""},
	}

	for _, test := range tests {
		entry := &Entry{Type: test.mediaType}
		needed, logged := FFProbeTest(entry, test.metadata)
		if needed != test.want {
			t.Errorf("%s: needed = %v, want %v", test.label, needed, test.want)
		}
		if logged != test.logged {
			t.Errorf("%s: logged = %v, want %v", test.label, logged, test.logged)
		}
	}
}

// The parity fixtures run on linux, so the windows suffix is pinned here.
func TestNativeCommandAppendsTheWindowsSuffix(t *testing.T) {
	tests := []struct {
		command string
		windows bool
		want    string
	}{
		{command: "ffmpeg", want: "ffmpeg"},
		{command: "ffmpeg", windows: true, want: "ffmpeg.exe"},
		{command: "ffprobe", windows: true, want: "ffprobe.exe"},
		{command: "exiftool", windows: true, want: "exiftool.exe"},
		{command: "", windows: true, want: ".exe"},
		{command: "", want: ""},
	}

	for _, test := range tests {
		if got := NativeCommandFor(test.command, test.windows); got != test.want {
			t.Errorf("NativeCommandFor(%q, %v) = %q, want %q",
				test.command, test.windows, got, test.want)
		}
	}

	if NativeCommand("ffmpeg") != NativeCommandFor("ffmpeg", IsWindows()) {
		t.Error("NativeCommand does not follow the running platform")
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

func TestExifFeaturesSelectsOnlyThePipelineTags(t *testing.T) {
	tags := map[string]any{
		"Make":            "TestCam",
		"Model":           "Pixel 8",
		"ISO":             float64(400),
		"ExifToolVersion": 12.78,
		"FileName":        "photo.jpg",
		"Directory":       "/tmp",
	}

	features := ExifFeatures(tags)
	if features["Make"] != "TestCam" || features["ISO"] != float64(400) {
		t.Errorf("features = %v", features)
	}
	for _, volatile := range []string{"ExifToolVersion", "FileName", "Directory"} {
		if _, present := features[volatile]; present {
			t.Errorf("%s should not be a compared feature", volatile)
		}
		if !IsVolatileExifTag(volatile) {
			t.Errorf("%s is not marked volatile", volatile)
		}
	}
	if IsVolatileExifTag("Model") {
		t.Error("Model is marked volatile")
	}
}

func TestFFProbeFeaturesStripsTheProbedPath(t *testing.T) {
	data := map[string]any{
		"streams": []any{map[string]any{"codec_type": "video"}},
		"format": map[string]any{
			"filename":    "/tmp/clip.mp4",
			"duration":    "1.000000",
			"format_name": "mov,mp4,m4a,3gp,3g2,mj2",
		},
		"_gallery": map[string]any{"version": float64(2)},
	}

	features := FFProbeFeatures(data)
	format := features["format"].(map[string]any)
	// The probed path says where the file happened to be, not what it holds.
	if _, present := format["filename"]; present {
		t.Error("the probed path was kept")
	}
	if format["duration"] != "1.000000" {
		t.Errorf("duration = %v", format["duration"])
	}
	if features["_gallery"].(map[string]any)["version"] != float64(2) {
		t.Errorf("gallery version = %v", features["_gallery"])
	}
	if !isVolatileFFProbeField("filename") || isVolatileFFProbeField("duration") {
		t.Error("the volatile field list is wrong")
	}
}

func TestReadFFProbeReportsAMissingBinary(t *testing.T) {
	if _, err := ReadFFProbe("/nonexistent/ffprobe", "/nonexistent.mp4"); err == nil {
		t.Error("a missing binary was accepted")
	}
}

// frameStubStorage answers from a table and records what is added back.
type frameStubStorage struct {
	files map[string]bool
	added []string
}

func (storage *frameStubStorage) HasFile(entry *Entry, suffix string) bool {
	return storage.files[suffix]
}

func (storage *frameStubStorage) EntryFilename(entry *Entry, suffix string) string {
	return "/storage/" + suffix
}

func (storage *frameStubStorage) EntryDirname(entry *Entry) string {
	return "/storage"
}

func (storage *frameStubStorage) EntryBasename(entry *Entry, suffix string) string {
	return "base-" + suffix
}

func (storage *frameStubStorage) AddEntryBasename(entry *Entry, filename string) {
	storage.added = append(storage.added, filename)
}

func TestVideoFramesTestNeedsAPreviewAndNoFrames(t *testing.T) {
	tests := []struct {
		label     string
		mediaType string
		files     map[string]bool
		want      bool
	}{
		{
			label:     "a video with a preview",
			mediaType: "video",
			files:     map[string]bool{VideoPreviewSuffix: true},
			want:      true,
		},
		{label: "a video without a preview", mediaType: "video"},
		{
			label:     "a video that already has frames",
			mediaType: "video",
			files:     map[string]bool{VideoPreviewSuffix: true, FirstFrameSuffix: true},
		},
		{
			label:     "an image",
			mediaType: "image",
			files:     map[string]bool{VideoPreviewSuffix: true},
		},
	}

	for _, test := range tests {
		files := test.files
		if files == nil {
			files = map[string]bool{}
		}
		storage := &frameStubStorage{files: files}
		entry := &Entry{SHA1Sum: "abcdef", IndexName: "files", Filename: "a.mp4", Type: test.mediaType}
		if got := VideoFramesTest(storage, entry); got != test.want {
			t.Errorf("%s: test = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestExtractVideoFramesRecordsProducedFiles(t *testing.T) {
	storage := &frameStubStorage{files: map[string]bool{VideoPreviewSuffix: true}}
	entry := &Entry{SHA1Sum: "abcdef", IndexName: "files", Filename: "a.mp4", Type: "video"}
	log := &stubLog{}

	var asked FrameRequest
	ExtractVideoFrames(storage, entry, 4, func(request FrameRequest) ([]string, error) {
		asked = request
		return []string{"one.jpg", "two.jpg"}, nil
	}, log)

	if asked.FrameCount != 4 || asked.Source != "/storage/"+VideoPreviewSuffix {
		t.Errorf("request = %+v", asked)
	}
	if asked.FilenamePattern != "base-"+FramePatternSuffix {
		t.Errorf("pattern = %q", asked.FilenamePattern)
	}
	if !reflect.DeepEqual(storage.added, []string{"one.jpg", "two.jpg"}) {
		t.Errorf("added = %v", storage.added)
	}
	if len(log.messages) != 0 {
		t.Errorf("messages = %v, want none", log.messages)
	}
}

func TestExtractVideoFramesReportsFailures(t *testing.T) {
	storage := &frameStubStorage{files: map[string]bool{VideoPreviewSuffix: true}}
	entry := &Entry{SHA1Sum: "abcdef", IndexName: "files", Filename: "a.mp4", Type: "video"}
	log := &stubLog{}

	ExtractVideoFrames(storage, entry, 4, func(FrameRequest) ([]string, error) {
		return nil, errInvalidSigLIP
	}, log)

	if len(storage.added) != 0 {
		t.Errorf("added = %v, want none after a failure", storage.added)
	}
	if len(log.messages) != 1 || !strings.HasPrefix(log.messages[0], "error: ") {
		t.Errorf("messages = %v, want one error", log.messages)
	}
}

// The marks are spread from the start, so the last one sits before the end.
func TestFrameTimemarksSpreadFromTheStart(t *testing.T) {
	tests := []struct {
		count int
		want  []string
	}{
		{count: 1, want: []string{"0.0%"}},
		{count: 2, want: []string{"0.0%", "50.0%"}},
		{count: 4, want: []string{"0.0%", "25.0%", "50.0%", "75.0%"}},
		{count: 3, want: []string{"0.0%", "33.3%", "66.7%"}},
	}

	for _, test := range tests {
		if got := FrameTimemarks(test.count); !reflect.DeepEqual(got, test.want) {
			t.Errorf("FrameTimemarks(%d) = %v, want %v", test.count, got, test.want)
		}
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

func TestPosterPreviewSizesKeepWhatTheVideoCanFill(t *testing.T) {
	sizes := []float64{1920, 1280, 800, 320, 128}

	if got := PosterPreviewSizes(sizes, 640); !reflect.DeepEqual(got, []float64{320, 128}) {
		t.Errorf("small video sizes = %v", got)
	}
	if got := PosterPreviewSizes(sizes, 1920); !reflect.DeepEqual(got, sizes) {
		t.Errorf("full size video sizes = %v", got)
	}
	if got := PosterPreviewSizes(sizes, 64); len(got) != 0 {
		t.Errorf("tiny video sizes = %v, want none", got)
	}
	if got := MaxPreviewSize(sizes); got != 1920 {
		t.Errorf("largest preview = %v", got)
	}
}

func TestVideoPosterTestNeedsAVideoWithoutAPoster(t *testing.T) {
	entry := &Entry{SHA1Sum: "abcdef", IndexName: "files", Filename: "a.mp4", Type: "video"}
	empty := &frameStubStorage{files: map[string]bool{}}
	if !VideoPosterTest(empty, entry) {
		t.Error("a video without a poster was skipped")
	}

	withPoster := &frameStubStorage{files: map[string]bool{VideoPosterSuffix: true}}
	if VideoPosterTest(withPoster, entry) {
		t.Error("a video that already has a poster was processed")
	}

	image := &Entry{SHA1Sum: "abcdef", IndexName: "files", Filename: "a.jpg", Type: "image"}
	if VideoPosterTest(empty, image) {
		t.Error("an image was posted")
	}
}

func TestFileExtensionLowercasesTheSuffix(t *testing.T) {
	tests := []struct {
		filename string
		want     string
	}{
		{filename: "photo.jpg", want: "jpg"},
		{filename: "photo.JPEG", want: "jpeg"},
		{filename: "archive.tar.gz", want: "gz"},
		{filename: "photo", want: ""},
		// A name that starts with a dot has no extension.
		{filename: ".hidden", want: ""},
		{filename: "", want: ""},
	}

	for _, test := range tests {
		if got := FileExtension(test.filename); got != test.want {
			t.Errorf("FileExtension(%q) = %q, want %q", test.filename, got, test.want)
		}
	}
}

func TestIsSupportedImageAcceptsTheRenderableTypes(t *testing.T) {
	supported := []string{
		"photo.jpg", "photo.jpeg", "photo.JPG", "photo.jpe", "photo.png",
		"photo.tif", "photo.tiff", "photo.gif", "photo.thm", "photo.webp",
		"photo.avif",
		// The rule is not anchored, so a surrounding name still matches.
		"photo.xjpegx",
	}
	for _, filename := range supported {
		if !IsSupportedImage(filename) {
			t.Errorf("%s rejected", filename)
		}
	}

	unsupported := []string{"photo.heic", "photo.mp4", "photo.txt", "photo", ".hidden"}
	for _, filename := range unsupported {
		if IsSupportedImage(filename) {
			t.Errorf("%s accepted", filename)
		}
	}
}

func TestPlanImagePreviewsCascadesFromTheLargest(t *testing.T) {
	sizes := []float64{1920, 1280, 800, 320, 128}
	plan := func(existing ...float64) PreviewPlan {
		present := map[float64]bool{}
		for _, size := range existing {
			present[size] = true
		}
		return PlanImagePreviews(func(size float64) bool { return present[size] }, sizes)
	}

	// Each preview is rendered from the one before it, the first from the
	// original file.
	fresh := plan()
	if !reflect.DeepEqual(fresh.Created, sizes) {
		t.Errorf("created = %v", fresh.Created)
	}
	if fresh.Steps[0].FromSize != 0 || fresh.Steps[1].FromSize != 1920 {
		t.Errorf("cascade = %+v", fresh.Steps[:2])
	}

	partial := plan(1920, 1280)
	if !reflect.DeepEqual(partial.Created, []float64{800, 320, 128}) {
		t.Errorf("partial created = %v", partial.Created)
	}
	if partial.Steps[0].FromSize != 1280 {
		t.Errorf("partial resumes from %v", partial.Steps[0].FromSize)
	}

	// An existing preview inside the range is reused as the next source.
	gap := plan(1920, 800)
	if !reflect.DeepEqual(gap.Created, []float64{1280, 320, 128}) {
		t.Errorf("gap created = %v", gap.Created)
	}
	for _, step := range gap.Steps {
		if step.Size == 800 && !step.Existing {
			t.Error("the existing preview was re-rendered")
		}
		if step.Size == 320 && step.FromSize != 800 {
			t.Errorf("320 rendered from %v, want the existing 800", step.FromSize)
		}
	}

	if complete := plan(sizes...); !complete.Skipped || len(complete.Created) != 0 {
		t.Errorf("a complete set was not skipped: %+v", complete)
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

// stubLocalStorage reports which files exist and records what is written.
type stubLocalStorage struct {
	existing map[string]bool
	written  map[string]any
	released []string
	failLoad bool
}

func (storage *stubLocalStorage) HasFile(_ *Entry, suffix string) bool {
	return storage.existing[suffix]
}

func (storage *stubLocalStorage) ReadFile(_ *Entry, _ string) ([]byte, error) {
	return nil, errors.New("not read by this stage")
}

func (storage *stubLocalStorage) WriteFile(
	_ *Entry, suffix string, data any,
) error {
	if storage.written == nil {
		storage.written = map[string]any{}
	}
	storage.written[suffix] = data
	return nil
}

func (storage *stubLocalStorage) CreateLocalFile(
	_ *Entry, suffix string,
) (LocalFile, error) {
	if storage.failLoad {
		return nil, errors.New("no local copy")
	}
	return &stubLocalFile{storage: storage, suffix: suffix}, nil
}

type stubLocalFile struct {
	storage *stubLocalStorage
	suffix  string
}

func (file *stubLocalFile) File() string { return "/local/" + file.suffix }

func (file *stubLocalFile) Release() error {
	file.storage.released = append(file.storage.released, file.suffix)
	return nil
}

type stubExifReader struct{ fails bool }

func (reader stubExifReader) Read(file string) (any, error) {
	if reader.fails {
		return nil, errors.New("cannot read")
	}
	return map[string]any{"SourceFile": file}, nil
}

func TestRawPreviewExifTestSelectsOnStoredFilesOnly(t *testing.T) {
	tests := []struct {
		label    string
		existing []string
		want     bool
	}{
		{label: "a preview without exif", existing: []string{RawPreviewSuffix}, want: true},
		{label: "a preview with exif", existing: []string{RawPreviewSuffix, RawPreviewExifSuffix}},
		{label: "no preview", existing: nil},
		{label: "exif without a preview", existing: []string{RawPreviewExifSuffix}},
		{label: "another preview", existing: []string{"image-preview-1920.jpg"}},
	}

	for _, test := range tests {
		storage := &stubLocalStorage{existing: map[string]bool{}}
		for _, suffix := range test.existing {
			storage.existing[suffix] = true
		}
		got := RawPreviewExifTest(storage, &Entry{Filename: "a.raw"})
		if got != test.want {
			t.Errorf("%s: selected = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestRawPreviewExifTaskStoresTheTagsAndReleasesTheCopy(t *testing.T) {
	storage := &stubLocalStorage{existing: map[string]bool{RawPreviewSuffix: true}}
	entry := &Entry{Filename: "a.raw"}

	if err := RawPreviewExifTask(storage, stubExifReader{}, entry); err != nil {
		t.Fatalf("task: %v", err)
	}
	tags, stored := storage.written[RawPreviewExifSuffix].(map[string]any)
	if !stored || tags["SourceFile"] != "/local/"+RawPreviewSuffix {
		t.Errorf("written = %v", storage.written)
	}
	if !reflect.DeepEqual(storage.released, []string{RawPreviewSuffix}) {
		t.Errorf("released = %v", storage.released)
	}
}

func TestRawPreviewExifTaskReleasesTheCopyOnFailure(t *testing.T) {
	storage := &stubLocalStorage{existing: map[string]bool{RawPreviewSuffix: true}}
	entry := &Entry{Filename: "a.raw"}

	// A failed read is reported, where the oracle raises a ReferenceError.
	err := RawPreviewExifTask(storage, stubExifReader{fails: true}, entry)
	if err == nil {
		t.Fatal("a failed read was not reported")
	}
	if len(storage.written) != 0 {
		t.Errorf("written = %v, want nothing", storage.written)
	}
	if !reflect.DeepEqual(storage.released, []string{RawPreviewSuffix}) {
		t.Errorf("released = %v, want the copy released", storage.released)
	}

	// A copy that cannot be made is reported before anything is released.
	failing := &stubLocalStorage{
		existing: map[string]bool{RawPreviewSuffix: true}, failLoad: true,
	}
	if err := RawPreviewExifTask(failing, stubExifReader{}, entry); err == nil {
		t.Error("a missing local copy was not reported")
	}
	if len(failing.released) != 0 {
		t.Errorf("released = %v, want nothing", failing.released)
	}
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"

	"github.com/reveries-gallery/reveries/go/internal/extractor"
)

type geoRequest struct {
	Entries         []geoEntryRequest         `json:"entries"`
	Responses       []extractorScriptResponse `json:"responses"`
	AddressLanguage []string                  `json:"addressLanguage"`
}

type geoEntryRequest struct {
	SHA1Sum     string   `json:"sha1sum"`
	IndexName   string   `json:"indexName"`
	Filename    string   `json:"filename"`
	Files       []string `json:"files"`
	GPSPosition string   `json:"gpsPosition"`
}

func (request geoEntryRequest) entry() *extractor.Entry {
	return &extractor.Entry{
		SHA1Sum:   request.SHA1Sum,
		IndexName: request.IndexName,
		Filename:  request.Filename,
	}
}

// parseErrorPattern strips the runtime specific text of a JSON parse failure,
// which the oracle takes from its own SyntaxError. See BUGS.md RV15.
var parseErrorPattern = regexp.MustCompile(
	`(Could not parse request body of .*): (SyntaxError|Error): .*$`,
)

type exifRequest struct {
	Entries []geoEntryRequest `json:"entries"`
	Types   []string          `json:"types"`
}

func handleExif(decoder *json.Decoder) (any, error) {
	var request exifRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode exif request: %w", err)
	}

	storage := &scriptStorage{
		files:   map[string]map[string]bool{},
		preview: map[string]string{},
	}
	tested := []bool{}
	for index, entry := range request.Entries {
		files := map[string]bool{}
		for _, file := range entry.Files {
			files[file] = true
		}
		media := entry.entry()
		if index < len(request.Types) {
			media.Type = request.Types[index]
		}
		storage.files[media.String()] = files
		tested = append(tested, extractor.ExifTest(storage, media))
	}
	return map[string]any{"tested": tested, "suffix": extractor.ExifSuffix}, nil
}

type ffprobeRequest struct {
	Types    []string `json:"types"`
	Metadata []any    `json:"metadata"`
}

func handleFFProbe(decoder *json.Decoder) (any, error) {
	var request ffprobeRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode ffprobe request: %w", err)
	}

	tested := []bool{}
	upgrades := 0
	for index, mediaType := range request.Types {
		var metadata any
		if index < len(request.Metadata) {
			metadata = request.Metadata[index]
		}
		needed, logged := extractor.FFProbeTest(&extractor.Entry{Type: mediaType}, metadata)
		tested = append(tested, needed)
		if logged {
			upgrades++
		}
	}
	return map[string]any{
		"tested":   tested,
		"upgrades": upgrades,
		"suffix":   extractor.FFProbeSuffix,
		"version":  extractor.FFProbeGalleryVersion,
	}, nil
}

type nativeRequest struct {
	Commands  []string `json:"commands"`
	UseNative []string `json:"useNative"`
	Tools     []string `json:"tools"`
}

func handleNative(decoder *json.Decoder) (any, error) {
	var request nativeRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode native request: %w", err)
	}

	names := []string{}
	for _, command := range request.Commands {
		names = append(names, extractor.NativeCommand(command))
	}
	uses := []bool{}
	for _, tool := range request.Tools {
		uses = append(uses, extractor.UsesNativeCommand(request.UseNative, tool))
	}
	return map[string]any{"names": names, "uses": uses}, nil
}

type exifReadRequest struct {
	Exiftool string `json:"exiftool"`
	File     string `json:"file"`
}

func handleExifRead(decoder *json.Decoder) (any, error) {
	var request exifReadRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode exif read request: %w", err)
	}

	tags, err := extractor.ReadExifTags(request.Exiftool, request.File)
	if err != nil {
		return map[string]any{"error": err.Error()}, nil
	}
	return map[string]any{
		"features": extractor.ExifFeatures(tags),
		"error":    nil,
	}, nil
}

type ffprobeReadRequest struct {
	FFProbe string `json:"ffprobe"`
	File    string `json:"file"`
}

func handleFFProbeRead(decoder *json.Decoder) (any, error) {
	var request ffprobeReadRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode ffprobe read request: %w", err)
	}

	data, err := extractor.ReadFFProbe(request.FFProbe, request.File)
	if err != nil {
		return map[string]any{"error": err.Error()}, nil
	}
	return map[string]any{
		"data":  extractor.FFProbeFeatures(data),
		"error": nil,
	}, nil
}

type framesRequest struct {
	Entries []struct {
		SHA1Sum   string   `json:"sha1sum"`
		IndexName string   `json:"indexName"`
		Filename  string   `json:"filename"`
		Type      string   `json:"type"`
		Files     []string `json:"files"`
	} `json:"entries"`
	FrameCount int      `json:"frameCount"`
	Produced   []string `json:"produced"`
	Fail       bool     `json:"fail"`
}

// frameStorage answers from the scenario and records what is added back.
type frameStorage struct {
	files map[string]map[string]bool
	added []string
}

func (storage *frameStorage) HasFile(entry *extractor.Entry, suffix string) bool {
	return storage.files[entry.String()][suffix]
}

func (storage *frameStorage) EntryFilename(entry *extractor.Entry, suffix string) string {
	return "/storage/" + entry.SHA1Sum[:2] + "/" + entry.SHA1Sum[2:4] + "/" +
		entry.SHA1Sum[4:] + "-" + suffix
}

func (storage *frameStorage) EntryDirname(entry *extractor.Entry) string {
	return "/storage/" + entry.SHA1Sum[:2] + "/" + entry.SHA1Sum[2:4]
}

func (storage *frameStorage) EntryBasename(entry *extractor.Entry, suffix string) string {
	return entry.SHA1Sum[4:] + "-" + suffix
}

func (storage *frameStorage) AddEntryBasename(entry *extractor.Entry, filename string) {
	storage.added = append(storage.added, filename)
}

func handleFrames(decoder *json.Decoder) (any, error) {
	var request framesRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode frames request: %w", err)
	}

	storage := &frameStorage{files: map[string]map[string]bool{}}
	log := &extractorLog{}
	requests := []map[string]any{}

	for _, source := range request.Entries {
		entry := &extractor.Entry{
			SHA1Sum:   source.SHA1Sum,
			IndexName: source.IndexName,
			Filename:  source.Filename,
			Type:      source.Type,
		}
		files := map[string]bool{}
		for _, file := range source.Files {
			files[file] = true
		}
		storage.files[entry.String()] = files

		extractor.ExtractVideoFrames(storage, entry, request.FrameCount,
			func(frame extractor.FrameRequest) ([]string, error) {
				requests = append(requests, map[string]any{
					"source":          frame.Source,
					"directory":       frame.Directory,
					"filenamePattern": frame.FilenamePattern,
					"frameCount":      frame.FrameCount,
				})
				if request.Fail {
					return nil, errors.New("frame extraction failed")
				}
				return request.Produced, nil
			}, log)
	}

	added := storage.added
	if added == nil {
		added = []string{}
	}
	messages := log.messages
	if messages == nil {
		messages = []map[string]string{}
	}
	return map[string]any{
		"requests":  requests,
		"added":     added,
		"logs":      messages,
		"timemarks": extractor.FrameTimemarks(request.FrameCount),
	}, nil
}

type posterRequest struct {
	Streams           []any     `json:"streams"`
	HasStreams        bool      `json:"hasStreams"`
	ImagePreviewSizes []float64 `json:"imagePreviewSizes"`
	Type              string    `json:"type"`
	HasPoster         bool      `json:"hasPoster"`
}

func handlePoster(decoder *json.Decoder) (any, error) {
	var request posterRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode poster request: %w", err)
	}

	maximum := extractor.MaxPreviewSize(request.ImagePreviewSizes)
	size := maximum
	if request.HasStreams {
		size = extractor.MaxVideoSize(request.Streams, maximum)
	}

	files := map[string]bool{}
	if request.HasPoster {
		files[extractor.VideoPosterSuffix] = true
	}
	storage := &frameStorage{files: map[string]map[string]bool{}}
	entry := &extractor.Entry{
		SHA1Sum: "abcdef01", IndexName: "files", Filename: "clip.mp4", Type: request.Type,
	}
	storage.files[entry.String()] = files

	return map[string]any{
		"test":         extractor.VideoPosterTest(storage, entry),
		"maxSize":      wireNumber(size),
		"previewSizes": extractor.PosterPreviewSizes(request.ImagePreviewSizes, size),
	}, nil
}

type previewRequest struct {
	Filenames    []string  `json:"filenames"`
	PreviewSizes []float64 `json:"previewSizes"`
	Existing     []float64 `json:"existing"`
	ExifWidth    float64   `json:"exifWidth"`
	ExifHeight   float64   `json:"exifHeight"`
}

func handlePreview(decoder *json.Decoder) (any, error) {
	var request previewRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode preview request: %w", err)
	}

	extensions := []string{}
	supported := []bool{}
	for _, filename := range request.Filenames {
		extensions = append(extensions, extractor.FileExtension(filename))
		supported = append(supported, extractor.IsSupportedImage(filename))
	}

	present := map[float64]bool{}
	for _, size := range request.Existing {
		present[size] = true
	}
	plan := extractor.PlanImagePreviews(func(size float64) bool {
		return present[size]
	}, request.PreviewSizes)

	// Only a rendered preview is observable in the oracle, which records the
	// calls its resizer receives; a reused one produces no call.
	steps := []map[string]any{}
	for _, step := range plan.Steps {
		if step.Existing {
			continue
		}
		steps = append(steps, map[string]any{
			"size":     step.Size,
			"fromSize": step.FromSize,
			"existing": step.Existing,
		})
	}
	return map[string]any{
		"extensions": extensions,
		"supported":  supported,
		"skipped":    plan.Skipped,
		"steps":      steps,
		"created":    plan.Created,
		"maxSize": wireNumber(extractor.MaxImageSizeBy(
			request.ExifWidth, request.ExifHeight,
		)),
	}, nil
}

func handleGeo(decoder *json.Decoder) (any, error) {
	var request geoRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode geo request: %w", err)
	}

	storage := &scriptStorage{
		files:   map[string]map[string]bool{},
		preview: map[string]string{},
	}
	for _, entry := range request.Entries {
		files := map[string]bool{}
		for _, file := range entry.Files {
			files[file] = true
		}
		storage.files[entry.entry().String()] = files
	}

	var mutex sync.Mutex
	served := 0
	requests := []map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, reader *http.Request) {
			io.Copy(io.Discard, reader.Body)

			mutex.Lock()
			defer mutex.Unlock()
			requests = append(requests, map[string]any{
				"url":            reader.URL.RequestURI(),
				"acceptLanguage": reader.Header.Get("Accept-Language"),
				"userAgent":      reader.Header.Get("User-Agent"),
			})

			response := extractorScriptResponse{Status: 200, Body: "{}"}
			if served < len(request.Responses) {
				response = request.Responses[served]
			}
			served++
			writer.WriteHeader(response.Status)
			fmt.Fprint(writer, response.Body)
		},
	))
	defer server.Close()

	log := &extractorLog{}
	reverse := extractor.NewGeoReverse(storage, extractor.GeoReverseOptions{
		URL:              server.URL,
		AddressLanguages: request.AddressLanguage,
	}, nil, log)

	for _, entry := range request.Entries {
		reverse.Process(entry.entry(), entry.GPSPosition)
	}

	writes := storage.writes
	if writes == nil {
		writes = []map[string]any{}
	}
	// The listen port is dynamic, so it is normalised out of every message.
	messages := []map[string]string{}
	for _, message := range log.messages {
		messages = append(messages, map[string]string{
			"level": message["level"],
			"msg": parseErrorPattern.ReplaceAllString(
				strings.ReplaceAll(message["msg"], server.URL, "http://geo.test"),
				"$1: <parse error>",
			),
		})
	}
	return map[string]any{
		"requests": requests,
		"writes":   writes,
		"logs":     messages,
	}, nil
}

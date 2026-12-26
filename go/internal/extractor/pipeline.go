package extractor

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kronael/reveries/go/internal/atomicfile"
	"github.com/kronael/reveries/go/internal/common"
	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/storage"
)

const (
	defaultToolTimeout = 30 * time.Second
	// ExifSuffix is the storage suffix of extracted exif data.
	ExifSuffix = "exif.json"
	// RawPreviewExifSuffix is the storage suffix of exif data read from a raw preview.
	RawPreviewExifSuffix = "raw-preview-exif.json"
)

// CommandRunner executes an owned native media command and returns stdout.
type CommandRunner interface {
	Run(ctx context.Context, name string, arguments ...string) ([]byte, error)
}

// OSCommandRunner runs native media commands as context-bound child processes.
type OSCommandRunner struct{}

func (OSCommandRunner) Run(ctx context.Context, name string, arguments ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, arguments...)
	command.WaitDelay = time.Second
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return nil, fmt.Errorf("run %s: %w: %s", name, err, message)
		}
		return nil, fmt.Errorf("run %s: %w", name, err)
	}
	return output, nil
}

// PipelineOptions selects index inputs, filters, storage, native tools, and services.
type PipelineOptions struct {
	IndexFiles           []string
	Journal              string
	StorageDir           string
	ChecksumFrom         string
	Excludes             []string
	ExcludeFromFile      string
	Skip                 int
	Limit                int
	Concurrent           int
	PreviewSizes         []int
	PreviewQuality       int
	VideoPreviewSize     int
	VideoExtension       string
	VideoFrameCount      int
	VideoScale           string
	VideoFrameRate       int
	MaxVideoBitRate      int
	VideoEncoder         string
	VideoPreset          string
	VideoProfile         string
	VideoLevel           string
	AddFFmpegArgs        []string
	CustomFFmpegArgs     []string
	GeoURL               string
	GeoLanguages         []string
	GeoNames             string
	ExifTool             string
	FFProbe              string
	FFmpeg               string
	UseNative            []string
	ToolTimeout          time.Duration
	Runner               CommandRunner
	Services             *plugins.Services
	Registry             *plugins.ExtensionRegistry
	RemoteConcurrent     int
	DisabledCapabilities []string
	MissingRemote        bool
	LateRemote           bool
	Now                  func() time.Time
	remoteSlots          chan struct{}
	geo                  *geoCoordinator
	places               geoPlaces
	extractors           []plugins.Extractor
}

// Failure records one unresolved local or remote extraction stage.
type Failure struct {
	Entry      string `json:"entry"`
	Capability string `json:"capability,omitempty"`
	Stage      string `json:"stage"`
	Error      string `json:"error"`
}

// PipelineResult summarizes a completed extraction attempt.
type PipelineResult struct {
	Processed int
	Skipped   int
	Failures  []Failure
}

type extractionJob struct {
	indexName string
	base      string
	item      galleryindex.Entry
	jpeg      string
}

type extractionResult struct {
	entry    storage.Entry
	failures []Failure
}

type geoCoordinator struct {
	mutex   sync.Mutex
	last    time.Time
	limited bool
}

// RunPipeline performs deterministic phased extraction and only publishes successful caches.
func RunPipeline(ctx context.Context, options PipelineOptions) (PipelineResult, error) {
	if options.StorageDir == "" {
		return PipelineResult{}, errors.New("storage directory is required")
	}
	setPipelineDefaults(&options)
	if options.GeoURL == "" && options.GeoNames != "" && !options.MissingRemote {
		if err := ensureGeoNames(ctx, options.GeoNames); err != nil {
			return PipelineResult{}, err
		}
		places, err := readGeoNames(options.GeoNames)
		if err != nil {
			return PipelineResult{}, fmt.Errorf("read GeoNames extract %s: %w", options.GeoNames, err)
		}
		options.places = places
	}
	if options.Registry == nil {
		options.Registry = plugins.RegistryFromContext(ctx)
	}
	if options.Registry != nil {
		var err error
		options.extractors, err = options.Registry.Extractors()
		if err != nil {
			return PipelineResult{}, fmt.Errorf("resolve compiled extractors: %w", err)
		}
	}
	options.remoteSlots = make(chan struct{}, options.RemoteConcurrent)
	options.geo = &geoCoordinator{}
	excludes, err := extractionExcludes(options.Excludes, options.ExcludeFromFile)
	if err != nil {
		return PipelineResult{}, err
	}
	jobs, skipped, err := collectJobs(ctx, options, excludes)
	if err != nil {
		return PipelineResult{}, err
	}
	results := make([]extractionResult, len(jobs))
	var entryLocks sync.Map
	workers := min(max(options.Concurrent, 1), max(len(jobs), 1))
	queue := make(chan int)
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for position := range queue {
				job := jobs[position]
				lockValue, _ := entryLocks.LoadOrStore(job.item.SHA1Sum, &sync.Mutex{})
				lock := lockValue.(*sync.Mutex)
				lock.Lock()
				entry, failures := processEntry(ctx, options, job)
				lock.Unlock()
				results[position] = extractionResult{entry: entry, failures: failures}
			}
		}()
	}
	for position := range jobs {
		select {
		case queue <- position:
		case <-ctx.Done():
			close(queue)
			group.Wait()
			return PipelineResult{}, ctx.Err()
		}
	}
	close(queue)
	group.Wait()

	result := PipelineResult{Processed: len(jobs), Skipped: skipped}
	caches := map[string][]storage.Entry{}
	for _, extracted := range results {
		result.Failures = append(result.Failures, extracted.failures...)
		if len(extracted.failures) != 0 || extracted.entry.SHA1Sum == "" {
			continue
		}
		cacheFile := storage.GetEntryFilesCacheFilename(extracted.entry)
		caches[cacheFile] = append(caches[cacheFile], extracted.entry)
	}
	cacheFiles := make([]string, 0, len(caches))
	for name := range caches {
		cacheFiles = append(cacheFiles, name)
	}
	sort.Strings(cacheFiles)
	for _, cacheFile := range cacheFiles {
		if _, err := storage.UpdateEntryFilesCache(options.StorageDir, cacheFile, caches[cacheFile], storage.Clock(options.Now)); err != nil {
			return result, err
		}
	}
	if err := writeFailures(options.StorageDir, result.Failures); err != nil {
		return result, err
	}
	if len(result.Failures) != 0 {
		return result, fmt.Errorf("extraction failed for %d stages", len(result.Failures))
	}
	return result, nil
}

func setPipelineDefaults(options *PipelineOptions) {
	if options.Runner == nil {
		options.Runner = OSCommandRunner{}
	}
	if options.ExifTool == "" {
		options.ExifTool = "exiftool"
	}
	if options.FFProbe == "" {
		options.FFProbe = "ffprobe"
	}
	if options.FFmpeg == "" {
		options.FFmpeg = "ffmpeg"
	}
	if options.ToolTimeout <= 0 {
		options.ToolTimeout = defaultToolTimeout
	}
	if options.Concurrent <= 0 {
		options.Concurrent = 1
	}
	if len(options.PreviewSizes) == 0 {
		options.PreviewSizes = []int{1920, 1280, 800, 320, 128}
	}
	if options.PreviewQuality <= 0 {
		options.PreviewQuality = 80
	}
	if options.VideoPreviewSize <= 0 {
		options.VideoPreviewSize = 720
	}
	if options.VideoExtension == "" {
		options.VideoExtension = "mp4"
	}
	if options.VideoFrameCount <= 0 {
		options.VideoFrameCount = 5
	}
	if options.VideoFrameRate <= 0 {
		options.VideoFrameRate = 30
	}
	if options.MaxVideoBitRate <= 0 {
		options.MaxVideoBitRate = 4000
	}
	if options.VideoEncoder == "" {
		options.VideoEncoder = "libx264"
	}
	if options.VideoPreset == "" {
		options.VideoPreset = "slow"
	}
	if options.VideoProfile == "" {
		options.VideoProfile = "baseline"
	}
	if options.VideoLevel == "" {
		options.VideoLevel = "3.0"
	}
	if len(options.GeoLanguages) == 0 {
		options.GeoLanguages = []string{"en"}
	}
	if options.RemoteConcurrent <= 0 {
		options.RemoteConcurrent = 5
	}
}

func collectJobs(ctx context.Context, options PipelineOptions, excludes *galleryindex.IgnoreMatcher) ([]extractionJob, int, error) {
	all := []extractionJob{}
	for _, indexFile := range options.IndexFiles {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		index, exists, err := galleryindex.Read(indexFile)
		if err != nil {
			return nil, 0, err
		}
		if !exists {
			return nil, 0, fmt.Errorf("index %s does not exist", indexFile)
		}
		items := index.Data
		projected := index.Data
		if options.Journal != "" {
			journal, err := galleryindex.ReadJournal(indexFile, options.Journal)
			if err != nil {
				return nil, 0, err
			}
			if journal.IndexCreated != index.Created {
				return nil, 0, fmt.Errorf("journal is for index %s, current index was created %s", journal.IndexCreated, index.Created)
			}
			items = append(append([]galleryindex.Entry{}, journal.Data.Adds...), journal.Data.Changes...)
			sort.Slice(items, func(left, right int) bool { return items[left].Filename < items[right].Filename })
			projected = projectJournalEntries(projected, journal.Data)
			index.Base = journal.Base
		}
		indexName := strings.TrimSuffix(filepath.Base(indexFile), filepath.Ext(indexFile))
		companions := jpegCompanions(projected, index.Base)
		for _, item := range items {
			if !eligibleItem(item, options.ChecksumFrom, excludes) {
				continue
			}
			if options.MissingRemote && (len(all) == options.Skip+options.Limit || !lacksRemoteArtifact(options, item)) {
				continue
			}
			all = append(all, extractionJob{indexName: indexName, base: index.Base, item: item, jpeg: companions[sidecarStem(item.Filename)]})
		}
	}
	skipped := min(max(options.Skip, 0), len(all))
	all = all[skipped:]
	if options.Limit > 0 && len(all) > options.Limit {
		all = all[:options.Limit]
	}
	return all, skipped, nil
}

func projectJournalEntries(current []galleryindex.Entry, changes galleryindex.Changes) []galleryindex.Entry {
	byName := make(map[string]galleryindex.Entry, len(current)+len(changes.Adds))
	for _, entry := range current {
		byName[entry.Filename] = entry
	}
	for _, entry := range changes.Removes {
		delete(byName, entry.Filename)
	}
	for _, entry := range changes.Changes {
		byName[entry.Filename] = entry
	}
	for _, entry := range changes.Adds {
		byName[entry.Filename] = entry
	}
	result := make([]galleryindex.Entry, 0, len(byName))
	for _, entry := range byName {
		result = append(result, entry)
	}
	return result
}

func extractionExcludes(configured []string, filename string) (*galleryindex.IgnoreMatcher, error) {
	patterns := append([]string(nil), configured...)
	if filename != "" {
		data, err := os.ReadFile(filename)
		if err != nil {
			return nil, fmt.Errorf("read extractor excludes %s: %w", filename, err)
		}
		patterns = append(patterns, strings.Split(string(data), "\n")...)
	}
	return galleryindex.NewIgnoreMatcher(patterns)
}

func eligibleItem(item galleryindex.Entry, checksumFrom string, excludes *galleryindex.IgnoreMatcher) bool {
	if !item.IsFile || item.SHA1Sum == "" || item.Size <= 0 || mediaTypeByName(item.Filename) == "" {
		return false
	}
	if checksumFrom != "" && item.SHA1SumDate != nil && *item.SHA1SumDate < checksumFrom {
		return false
	}
	return !excludes.Excluded(filepath.ToSlash(item.Filename), false)
}

func jpegCompanions(items []galleryindex.Entry, base string) map[string]string {
	result := map[string]string{}
	for _, item := range items {
		ext := strings.ToLower(filepath.Ext(item.Filename))
		if item.IsFile && (ext == ".jpg" || ext == ".jpeg" || ext == ".jpe") {
			if source, err := sourceFilename(base, item.Filename); err == nil {
				result[sidecarStem(item.Filename)] = source
			}
		}
	}
	return result
}

func sidecarStem(filename string) string {
	ext := filepath.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	if second := filepath.Ext(stem); second != "" && mediaTypeByName(stem) != "" {
		stem = strings.TrimSuffix(stem, second)
	}
	return strings.ToLower(filepath.ToSlash(stem))
}

func processEntry(ctx context.Context, options PipelineOptions, job extractionJob) (storage.Entry, []Failure) {
	item := job.item
	entry := storage.Entry{IndexName: job.indexName, Filename: item.Filename, SHA1Sum: item.SHA1Sum, Files: []string{}, Meta: storage.NewMetadata()}
	fail := func(stage string, err error) (storage.Entry, []Failure) {
		return entry, []Failure{{Entry: job.indexName + ":" + item.Filename, Stage: stage, Error: err.Error()}}
	}
	existing, err := storage.ReadEntryFiles(entry, options.StorageDir)
	if err != nil {
		return fail("storage", err)
	}
	entry.Files, entry.Meta = existing.Files, existing.Meta
	if options.MissingRemote {
		return entry, extractRemote(ctx, options, mediaTypeByName(item.Filename), &entry)
	}
	source, err := sourceFilename(job.base, item.Filename)
	if err != nil {
		return fail("source", err)
	}
	mediaType := mediaTypeByName(item.Filename)
	if !hasSuffix(entry.Files, item.SHA1Sum, ExifSuffix) {
		output, err := runTool(ctx, options, options.ExifTool, "-json", "-struct", source)
		if err != nil {
			return fail("exif", err)
		}
		var documents []map[string]any
		if err := json.Unmarshal(output, &documents); err != nil || len(documents) == 0 {
			if err == nil {
				err = errors.New("empty result")
			}
			return fail("exif", fmt.Errorf("decode %s: %w", item.Filename, err))
		}
		normalizeExifGPS(documents[0])
		if err := writeArtifact(&entry, options.StorageDir, ExifSuffix, documents[0]); err != nil {
			return fail("exif-write", err)
		}
	}
	if failures := extractCompiledPhase(ctx, options, source, mediaType, "meta", &entry); len(failures) != 0 {
		return entry, failures
	}
	if mediaType == "meta" {
		return entry, nil
	}
	if mediaType == "video" {
		if err := extractVideo(ctx, options, source, &entry); err != nil {
			return fail("video", err)
		}
	} else {
		if err := extractImage(ctx, options, source, job.jpeg, mediaType, &entry); err != nil {
			return fail("image", err)
		}
	}
	if failures := extractCompiledPhase(ctx, options, source, mediaType, "raw", &entry); len(failures) != 0 {
		return entry, failures
	}
	if err := extractVibrant(ctx, options, &entry); err != nil {
		return fail("vibrant", err)
	}
	if err := extractGeo(ctx, options, &entry); err != nil {
		return fail("geo-reverse", err)
	}
	if failures := extractCompiledPhase(ctx, options, source, mediaType, "file", &entry); len(failures) != 0 {
		return entry, failures
	}
	failures := extractRemote(ctx, options, mediaType, &entry)
	if options.LateRemote && ctx.Err() == nil {
		return entry, nil
	}
	return entry, failures
}

func extractCompiledPhase(ctx context.Context, options PipelineOptions, source, mediaType, phase string, entry *storage.Entry) []Failure {
	if len(options.extractors) == 0 {
		return nil
	}
	var preview []byte
	if name := inferencePreview(entry.Files, options.StorageDir, inferencePreviewSize); name != "" {
		var err error
		preview, err = os.ReadFile(name)
		if err != nil {
			return []Failure{{Entry: entry.IndexName + ":" + entry.Filename,
				Stage: "compiled-preview", Error: err.Error()}}
		}
	}
	for _, extractor := range options.extractors {
		if extractor.Phase() != phase {
			continue
		}
		artifacts, err := extractor.Extract(ctx, plugins.ExtractionInput{
			EntryID: entry.SHA1Sum, Filename: entry.Filename, MediaType: mediaType,
			Source: source, Preview: preview,
		})
		if err == nil {
			for _, artifact := range artifacts {
				if artifact.EntrySuffix == "" {
					err = errors.New("compiled extractor returned an empty entry suffix")
					break
				}
				if hasSuffix(entry.Files, entry.SHA1Sum, artifact.EntrySuffix) {
					continue
				}
				if err = writeArtifact(entry, options.StorageDir, artifact.EntrySuffix, artifact.Value); err != nil {
					break
				}
			}
		}
		if err != nil {
			return []Failure{{Entry: entry.IndexName + ":" + entry.Filename, Capability: extractor.Name(), Stage: "compiled", Error: err.Error()}}
		}
	}
	return nil
}

func extractImage(ctx context.Context, options PipelineOptions, source, jpeg, mediaType string, entry *storage.Entry) error {
	previewSource := source
	previewSizes := options.PreviewSizes
	if mediaType == "rawImage" {
		if jpeg != "" && jpeg != source {
			return nil
		} else {
			if !hasSuffix(entry.Files, entry.SHA1Sum, RawPreviewSuffix) {
				var data []byte
				var err error
				if ext := strings.ToLower(filepath.Ext(source)); ext == ".heic" || ext == ".heif" {
					data, err = renderHEICJPEG(ctx, options, source, maxPreviewSize(options.PreviewSizes))
				} else {
					data, err = runTool(ctx, options, options.ExifTool, "-b", "-PreviewImage", source)
					if err == nil && len(data) == 0 {
						err = errors.New("RAW file has no embedded PreviewImage")
					}
				}
				if err != nil {
					return err
				}
				if err := writeArtifactBytes(entry, options.StorageDir, RawPreviewSuffix, data); err != nil {
					return err
				}
			}
			previewSource = storage.EntryFilename(options.StorageDir, entry.SHA1Sum, RawPreviewSuffix)
			if !hasSuffix(entry.Files, entry.SHA1Sum, RawPreviewExifSuffix) {
				output, err := runTool(ctx, options, options.ExifTool, "-json", "-struct", previewSource)
				if err != nil {
					return err
				}
				var documents []map[string]any
				if err := json.Unmarshal(output, &documents); err != nil || len(documents) == 0 {
					return fmt.Errorf("decode raw preview exif for %s", entry.Filename)
				}
				if err := writeArtifact(entry, options.StorageDir, RawPreviewExifSuffix, documents[0]); err != nil {
					return err
				}
			}
		}
	}
	var err error
	previewSizes, err = boundedPreviewSizes(entry, previewSizes, mediaType)
	if err != nil {
		return err
	}
	for _, size := range previewSizes {
		suffix := fmt.Sprintf("image-preview-%d.jpg", size)
		if hasSuffix(entry.Files, entry.SHA1Sum, suffix) {
			previewSource = storage.EntryFilename(options.StorageDir, entry.SHA1Sum, suffix)
			continue
		}
		data, err := renderJPEG(ctx, options, previewSource, size)
		if err != nil {
			return err
		}
		if err := writeArtifactBytes(entry, options.StorageDir, suffix, data); err != nil {
			return err
		}
		previewSource = storage.EntryFilename(options.StorageDir, entry.SHA1Sum, suffix)
	}
	return nil
}

func extractVideo(ctx context.Context, options PipelineOptions, source string, entry *storage.Entry) error {
	if !hasSuffix(entry.Files, entry.SHA1Sum, FFProbeSuffix) {
		output, err := runTool(ctx, options, options.FFProbe, append(ffprobeArguments, source)...)
		if err != nil {
			return err
		}
		var data map[string]any
		if err := json.Unmarshal(output, &data); err != nil {
			return fmt.Errorf("decode ffprobe for %s: %w", entry.Filename, err)
		}
		data["_gallery"] = map[string]any{"version": float64(FFProbeGalleryVersion)}
		if err := writeArtifact(entry, options.StorageDir, FFProbeSuffix, data); err != nil {
			return err
		}
	}
	previewSuffix := fmt.Sprintf("video-preview-%d.%s", options.VideoPreviewSize, options.VideoExtension)
	if !hasSuffix(entry.Files, entry.SHA1Sum, previewSuffix) {
		arguments := append([]string{"-v", "error", "-y", "-i", source}, videoFFmpegArguments(entry, options)...)
		if err := renderTranscode(ctx, options, entry, previewSuffix, options.FFmpeg, arguments...); err != nil {
			return err
		}
	}
	if !hasSuffix(entry.Files, entry.SHA1Sum, VideoPosterSuffix) {
		data, err := renderFFmpegJPEG(ctx, options, source, maxPreviewSize(options.PreviewSizes))
		if err != nil {
			return err
		}
		if err := writeArtifactBytes(entry, options.StorageDir, VideoPosterSuffix, data); err != nil {
			return err
		}
	}
	poster := storage.EntryFilename(options.StorageDir, entry.SHA1Sum, VideoPosterSuffix)
	if err := extractImage(ctx, options, poster, "", "video", entry); err != nil {
		return err
	}
	duration := videoDuration(entry)
	for frame := 1; frame <= options.VideoFrameCount; frame++ {
		suffix := fmt.Sprintf("video-frame-%03d.jpg", frame)
		if hasSuffix(entry.Files, entry.SHA1Sum, suffix) {
			continue
		}
		mark := duration * float64(frame-1) / float64(options.VideoFrameCount)
		data, err := renderFile(ctx, options, ".jpg", options.FFmpeg, "-v", "error", "-y", "-ss", strconv.FormatFloat(mark, 'f', 3, 64), "-i", storage.EntryFilename(options.StorageDir, entry.SHA1Sum, previewSuffix), "-frames:v", "1", "-q:v", "2")
		if err != nil {
			return err
		}
		if err := writeArtifactBytes(entry, options.StorageDir, suffix, data); err != nil {
			return err
		}
	}
	return nil
}

func videoFFmpegArguments(entry *storage.Entry, options PipelineOptions) []string {
	arguments := []string{"-map_metadata", "-1"}
	if len(options.CustomFFmpegArgs) != 0 {
		arguments = append(arguments, flattenFFmpegArguments(options.CustomFFmpegArgs)...)
		if videoIsPortrait(entry) {
			for position, argument := range arguments {
				arguments[position] = fixRotatedScaleArgument(argument)
			}
		}
	} else {
		scale := options.VideoScale
		if scale == "" {
			scale = fmt.Sprintf("-2:'min(%d,ih)'", options.VideoPreviewSize)
		}
		if videoIsPortrait(entry) {
			scale = swapVideoScale(scale)
		}
		arguments = append(arguments,
			"-c:v", options.VideoEncoder, "-c:a", "aac",
			"-r", strconv.Itoa(options.VideoFrameRate), "-vf", "scale="+scale+",format=yuv420p",
			"-preset", options.VideoPreset, "-tune", "film", "-profile:v", options.VideoProfile,
			"-level:v", options.VideoLevel, "-maxrate", strconv.Itoa(options.MaxVideoBitRate)+"k",
			"-bufsize", strconv.Itoa(2*options.MaxVideoBitRate)+"k", "-movflags", "+faststart", "-b:a", "128k",
		)
	}
	arguments = append(arguments, flattenFFmpegArguments(options.AddFFmpegArgs)...)
	return append(arguments, "-f", options.VideoExtension)
}

func flattenFFmpegArguments(configured []string) []string {
	result := []string{}
	for _, value := range configured {
		result = append(result, strings.Fields(value)...)
	}
	return result
}

func videoIsPortrait(entry *storage.Entry) bool {
	raw, ok := entry.Meta.Get("ffprobe")
	if !ok {
		return false
	}
	var metadata map[string]any
	if json.Unmarshal(raw, &metadata) != nil {
		return false
	}
	streams, _ := metadata["streams"].([]any)
	for _, rawStream := range streams {
		stream, _ := rawStream.(map[string]any)
		if stream["codec_type"] != "video" {
			continue
		}
		list, _ := stream["side_data_list"].([]any)
		for _, rawSideData := range list {
			sideData, _ := rawSideData.(map[string]any)
			rotation, _ := sideData["rotation"].(float64)
			if sideData["side_data_type"] == "Display Matrix" && (rotation == -90 || rotation == 90) {
				return true
			}
		}
	}
	return false
}

func swapVideoScale(scale string) string {
	parts := strings.SplitN(scale, ":", 2)
	if len(parts) != 2 {
		return swapVideoDimensions(scale)
	}
	return swapVideoDimensions(parts[1]) + ":" + swapVideoDimensions(parts[0])
}

func swapVideoDimensions(scale string) string {
	placeholder := "__gallery_dimension__"
	scale = strings.ReplaceAll(scale, "in_h", placeholder)
	scale = strings.ReplaceAll(scale, "in_w", "in_h")
	scale = strings.ReplaceAll(scale, placeholder, "in_w")
	scale = strings.ReplaceAll(scale, "ih", placeholder)
	scale = strings.ReplaceAll(scale, "iw", "ih")
	return strings.ReplaceAll(scale, placeholder, "iw")
}

func fixRotatedScaleArgument(argument string) string {
	position := strings.Index(argument, "scale=")
	if position < 0 {
		return argument
	}
	prefix := argument[:position+len("scale=")]
	value := argument[position+len("scale="):]
	end := videoFilterSeparator(value)
	if end < 0 {
		return prefix + swapVideoScale(value)
	}
	return prefix + swapVideoScale(value[:end]) + value[end:]
}

func videoFilterSeparator(value string) int {
	depth := 0
	var quote byte
	for position := 0; position < len(value); position++ {
		character := value[position]
		if quote != 0 {
			if character == quote {
				quote = 0
			}
			continue
		}
		if character == '\'' || character == '"' {
			quote = character
			continue
		}
		switch character {
		case '(':
			depth++
		case ')':
			depth = max(0, depth-1)
		case ',':
			if depth == 0 {
				return position
			}
		}
	}
	return -1
}

func videoDuration(entry *storage.Entry) float64 {
	raw, ok := entry.Meta.Get("ffprobe")
	if !ok {
		return 0
	}
	var metadata map[string]any
	if json.Unmarshal(raw, &metadata) != nil {
		return 0
	}
	streams, _ := metadata["streams"].([]any)
	for _, rawStream := range streams {
		stream, _ := rawStream.(map[string]any)
		if stream["codec_type"] != "video" {
			continue
		}
		switch value := stream["duration"].(type) {
		case string:
			duration, _ := strconv.ParseFloat(value, 64)
			return duration
		case float64:
			return value
		}
	}
	format, _ := metadata["format"].(map[string]any)
	if value, ok := format["duration"].(string); ok {
		duration, _ := strconv.ParseFloat(value, 64)
		return duration
	}
	return 0
}

func renderJPEG(ctx context.Context, options PipelineOptions, source string, size int) ([]byte, error) {
	if UsesNativeCommand(options.UseNative, "vipsthumbnail") {
		return renderVipsJPEG(ctx, options, source, size)
	}
	if UsesNativeCommand(options.UseNative, "convert") {
		return renderConvertJPEG(ctx, options, source, size)
	}
	return renderFFmpegJPEG(ctx, options, source, size)
}

func renderFFmpegJPEG(ctx context.Context, options PipelineOptions, source string, size int) ([]byte, error) {
	quality := max(2, 31-options.PreviewQuality*29/100)
	scale := fmt.Sprintf("scale='if(gte(iw,ih),min(%d,iw),-2)':'if(gte(iw,ih),-2,min(%d,ih))'", size, size)
	return renderFile(ctx, options, ".jpg", options.FFmpeg, "-v", "error", "-y", "-i", source, "-vf", scale, "-frames:v", "1", "-q:v", strconv.Itoa(quality))
}

func renderConvertJPEG(ctx context.Context, options PipelineOptions, source string, size int) ([]byte, error) {
	geometry := fmt.Sprintf("%dx%d", size, size)
	return renderFile(
		ctx, options, ".jpg", "convert", source, "-auto-orient", "-resize", geometry,
		"-strip", "-quality", strconv.Itoa(options.PreviewQuality),
	)
}

func renderVipsJPEG(ctx context.Context, options PipelineOptions, source string, size int) ([]byte, error) {
	geometry := fmt.Sprintf("%dx%d", size, size)
	jpegOptions := fmt.Sprintf(
		"Q=%d,interlace,optimize-coding,trellis-quant,overshoot-deringing,optimize-scans,quant-table=3,strip",
		options.PreviewQuality,
	)
	return renderOutputFile(ctx, options, ".jpg", "vipsthumbnail", func(filename string) []string {
		return []string{"-s", geometry, "-o", filename + "[" + jpegOptions + "]", source}
	})
}

func renderHEICJPEG(ctx context.Context, options PipelineOptions, source string, size int) ([]byte, error) {
	geometry := fmt.Sprintf("%dx%d", size, size)
	return renderFile(
		ctx, options, ".jpg", "convert", source+"[0]", "-auto-orient",
		"-resize", geometry, "-strip", "-quality", "90",
	)
}

func boundedPreviewSizes(entry *storage.Entry, sizes []int, mediaType string) ([]int, error) {
	maximum := 0
	if mediaType == "video" {
		raw, ok := entry.Meta.Get("ffprobe")
		if !ok {
			return sizes, nil
		}
		var metadata struct {
			Streams []any `json:"streams"`
		}
		if err := json.Unmarshal(raw, &metadata); err != nil {
			return nil, fmt.Errorf("decode ffprobe for %s: %w", entry.Filename, err)
		}
		maximum = int(MaxVideoSize(metadata.Streams, float64(maxPreviewSize(sizes))))
	} else {
		for _, name := range []string{"rawPreviewExif", "exif"} {
			raw, ok := entry.Meta.Get(name)
			if !ok {
				continue
			}
			var metadata struct {
				Width  float64 `json:"ImageWidth"`
				Height float64 `json:"ImageHeight"`
			}
			if err := json.Unmarshal(raw, &metadata); err != nil {
				if name == "rawPreviewExif" {
					return nil, fmt.Errorf("decode raw preview exif for %s: %w", entry.Filename, err)
				}
				return nil, fmt.Errorf("decode exif for %s: %w", entry.Filename, err)
			}
			maximum = int(MaxImageSizeBy(metadata.Width, metadata.Height))
			if maximum > 0 {
				break
			}
		}
	}
	if maximum <= 0 {
		return sizes, nil
	}
	bounded := make([]int, 0, len(sizes))
	for _, size := range sizes {
		if size <= maximum {
			bounded = append(bounded, size)
		}
	}
	return bounded, nil
}

func renderFile(ctx context.Context, options PipelineOptions, extension, command string, arguments ...string) ([]byte, error) {
	return renderOutputFile(ctx, options, extension, command, func(filename string) []string {
		return append(arguments, filename)
	})
}

func renderOutputFile(
	ctx context.Context,
	options PipelineOptions,
	extension string,
	command string,
	arguments func(string) []string,
) ([]byte, error) {
	temporary, err := os.CreateTemp("", ".gallery-media-*"+extension)
	if err != nil {
		return nil, err
	}
	filename := temporary.Name()
	if err := temporary.Close(); err != nil {
		return nil, err
	}
	defer os.Remove(filename)
	if _, err := runTool(ctx, options, command, arguments(filename)...); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s produced an empty %s artifact", command, extension)
	}
	return data, nil
}

const VibrantSuffix = "vibrant.json"

func extractVibrant(ctx context.Context, options PipelineOptions, entry *storage.Entry) error {
	if hasSuffix(entry.Files, entry.SHA1Sum, VibrantSuffix) {
		return nil
	}
	preview := firstPreview(entry, options.StorageDir)
	if preview == "" {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	value, err := extractVibrantPalette(preview)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeArtifact(entry, options.StorageDir, VibrantSuffix, value)
}

func extractGeo(ctx context.Context, options PipelineOptions, entry *storage.Entry) error {
	if options.GeoURL == "" && options.places == nil || hasSuffix(entry.Files, entry.SHA1Sum, GeoReverseSuffix) {
		return nil
	}
	raw, ok := entry.Meta.Get("exif")
	if !ok {
		return nil
	}
	var exif map[string]any
	if err := json.Unmarshal(raw, &exif); err != nil {
		return err
	}
	position, _ := exif["GPSPosition"].(string)
	parsed, ok := ParseGeoPosition(position)
	if !ok {
		return nil
	}
	if options.GeoURL == "" {
		// ParseGeoPosition validated both numbers
		latitude, _ := strconv.ParseFloat(parsed.Latitude, 64)
		longitude, _ := strconv.ParseFloat(parsed.Longitude, 64)
		place, found := options.places.best(latitude, longitude)
		if !found {
			return nil
		}
		return writeArtifact(entry, options.StorageDir, GeoReverseSuffix, geoArtifact{
			AddressType: "city",
			Address:     geoAddress{Country: place.country, State: place.state, City: place.city},
		})
	}
	coordinator := options.geo
	if coordinator == nil {
		coordinator = &geoCoordinator{}
	}
	coordinator.mutex.Lock()
	defer coordinator.mutex.Unlock()
	if coordinator.limited {
		return errors.New("geo reverse unavailable after HTTP 429")
	}
	if wait := time.Until(coordinator.last.Add(time.Second)); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	coordinator.last = time.Now()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, GeoURL(options.GeoURL, parsed), nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "home-gallery/1.0.0")
	request.Header.Set("Accept-Language", AcceptLanguage(options.GeoLanguages))
	client := &http.Client{Timeout: min(options.ToolTimeout, 4*time.Second)}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	if !IsGeoResponseSuccessful(response.StatusCode) {
		if response.StatusCode == GeoBandwidthLimit {
			coordinator.limited = true
		}
		return fmt.Errorf("geo reverse status %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return err
	}
	return writeArtifact(entry, options.StorageDir, GeoReverseSuffix, value)
}

func normalizeExifGPS(tags map[string]any) {
	for _, name := range []string{"GPSLatitude", "GPSLongitude"} {
		value, ok := tags[name].(string)
		if !ok {
			continue
		}
		if decimal, converted := ParseGPSCoordinate(value); converted {
			tags[name] = decimal
		}
	}
	position, ok := tags["GPSPosition"].(string)
	if !ok {
		return
	}
	if decimal, converted := ParseGPSPositionTag(position); converted {
		tags["GPSPosition"] = decimal
		return
	}
	tags["GPSPosition"] = strings.ReplaceAll(position, ", ", " ")
}

func extractRemote(ctx context.Context, options PipelineOptions, mediaType string, entry *storage.Entry) []Failure {
	if options.Services == nil {
		return nil
	}
	failures := []Failure{}
	for _, status := range options.Services.Status() {
		service, found := options.Services.Service(status.Name)
		if !found {
			continue
		}
		for _, capability := range service.Descriptor.Capabilities {
			if !extractsMedia(options, capability, mediaType) {
				continue
			}
			if hasSuffix(entry.Files, entry.SHA1Sum, capability.EntrySuffix) {
				if options.MissingRemote || status.Name != "inferenceVision" || capability.Name != "faces" || !retryFaceMiss(*entry, status.Version) {
					continue
				}
			}
			limit := cmp.Or(capability.PreviewSize, inferencePreviewSize)
			preview := inferencePreview(entry.Files, options.StorageDir, limit)
			if preview == "" {
				continue
			}
			data, err := os.ReadFile(preview)
			if err != nil {
				failures = append(failures, Failure{Entry: entry.IndexName + ":" + entry.Filename, Capability: status.Name + "." + capability.Name, Stage: "remote-preview", Error: err.Error()})
				continue
			}
			select {
			case options.remoteSlots <- struct{}{}:
			case <-ctx.Done():
				failures = append(failures, Failure{Entry: entry.IndexName + ":" + entry.Filename, Capability: status.Name + "." + capability.Name, Stage: "remote", Error: ctx.Err().Error()})
				continue
			}
			artifact, err := service.Extract(ctx, capability.Name, data)
			<-options.remoteSlots
			if err == nil {
				err = writeArtifact(entry, options.StorageDir, capability.EntrySuffix, artifact)
			}
			if err != nil {
				failures = append(failures, Failure{Entry: entry.IndexName + ":" + entry.Filename, Capability: status.Name + "." + capability.Name, Stage: "remote", Error: err.Error()})
			}
		}
	}
	return failures
}

func extractsMedia(options PipelineOptions, capability plugins.RemoteCapability, mediaType string) bool {
	return !capabilityDisabled(capability.Name, options.DisabledCapabilities) &&
		contains(capability.MediaTypes, mediaType) && contains(capability.Hooks, "extractor")
}

func lacksRemoteArtifact(options PipelineOptions, item galleryindex.Entry) bool {
	if options.Services == nil {
		return false
	}
	mediaType := mediaTypeByName(item.Filename)
	for _, status := range options.Services.Status() {
		service, found := options.Services.Service(status.Name)
		if !found {
			continue
		}
		for _, capability := range service.Descriptor.Capabilities {
			if !extractsMedia(options, capability, mediaType) {
				continue
			}
			filename := storage.EntryFilename(options.StorageDir, item.SHA1Sum, capability.EntrySuffix)
			if _, err := os.Stat(filename); !errors.Is(err, os.ErrNotExist) {
				continue
			}
			stored, err := storage.ReadEntryFiles(storage.Entry{SHA1Sum: item.SHA1Sum}, options.StorageDir)
			return err == nil && inferencePreview(stored.Files, options.StorageDir, inferencePreviewSize) != ""
		}
	}
	return false
}

func retryFaceMiss(entry storage.Entry, serviceVersion string) bool {
	version := common.NewSemVer(serviceVersion)
	if version.Major < 1 || version.Major == 1 && version.Minor < 1 {
		return false
	}
	data, found := entry.Meta.Get("faces")
	if !found {
		return false
	}
	var artifact struct {
		RuntimeVersion string            `json:"runtimeVersion"`
		Data           []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &artifact) != nil || artifact.Data == nil {
		return false
	}
	return len(artifact.Data) == 0 && !strings.HasPrefix(artifact.RuntimeVersion, "detector/")
}

func capabilityDisabled(name string, disabled []string) bool {
	aliases := map[string]string{"similarDetection": "semanticEmbeddings", "objectDetection": "objects", "faceDetection": "faces", "textRecognition": "text"}
	for _, value := range disabled {
		if value == name || aliases[value] == name {
			return true
		}
	}
	return false
}

func firstPreview(entry *storage.Entry, storageDir string) string {
	for position := len(entry.Files) - 1; position >= 0; position-- {
		name := entry.Files[position]
		base := filepath.Base(name)
		if strings.Contains(base, "image-preview-") || strings.HasSuffix(base, "video-poster.jpg") || strings.HasSuffix(base, "raw-preview.jpg") {
			return filepath.Join(storageDir, filepath.FromSlash(name))
		}
	}
	return ""
}

const inferencePreviewSize = 800

var imagePreviewName = regexp.MustCompile(`image-preview-(\d+)\.jpg$`)

func inferencePreview(files []string, storageDir string, limit int) string {
	name, size := "", 0
	larger, largerSize := "", 0
	for _, file := range files {
		base := filepath.Base(file)
		if match := imagePreviewName.FindStringSubmatch(base); match != nil {
			width, _ := strconv.Atoi(match[1])
			if width <= limit && width > size {
				name, size = file, width
			}
			if width > limit && (largerSize == 0 || width < largerSize) {
				larger, largerSize = file, width
			}
		} else if size == 0 && (strings.HasSuffix(base, "video-poster.jpg") || strings.HasSuffix(base, "raw-preview.jpg")) {
			name = file
		}
	}
	if name == "" {
		name = larger
	}
	if name == "" {
		return ""
	}
	return filepath.Join(storageDir, filepath.FromSlash(name))
}

func runTool(ctx context.Context, options PipelineOptions, name string, arguments ...string) ([]byte, error) {
	if options.ToolTimeout <= 0 {
		return options.Runner.Run(ctx, name, arguments...)
	}
	toolContext, cancel := context.WithTimeout(ctx, options.ToolTimeout)
	defer cancel()
	output, err := options.Runner.Run(toolContext, name, arguments...)
	if err != nil && errors.Is(toolContext.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%s exceeded %s: %w", name, options.ToolTimeout, toolContext.Err())
	}
	return output, err
}

func renderTranscode(ctx context.Context, options PipelineOptions, entry *storage.Entry, suffix, command string, arguments ...string) error {
	options.ToolTimeout = 0
	filename := storage.EntryFilename(options.StorageDir, entry.SHA1Sum, suffix)
	if err := os.MkdirAll(filepath.Dir(filename), 0o777); err != nil {
		return err
	}
	temporary, err := atomicfile.Create(filename, ".gallery-write-")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Close(); err != nil {
		return err
	}
	if _, err := runTool(ctx, options, command, append(arguments, name)...); err != nil {
		return err
	}
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return fmt.Errorf("%s produced an empty %s artifact", command, suffix)
	}
	if err := os.Rename(name, filename); err != nil {
		return err
	}
	entry.Files = append(entry.Files, storage.EntryStorageName(entry.SHA1Sum, suffix))
	return nil
}

// StripVideoMetadata rewrites a video preview without its title, location and
// other tags. The streams stay as they are.
func StripVideoMetadata(ctx context.Context, filename string) error {
	temporary, err := atomicfile.Create(filename, ".gallery-write-")
	if err != nil {
		return err
	}
	name := temporary.Name()
	// gone after the rename
	defer os.Remove(name) //nolint:errcheck
	if err := temporary.Close(); err != nil {
		return err
	}
	output, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-y", "-i", filename,
		"-map", "0:v", "-map", "0:a?", "-map_metadata", "-1", "-map_chapters", "-1", "-c", "copy", "-movflags", "+faststart",
		"-f", strings.TrimPrefix(filepath.Ext(filename), "."), name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("strip %s: %w: %s", filepath.Base(filename), err, output)
	}
	return os.Rename(name, filename)
}

func maxPreviewSize(sizes []int) int {
	result := 1
	for _, size := range sizes {
		result = max(result, size)
	}
	return result
}

func writeArtifact(entry *storage.Entry, storageDir, suffix string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeArtifactBytes(entry, storageDir, suffix, data)
}

func writeArtifactBytes(entry *storage.Entry, storageDir, suffix string, data []byte) error {
	filename := storage.EntryStorageName(entry.SHA1Sum, suffix)
	return storage.WriteStorageFile(entry, storageDir, filename, data)
}

func sourceFilename(base, relative string) (string, error) {
	root, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	filename := filepath.Join(root, filepath.FromSlash(relative))
	within, err := filepath.Rel(root, filename)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("source path %q escapes %s", relative, root)
	}
	return filename, nil
}

func mediaTypeByName(filename string) string {
	typeName := common.GetFileTypeByExtension(filename)
	switch typeName {
	case common.FileTypeImage, common.FileTypeRawImage, common.FileTypeVideo, common.FileTypeMeta:
		return string(typeName)
	default:
		return ""
	}
}

func hasSuffix(files []string, sha1sum, suffix string) bool {
	return contains(files, storage.EntryStorageName(sha1sum, suffix))
}

func contains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func writeFailures(storageDir string, failures []Failure) error {
	sort.Slice(failures, func(one, other int) bool {
		left := failures[one].Entry + "\x00" + failures[one].Capability + "\x00" + failures[one].Stage
		right := failures[other].Entry + "\x00" + failures[other].Capability + "\x00" + failures[other].Stage
		return left < right
	})
	var output bytes.Buffer
	for _, failure := range failures {
		data, err := json.Marshal(failure)
		if err != nil {
			return err
		}
		output.Write(data)
		output.WriteByte('\n')
	}
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return err
	}
	temporary, err := atomicfile.Create(
		filepath.Join(storageDir, "extraction-failures.ndjson"), ".failures-",
	)
	if err != nil {
		return err
	}
	name := temporary.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if _, err := temporary.Write(output.Bytes()); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := errors.Join(temporary.Sync(), temporary.Close()); err != nil {
		return err
	}
	if err := os.Rename(name, filepath.Join(storageDir, "extraction-failures.ndjson")); err != nil {
		return err
	}
	ok = true
	return nil
}

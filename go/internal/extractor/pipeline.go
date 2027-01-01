package extractor

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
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
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("run %s: %w", name, err)
	}
	// Short of memory, the kernel stops the process with the highest score first.
	// Another system than Linux has no such file.
	_ = os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", command.Process.Pid), []byte("1000"), 0)
	if err := command.Wait(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return nil, fmt.Errorf("run %s: %w: %s", name, err, message)
		}
		return nil, fmt.Errorf("run %s: %w", name, err)
	}
	return stdout.Bytes(), nil
}

const (
	previewQuality   = 80
	videoFrameCount  = 5
	videoPreviewSize = 720
	remoteConcurrent = 5
)

var previewSizes = []int{1920, 1280, 800, 320, 128}

// PipelineOptions selects index inputs, filters, storage, native tools, and services.
type PipelineOptions struct {
	IndexFiles           []string
	Journal              string
	StorageDir           string
	Skip                 int
	Limit                int
	Concurrent           int
	GeoNames             string
	ExifTool             string
	FFProbe              string
	FFmpeg               string
	ToolTimeout          time.Duration
	Runner               CommandRunner
	Services             *plugins.Services
	DisabledCapabilities []string
	MissingRemote        bool
	LateRemote           bool
	Now                  func() time.Time
	remoteSlots          chan struct{}
	places               geoPlaces
}

// Failure records one unresolved local or remote extraction stage.
type Failure struct {
	Entry      string `json:"entry"`
	Capability string `json:"capability,omitempty"`
	Stage      string `json:"stage"`
	Error      string `json:"error"`
	// Damaged marks a file the tools reject: trying again cannot help.
	Damaged bool `json:"-"`
}

var (
	// ErrDamaged is RunPipeline's error when every failure is a damaged file's.
	ErrDamaged  = errors.New("damaged files")
	errUnusable = errors.New("unusable file")
)

func isDamaged(err error) bool {
	if strings.Contains(strings.ToLower(err.Error()), syscall.ENOSPC.Error()) {
		return false
	}
	var exit *exec.ExitError
	return errors.Is(err, errUnusable) || errors.As(err, &exit)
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

// RunPipeline performs deterministic phased extraction and only publishes successful caches.
func RunPipeline(ctx context.Context, options PipelineOptions) (PipelineResult, error) {
	if options.StorageDir == "" {
		return PipelineResult{}, errors.New("storage directory is required")
	}
	setPipelineDefaults(&options)
	options.remoteSlots = make(chan struct{}, remoteConcurrent)
	jobs, skipped, err := collectJobs(ctx, options)
	if err != nil {
		return PipelineResult{}, err
	}
	if len(jobs) > 0 && options.GeoNames != "" && !options.MissingRemote {
		if err := ensureGeoNames(ctx, options.GeoNames); err != nil {
			return PipelineResult{}, err
		}
		places, err := readGeoNames(options.GeoNames)
		if err != nil {
			return PipelineResult{}, fmt.Errorf("read GeoNames extract %s: %w", options.GeoNames, err)
		}
		options.places = places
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
	// The last photos were cut off, their failures are not their own.
	if err := ctx.Err(); err != nil {
		return PipelineResult{}, err
	}

	result := PipelineResult{Processed: len(jobs), Skipped: skipped}
	for _, extracted := range results {
		result.Failures = append(result.Failures, extracted.failures...)
	}
	if len(jobs) > 0 {
		if err := writeFailures(options.StorageDir, result.Failures); err != nil {
			return result, err
		}
	}
	if len(result.Failures) == 0 {
		return result, nil
	}
	err = fmt.Errorf("extraction failed for %d stages", len(result.Failures))
	if !slices.ContainsFunc(result.Failures, func(failure Failure) bool { return !failure.Damaged }) {
		err = fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return result, err
}

// A tool that the kernel stopped for memory runs again once the people who
// needed the memory are done.
const extractTries = 3

var (
	extractPause = time.Minute
	memoryLimit  = debug.SetMemoryLimit(-1) // GOMEMLIMIT
	memoryLent   sync.Mutex
)

// extractInMemory runs extract, which may be repeated, until no tool in it was
// stopped. The artifacts of an earlier try stay.
func extractInMemory(ctx context.Context, extract func() error) error {
	for try := 1; ; try++ {
		err := lendMemory(extract)
		var exit *exec.ExitError
		isStopped := errors.As(err, &exit) && exit.ExitCode() < 0
		if !isStopped || try == extractTries {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(extractPause):
		}
	}
}

// lendMemory halves the memory limit of the gallery while extract runs: its
// tools run in the same container. Under a limit, one file is converted at a time.
func lendMemory(extract func() error) error {
	if memoryLimit == math.MaxInt64 {
		return extract()
	}
	memoryLent.Lock()
	defer memoryLent.Unlock()
	debug.SetMemoryLimit(memoryLimit / 2)
	defer debug.SetMemoryLimit(memoryLimit)
	debug.FreeOSMemory()
	return extract()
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
}

func collectJobs(ctx context.Context, options PipelineOptions) ([]extractionJob, int, error) {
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
			if !eligibleItem(item) {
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

func eligibleItem(item galleryindex.Entry) bool {
	return item.IsFile && item.SHA1Sum != "" && item.Size > 0 && mediaTypeByName(item.Filename) != ""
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
		return entry, []Failure{{Entry: job.indexName + ":" + item.Filename, Stage: stage, Error: err.Error(), Damaged: isDamaged(err)}}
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
	if mediaType == "meta" {
		return entry, nil
	}
	stage, extract := "image", func() error {
		return extractImage(ctx, options, source, job.jpeg, mediaType, &entry)
	}
	if mediaType == "video" {
		stage, extract = "video", func() error { return extractVideo(ctx, options, source, &entry) }
	}
	if err := extractInMemory(ctx, extract); err != nil {
		return fail(stage, err)
	}
	if err := extractVibrant(ctx, options, &entry); err != nil {
		return fail("vibrant", err)
	}
	if err := extractGeo(ctx, options, &entry); err != nil {
		return fail("geo-reverse", err)
	}
	failures := extractRemote(ctx, options, mediaType, &entry)
	if options.LateRemote && ctx.Err() == nil {
		return entry, nil
	}
	return entry, failures
}

func extractImage(ctx context.Context, options PipelineOptions, source, jpeg, mediaType string, entry *storage.Entry) error {
	previewSource := source
	if mediaType == "rawImage" {
		if jpeg != "" && jpeg != source {
			return nil
		} else {
			if !hasSuffix(entry.Files, entry.SHA1Sum, RawPreviewSuffix) {
				var data []byte
				var err error
				if ext := strings.ToLower(filepath.Ext(source)); ext == ".heic" || ext == ".heif" {
					data, err = renderHEICJPEG(ctx, options, source, previewSizes[0])
				} else {
					data, err = runTool(ctx, options, options.ExifTool, "-b", "-PreviewImage", source)
					if err == nil && len(data) == 0 {
						err = fmt.Errorf("%w: RAW file has no embedded PreviewImage", errUnusable)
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
	sizes, err := boundedPreviewSizes(entry, mediaType)
	if err != nil {
		return err
	}
	for _, size := range sizes {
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
	previewSuffix := fmt.Sprintf("video-preview-%d.mp4", videoPreviewSize)
	if !hasSuffix(entry.Files, entry.SHA1Sum, previewSuffix) {
		arguments := append([]string{"-v", "error", "-y", "-filter_threads", "1", "-threads", "1", "-i", source}, videoFFmpegArguments(entry, options)...)
		if err := renderTranscode(ctx, options, entry, previewSuffix, options.FFmpeg, arguments...); err != nil {
			return err
		}
	}
	if !hasSuffix(entry.Files, entry.SHA1Sum, VideoPosterSuffix) {
		data, err := renderJPEG(ctx, options, source, previewSizes[0])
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
	for frame := 1; frame <= videoFrameCount; frame++ {
		suffix := fmt.Sprintf("video-frame-%03d.jpg", frame)
		if hasSuffix(entry.Files, entry.SHA1Sum, suffix) {
			continue
		}
		mark := duration * float64(frame-1) / float64(videoFrameCount)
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
	scale := fmt.Sprintf("-2:'min(%d,ih)'", videoPreviewSize)
	if videoIsPortrait(entry) {
		scale = fmt.Sprintf("'min(%d,iw)':-2", videoPreviewSize)
	}
	return []string{
		"-map_metadata", "-1",
		"-c:v", "libx264", "-c:a", "aac",
		"-r", "30", "-vf", "scale=" + scale + ",format=yuv420p",
		"-preset", "slow", "-rc-lookahead", "10", "-threads", "2", "-tune", "film", "-profile:v", "baseline",
		"-level:v", "3.0", "-maxrate", "4000k",
		"-bufsize", "8000k", "-movflags", "+faststart", "-b:a", "128k",
		"-f", "mp4",
	}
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
	quality := max(2, 31-previewQuality*29/100)
	scale := fmt.Sprintf("scale='if(gte(iw,ih),min(%d,iw),-2)':'if(gte(iw,ih),-2,min(%d,ih))'", size, size)
	return renderFile(ctx, options, ".jpg", options.FFmpeg, "-v", "error", "-y", "-filter_threads", "1", "-threads", "1", "-i", source, "-vf", scale, "-frames:v", "1", "-q:v", strconv.Itoa(quality))
}

func renderHEICJPEG(ctx context.Context, options PipelineOptions, source string, size int) ([]byte, error) {
	// 48 megapixels do not fit in the limit below, and the disk is slow.
	options.ToolTimeout = max(options.ToolTimeout, 5*time.Minute)
	geometry := fmt.Sprintf("%dx%d", size, size)
	return renderFile(
		ctx, options, ".jpg", "convert", "-limit", "memory", "192MiB", "-limit", "map", "0", source+"[0]", "-auto-orient",
		"-resize", geometry, "-strip", "-quality", "90",
	)
}

func boundedPreviewSizes(entry *storage.Entry, mediaType string) ([]int, error) {
	maximum := 0
	if mediaType == "video" {
		raw, ok := entry.Meta.Get("ffprobe")
		if !ok {
			return previewSizes, nil
		}
		var metadata struct {
			Streams []any `json:"streams"`
		}
		if err := json.Unmarshal(raw, &metadata); err != nil {
			return nil, fmt.Errorf("decode ffprobe for %s: %w", entry.Filename, err)
		}
		maximum = int(MaxVideoSize(metadata.Streams, float64(previewSizes[0])))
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
		return previewSizes, nil
	}
	bounded := make([]int, 0, len(previewSizes))
	for _, size := range previewSizes {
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
		return nil, fmt.Errorf("%w: %s produced an empty %s artifact", errUnusable, command, extension)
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

func extractGeo(_ context.Context, options PipelineOptions, entry *storage.Entry) error {
	if options.places == nil || hasSuffix(entry.Files, entry.SHA1Sum, GeoReverseSuffix) {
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
				data, _ := entry.Meta.Get("faces")
				if !isFaces(status, capability) || !isOldFaces(data, status.Version) {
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
				if isFaces(status, capability) {
					markAsked(artifact, status.Version)
				}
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
		slices.Contains(capability.MediaTypes, mediaType) && slices.Contains(capability.Hooks, "extractor")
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
			if isFaces(status, capability) {
				data, err := os.ReadFile(filename)
				if !errors.Is(err, os.ErrNotExist) && !isOldFaces(data, status.Version) {
					continue
				}
			} else if _, err := os.Stat(filename); !errors.Is(err, os.ErrNotExist) {
				continue
			}
			stored, err := storage.ReadEntryFiles(storage.Entry{SHA1Sum: item.SHA1Sum}, options.StorageDir)
			return err == nil && inferencePreview(stored.Files, options.StorageDir, inferencePreviewSize) != ""
		}
	}
	return false
}

func isFaces(status plugins.ServiceStatus, capability plugins.RemoteCapability) bool {
	return status.Name == "inferenceVision" && capability.Name == "faces"
}

// markAsked notes on a fresh result that still reads as old which version of
// the service gave it: that version has nothing better.
func markAsked(artifact any, serviceVersion string) {
	// A result decoded from JSON always encodes.
	data, _ := json.Marshal(artifact)
	if result, ok := artifact.(map[string]any); ok && isOldFaces(data, serviceVersion) {
		result["askedVersion"] = serviceVersion
	}
}

// isOldFaces reports a stored result that the faces service now does better.
// Results without a runtime version come from another detector and stay.
func isOldFaces(data []byte, serviceVersion string) bool {
	var major, minor int
	// A version that does not read keeps zeros, and the results stay.
	_, _ = fmt.Sscanf(serviceVersion, "%d.%d", &major, &minor)
	if major < 1 || major == 1 && minor < 3 {
		return false
	}
	var artifact struct {
		RuntimeVersion string            `json:"runtimeVersion"`
		Data           []json.RawMessage `json:"data"`
		AskedVersion   string            `json:"askedVersion"`
	}
	if json.Unmarshal(data, &artifact) != nil || artifact.Data == nil || artifact.RuntimeVersion == "" ||
		artifact.AskedVersion == serviceVersion {
		return false
	}
	if strings.HasPrefix(artifact.RuntimeVersion, "detector/2:") {
		return true
	}
	return len(artifact.Data) == 0 && !strings.HasPrefix(artifact.RuntimeVersion, "detector/")
}

func capabilityDisabled(name string, disabled []string) bool {
	for _, value := range disabled {
		if value == name || (value == "textRecognition" && name == "text") {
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
		return fmt.Errorf("%w: %s produced an empty %s artifact", errUnusable, command, suffix)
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
	if _, err := (OSCommandRunner{}).Run(ctx, "ffmpeg", "-v", "error", "-y", "-i", filename,
		"-map", "0:v", "-map", "0:a?", "-map_metadata", "-1", "-map_chapters", "-1", "-c", "copy", "-movflags", "+faststart",
		"-f", strings.TrimPrefix(filepath.Ext(filename), "."), name); err != nil {
		return fmt.Errorf("strip %s: %w", filepath.Base(filename), err)
	}
	return os.Rename(name, filename)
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
	return slices.Contains(files, storage.EntryStorageName(sha1sum, suffix))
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

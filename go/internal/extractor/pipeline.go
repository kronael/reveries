package extractor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

// CommandRunner executes an owned native media command and returns stdout.
type CommandRunner interface {
	Run(ctx context.Context, name string, arguments ...string) ([]byte, error)
}

// OSCommandRunner runs native media commands as context-bound child processes.
type OSCommandRunner struct{}

func (OSCommandRunner) Run(ctx context.Context, name string, arguments ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, arguments...)
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("run %s: %w", name, err)
	}
	return output, nil
}

// PipelineOptions selects index inputs, storage, tools, and remote services.
type PipelineOptions struct {
	IndexFiles []string
	Journal    string
	StorageDir string
	Skip       int
	Limit      int
	ExifTool   string
	FFProbe    string
	FFmpeg     string
	Runner     CommandRunner
	Services   *plugins.Services
	Now        func() time.Time
}

// Failure records one unresolved local or remote extraction stage.
type Failure struct {
	Entry      string `json:"entry"`
	Capability string `json:"capability"`
	Stage      string `json:"stage"`
	Error      string `json:"error"`
}

// PipelineResult summarizes a completed extraction attempt.
type PipelineResult struct {
	Processed int
	Skipped   int
	Failures  []Failure
}

// RunPipeline extracts indexed files and publishes caches only after artifacts.
func RunPipeline(ctx context.Context, options PipelineOptions) (PipelineResult, error) {
	if options.StorageDir == "" {
		return PipelineResult{}, errors.New("storage directory is required")
	}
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
	result := PipelineResult{}
	caches := map[string][]storage.Entry{}
	position := 0
	for _, indexFile := range options.IndexFiles {
		index, exists, err := galleryindex.Read(indexFile)
		if err != nil {
			return result, err
		}
		if !exists {
			return result, fmt.Errorf("index %s does not exist", indexFile)
		}
		items := index.Data
		if options.Journal != "" {
			journal, err := galleryindex.ReadJournal(indexFile, options.Journal)
			if err != nil {
				return result, err
			}
			if journal.IndexCreated != index.Created {
				return result, fmt.Errorf("journal is for index %s, current index was created %s", journal.IndexCreated, index.Created)
			}
			items = append(append([]galleryindex.Entry{}, journal.Data.Adds...), journal.Data.Changes...)
			sort.Slice(items, func(left, right int) bool { return items[left].Filename < items[right].Filename })
			index.Base = journal.Base
		}
		indexName := strings.TrimSuffix(filepath.Base(indexFile), filepath.Ext(indexFile))
		for _, item := range items {
			if !item.IsFile || item.SHA1Sum == "" {
				continue
			}
			if position < options.Skip {
				position++
				result.Skipped++
				continue
			}
			if options.Limit > 0 && result.Processed >= options.Limit {
				break
			}
			entry, failures, err := processEntry(ctx, options, indexName, index.Base, item)
			if err != nil {
				failures = append(failures, Failure{
					Entry: indexName + ":" + item.Filename, Stage: "local", Error: err.Error(),
				})
			}
			result.Failures = append(result.Failures, failures...)
			result.Processed++
			cacheFile := storage.GetEntryFilesCacheFilename(entry)
			caches[cacheFile] = append(caches[cacheFile], entry)
		}
	}
	for cacheFile, entries := range caches {
		if _, err := storage.UpdateEntryFilesCache(options.StorageDir, cacheFile, entries, storage.Clock(options.Now)); err != nil {
			return result, err
		}
	}
	if err := writeFailures(options.StorageDir, result.Failures); err != nil {
		return result, err
	}
	if len(result.Failures) > 0 {
		return result, fmt.Errorf("extraction failed for %d stages", len(result.Failures))
	}
	return result, nil
}

func processEntry(
	ctx context.Context,
	options PipelineOptions,
	indexName string,
	base string,
	item galleryindex.Entry,
) (storage.Entry, []Failure, error) {
	entry := storage.Entry{
		IndexName: indexName, Filename: item.Filename, SHA1Sum: item.SHA1Sum,
		Files: []string{}, Meta: storage.NewMetadata(),
	}
	existing, err := storage.ReadEntryFiles(entry, options.StorageDir)
	if err != nil {
		return entry, nil, err
	}
	entry.Files = existing.Files
	entry.Meta = existing.Meta
	source, err := sourceFilename(base, item.Filename)
	if err != nil {
		return entry, nil, err
	}
	mediaType := mediaTypeByName(item.Filename)
	if mediaType == "" {
		return entry, nil, nil
	}
	if !hasSuffix(entry.Files, item.SHA1Sum, ExifSuffix) {
		output, err := options.Runner.Run(ctx, options.ExifTool, "-json", "-struct", source)
		if err != nil {
			return entry, nil, err
		}
		var documents []map[string]any
		if err := json.Unmarshal(output, &documents); err != nil {
			return entry, nil, fmt.Errorf("decode exif for %s: %w", item.Filename, err)
		}
		if len(documents) == 0 {
			return entry, nil, fmt.Errorf("decode exif for %s: empty result", item.Filename)
		}
		if err := writeArtifact(&entry, options.StorageDir, ExifSuffix, documents[0]); err != nil {
			return entry, nil, err
		}
	}
	if mediaType == "video" && !hasSuffix(entry.Files, item.SHA1Sum, FFProbeSuffix) {
		output, err := options.Runner.Run(ctx, options.FFProbe, append(ffprobeArguments, source)...)
		if err != nil {
			return entry, nil, err
		}
		var data map[string]any
		if err := json.Unmarshal(output, &data); err != nil {
			return entry, nil, fmt.Errorf("decode ffprobe for %s: %w", item.Filename, err)
		}
		data["_gallery"] = map[string]any{"version": float64(FFProbeGalleryVersion)}
		if err := writeArtifact(&entry, options.StorageDir, FFProbeSuffix, data); err != nil {
			return entry, nil, err
		}
	}
	previewSuffix := "preview-800.jpg"
	if mediaType == "video" {
		previewSuffix = VideoPosterSuffix
	}
	if !hasSuffix(entry.Files, item.SHA1Sum, previewSuffix) {
		temporary, err := os.CreateTemp("", ".gallery-preview-*.jpg")
		if err != nil {
			return entry, nil, err
		}
		previewFile := temporary.Name()
		if err := temporary.Close(); err != nil {
			return entry, nil, err
		}
		defer func() {
			// Best-effort cleanup; command/read errors remain primary.
			_ = os.Remove(previewFile)
		}()
		arguments := []string{"-v", "error", "-y", "-i", source, "-vf", "scale='min(800,iw)':-2", "-frames:v", "1", previewFile}
		if _, err := options.Runner.Run(ctx, options.FFmpeg, arguments...); err != nil {
			return entry, nil, err
		}
		data, err := os.ReadFile(previewFile)
		if err != nil {
			return entry, nil, err
		}
		if err := writeArtifactBytes(&entry, options.StorageDir, previewSuffix, data); err != nil {
			return entry, nil, err
		}
	}
	failures := []Failure{}
	if options.Services != nil {
		preview, err := os.ReadFile(storage.EntryFilename(options.StorageDir, item.SHA1Sum, previewSuffix))
		if err != nil {
			return entry, nil, err
		}
		for _, status := range options.Services.Status() {
			service, found := options.Services.Service(status.Name)
			if !found {
				continue
			}
			for _, capability := range service.Descriptor.Capabilities {
				if !contains(capability.MediaTypes, mediaType) || !contains(capability.Hooks, "extractor") ||
					hasSuffix(entry.Files, item.SHA1Sum, capability.EntrySuffix) {
					continue
				}
				artifact, err := service.Extract(ctx, capability.Name, preview)
				if err != nil {
					failures = append(failures, Failure{
						Entry: indexName + ":" + item.Filename, Capability: status.Name + "." + capability.Name,
						Stage: "extract", Error: err.Error(),
					})
					continue
				}
				if err := writeArtifact(&entry, options.StorageDir, capability.EntrySuffix, artifact); err != nil {
					failures = append(failures, Failure{
						Entry: indexName + ":" + item.Filename, Capability: status.Name + "." + capability.Name,
						Stage: "write", Error: err.Error(),
					})
				}
			}
		}
	}
	return entry, failures, nil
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
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	switch extension {
	case "jpg", "jpeg", "png", "gif", "webp", "tif", "tiff", "heic", "heif", "avif":
		return "image"
	case "dng", "cr2", "cr3", "nef", "arw", "orf", "rw2", "raf":
		return "rawImage"
	case "mp4", "mov", "m4v", "avi", "mkv", "webm":
		return "video"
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
		return failures[one].Entry+failures[one].Capability < failures[other].Entry+failures[other].Capability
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
	filename := filepath.Join(storageDir, "extraction-failures.ndjson")
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(storageDir, ".failures-*")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	succeeded := false
	defer func() {
		if !succeeded {
			// Best-effort cleanup; the primary publication error is returned.
			_ = os.Remove(temporaryName)
		}
	}()
	if _, err := temporary.Write(output.Bytes()); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Sync(); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryName, filename); err != nil {
		return err
	}
	succeeded = true
	return nil
}

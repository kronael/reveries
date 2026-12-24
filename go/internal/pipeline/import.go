// Package pipeline coordinates durable index, extraction, and database stages.
package pipeline

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/database"
	"github.com/kronael/reveries/go/internal/extractor"
	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/plugins"
)

const missingBatch = 100

// Source is one source directory and its durable index.
type Source struct {
	Directory        string
	IndexFile        string
	Excludes         []string
	ExcludeFromFile  string
	ExcludeIfPresent string
	MaxFileSize      string
	Matcher          string
	Offline          bool
}

// ImportOptions configures an import.
type ImportOptions struct {
	Sources                 []Source
	StorageDir              string
	DatabaseFile            string
	Journal                 string
	Services                *plugins.Services
	Runner                  extractor.CommandRunner
	Extractor               extractor.PipelineOptions
	DatabaseExcludes        []string
	DatabaseExcludeFromFile string
	DatabaseSupportedTypes  []string
	Now                     func() time.Time
	Logf                    func(string, ...any)
}

// ImportResult summarizes an import across all completed batches.
type ImportResult struct {
	Indexed   int
	Extracted int
	Entries   int
	Changed   bool
}

type importBatchResult struct {
	ImportResult
	hasMore bool
}

// WatchOptions controls polling, debounce, maximum delay, and startup import.
type WatchOptions struct {
	PollInterval  time.Duration
	Delay         time.Duration
	MaxDelay      time.Duration
	ImportOnStart bool
	// Again asks for an import although no source changed.
	Again <-chan struct{}
}

// Import publishes the database and commits online index journals after each
// batch. With no new files left, it adds the artifacts that known entries lack,
// a batch at a time; a failure there is logged and does not fail the import.
// Sources must not share an index file. If a batch fails, Import removes
// its auto-named journals and keeps caller-named journals for recovery.
func Import(ctx context.Context, options ImportOptions) (ImportResult, error) {
	if len(options.Sources) == 0 {
		return ImportResult{}, errors.New("import requires at least one source")
	}
	indexFiles := []string{}
	for _, source := range options.Sources {
		if slices.Contains(indexFiles, source.IndexFile) {
			return ImportResult{}, fmt.Errorf("sources share index file %s", source.IndexFile)
		}
		indexFiles = append(indexFiles, source.IndexFile)
	}
	var result ImportResult
	failed := 0
	for {
		batch, err := importBatch(ctx, options)
		if err != nil {
			return batch.ImportResult, err
		}
		result.Indexed += batch.Indexed
		result.Extracted += batch.Extracted
		result.Entries = batch.Entries
		result.Changed = result.Changed || batch.Changed
		if batch.hasMore {
			continue
		}
		missing, err := extractMissing(ctx, options, indexFiles, failed)
		if err != nil {
			return result, err
		}
		failures := countFailedEntries(missing.Failures)
		if missing.Processed == failures {
			return result, nil
		}
		result.Extracted += missing.Processed - failures
		failed += failures
	}
}

func extractMissing(
	ctx context.Context, options ImportOptions, indexFiles []string, skip int,
) (extractor.PipelineResult, error) {
	extractOptions := options.Extractor
	extractOptions.IndexFiles = indexFiles
	extractOptions.StorageDir = options.StorageDir
	extractOptions.Services = options.Services
	extractOptions.Now = options.Now
	extractOptions.MissingRemote = true
	extractOptions.Skip = skip
	extractOptions.Limit = missingBatch
	result, err := extractor.RunPipeline(ctx, extractOptions)
	if err != nil && len(result.Failures) > 0 {
		if options.Logf != nil {
			options.Logf("Add missing fields to %d existing photos: %s", countFailedEntries(result.Failures), err)
		}
		return result, nil
	}
	return result, err
}

func countFailedEntries(failures []extractor.Failure) int {
	entries := map[string]bool{}
	for _, failure := range failures {
		entries[failure.Entry] = true
	}
	return len(entries)
}

func importBatch(ctx context.Context, options ImportOptions) (importBatchResult, error) {
	if options.Journal != "" {
		return doImport(ctx, options, options.Journal)
	}
	journal := fmt.Sprintf("import-%d", time.Now().UnixNano())
	if options.Now != nil {
		journal = fmt.Sprintf("import-%d", options.Now().UnixNano())
	}
	result, err := doImport(ctx, options, journal)
	if err != nil {
		for _, source := range options.Sources {
			// the import error is the one to report
			_ = galleryindex.RemoveJournal(source.IndexFile, journal, false)
		}
	}
	return result, err
}

func doImport(ctx context.Context, options ImportOptions, journal string) (importBatchResult, error) {
	result := importBatchResult{}
	allIndices := make([]string, 0, len(options.Sources))
	updatedIndices := []string{}
	for _, source := range options.Sources {
		allIndices = append(allIndices, source.IndexFile)
		if source.Offline {
			if _, exists, err := galleryindex.Read(source.IndexFile); err != nil {
				return result, fmt.Errorf("offline index %s: %w", source.IndexFile, err)
			} else if !exists {
				return result, fmt.Errorf("offline index %s does not exist", source.IndexFile)
			}
			continue
		}
		updated, err := galleryindex.Update(ctx, source.Directory, source.IndexFile, galleryindex.Options{
			Checksum: true, Journal: journal, Matcher: source.Matcher,
			Excludes: source.Excludes, ExcludeFromFile: source.ExcludeFromFile,
			ExcludeIfPresent: source.ExcludeIfPresent, MaxFileSize: source.MaxFileSize,
			AddLimits: "10,20,1.2,200", KeepKnown: true, Now: options.Now,
			Logf: options.Logf,
		})
		if err != nil {
			return result, fmt.Errorf("index %s: %w", source.Directory, err)
		}
		result.Indexed += len(updated.Journal.Data.Adds) + len(updated.Journal.Data.Changes) + len(updated.Journal.Data.Removes)
		result.hasMore = result.hasMore || updated.LimitExceeded
		updatedIndices = append(updatedIndices, source.IndexFile)
	}
	extractOptions := options.Extractor
	extractOptions.IndexFiles = updatedIndices
	extractOptions.Journal = journal
	extractOptions.StorageDir = options.StorageDir
	extractOptions.Services = options.Services
	extractOptions.Runner = options.Runner
	extractOptions.Now = options.Now
	extractOptions.LateRemote = true
	extracted, err := extractor.RunPipeline(ctx, extractOptions)
	if err != nil {
		return result, fmt.Errorf("extract: %w", err)
	}
	result.Extracted = extracted.Processed
	built, err := database.Build(ctx, database.BuildOptions{
		IndexFiles: allIndices, Journal: journal, JournalIndexFiles: updatedIndices,
		StorageDir: options.StorageDir, DatabaseFile: options.DatabaseFile,
		Services: options.Services, Now: options.Now, Excludes: options.DatabaseExcludes,
		ExcludeFromFile: options.DatabaseExcludeFromFile, SupportedTypes: options.DatabaseSupportedTypes,
	})
	if err != nil {
		return result, fmt.Errorf("database: %w", err)
	}
	result.Entries, result.Changed = built.Entries, built.Changed
	for _, source := range options.Sources {
		if source.Offline {
			continue
		}
		if _, err := galleryindex.ApplyJournal(source.IndexFile, journal, false, false); err != nil {
			return result, fmt.Errorf("commit index %s: %w", source.IndexFile, err)
		}
	}
	return result, nil
}

// Watch polls sources, debounces bursts, retains changes seen during imports, and retries failures.
func Watch(ctx context.Context, options ImportOptions, watch WatchOptions, report func(ImportResult, error) error) error {
	if watch.PollInterval <= 0 {
		watch.PollInterval = time.Second
	}
	if watch.Delay < 0 {
		watch.Delay = 0
	}
	if watch.MaxDelay < 0 {
		watch.MaxDelay = 0
	}
	observed, err := sourceFingerprint(options.Sources)
	if err != nil {
		return err
	}
	var pendingSince time.Time
	var lastChange time.Time
	if watch.ImportOnStart {
		runErr := runAndReport(ctx, options, report)
		if errors.Is(runErr, context.Canceled) {
			return runErr
		}
		after, scanErr := sourceFingerprint(options.Sources)
		if scanErr != nil {
			after = observed
		}
		if after != observed || runErr != nil {
			observed = after
			pendingSince = time.Now()
			lastChange = pendingSince
		}
	}
	ticker := time.NewTicker(watch.PollInterval)
	defer ticker.Stop()
	lastScanError := ""
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, open := <-watch.Again:
			if !open {
				watch.Again = nil
				continue
			}
			lastChange = time.Now()
			if pendingSince.IsZero() {
				pendingSince = lastChange
			}
		case now := <-ticker.C:
			current, scanErr := sourceFingerprint(options.Sources)
			if scanErr != nil {
				if scanErr.Error() != lastScanError && report != nil {
					if err := report(ImportResult{}, scanErr); err != nil {
						return err
					}
				}
				lastScanError = scanErr.Error()
				continue
			}
			lastScanError = ""
			if current != observed {
				observed = current
				lastChange = now
				if pendingSince.IsZero() {
					pendingSince = now
				}
			}
			if pendingSince.IsZero() {
				continue
			}
			dueQuiet := watch.Delay == 0 || now.Sub(lastChange) >= watch.Delay
			dueMaximum := watch.MaxDelay > 0 && now.Sub(pendingSince) >= watch.MaxDelay
			if !dueQuiet && !dueMaximum {
				continue
			}
			before := observed
			runErr := runAndReport(ctx, options, report)
			if errors.Is(runErr, context.Canceled) {
				return runErr
			}
			after, scanErr := sourceFingerprint(options.Sources)
			if scanErr != nil {
				after = before
			}
			if after != before || runErr != nil {
				observed = after
				pendingSince = now
				lastChange = now
				continue
			}
			observed = after
			pendingSince = time.Time{}
		}
	}
}

func runAndReport(ctx context.Context, options ImportOptions, report func(ImportResult, error) error) error {
	result, err := Import(ctx, options)
	if report != nil {
		if reportErr := report(result, err); reportErr != nil {
			return reportErr
		}
	}
	return err
}

func sourceFingerprint(sources []Source) (string, error) {
	hash := sha1.New()
	for _, source := range sources {
		if source.Offline {
			continue
		}
		names := []string{}
		values := map[string]string{}
		root, err := filepath.EvalSymlinks(source.Directory)
		if err != nil {
			return "", fmt.Errorf("scan source %s: %w", source.Directory, err)
		}
		err = filepath.WalkDir(root, func(filename string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return galleryindex.SkipVanished(root, filename, walkErr)
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, filename)
			if err != nil {
				return err
			}
			relative = filepath.ToSlash(relative)
			names = append(names, relative)
			values[relative] = fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("scan source %s: %w", source.Directory, err)
		}
		sort.Strings(names)
		for _, name := range names {
			_, _ = hash.Write([]byte(strings.Join([]string{source.IndexFile, name, values[name]}, "\x00")))
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

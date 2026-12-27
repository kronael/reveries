// Package pipeline coordinates durable index, extraction, and database stages.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
}

// ImportOptions configures an import.
type ImportOptions struct {
	Sources      []Source
	StorageDir   string
	DatabaseFile string
	Journal      string
	Services     *plugins.Services
	Runner       extractor.CommandRunner
	Extractor    extractor.PipelineOptions
	Now          func() time.Time
	Logf         func(string, ...any)
	// Published is called after a batch that changed the database.
	Published func()
}

// ImportResult summarizes an import across all completed batches.
type ImportResult struct {
	Indexed   int
	Extracted int
	Entries   int
	Changed   bool
	// Unreadable names the files that are in the database without a preview.
	Unreadable []string
	// Incomplete says that some photo got no result from a plugin service.
	Incomplete bool
}

type importBatchResult struct {
	ImportResult
	hasMore bool
	// kept names the sources that are away or hold nothing.
	kept []string
}

// Import publishes the database and commits online index journals after each
// batch. A damaged file is logged, named in the result and does not fail the
// import; it is tried again when it changes. With no new files left, it adds the artifacts that known entries lack,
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
	missingOptions := options.Extractor
	missingOptions.IndexFiles = indexFiles
	missingOptions.StorageDir = options.StorageDir
	missingOptions.Services = options.Services
	missingOptions.Now = options.Now
	missingOptions.MissingRemote = true
	missingOptions.Limit = missingBatch

	var result ImportResult
	failed := 0
	for first := true; ; first = false {
		batch, err := importBatch(ctx, options)
		if first && options.Logf != nil {
			for _, directory := range batch.kept {
				options.Logf("Source %s is away or empty, is its disk mounted? Its photos stay in the gallery", directory)
			}
		}
		if err != nil {
			return batch.ImportResult, err
		}
		options.publish(batch)
		result.Indexed += batch.Indexed
		result.Extracted += batch.Extracted
		result.Entries = batch.Entries
		result.Changed = result.Changed || batch.Changed
		result.Unreadable = append(result.Unreadable, batch.Unreadable...)
		if batch.hasMore {
			continue
		}
		missingOptions.Skip = failed
		missing, err := extractor.RunPipeline(ctx, missingOptions)
		failures := countFailedEntries(missing.Failures)
		result.Incomplete = result.Incomplete || failures > 0
		if err != nil {
			if failures == 0 {
				return result, err
			}
			if options.Logf != nil {
				options.Logf("Add missing fields to %d existing photos: %s", failures, err)
			}
		}
		if missing.Processed == 0 {
			return result, nil
		}
		if missing.Processed == failures {
			// A photo that failed may still have got some of its fields.
			batch, err := importBatch(ctx, options)
			options.publish(batch)
			result.Entries, result.Changed = batch.Entries, result.Changed || batch.Changed
			result.Unreadable = append(result.Unreadable, batch.Unreadable...)
			return result, err
		}
		result.Extracted += missing.Processed - failures
		failed += failures
	}
}

func (options ImportOptions) publish(batch importBatchResult) {
	if batch.Changed && options.Published != nil {
		options.Published()
	}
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
		updated, err := galleryindex.Update(ctx, source.Directory, source.IndexFile, galleryindex.Options{
			Checksum: true, Journal: journal,
			Excludes: source.Excludes, ExcludeFromFile: source.ExcludeFromFile,
			ExcludeIfPresent: source.ExcludeIfPresent, MaxFileSize: source.MaxFileSize,
			AddLimits: "10,20,1.2,200", KeepKnown: true, Now: options.Now,
			Logf: options.Logf,
		})
		if err != nil {
			return result, fmt.Errorf("index %s: %w", source.Directory, err)
		}
		result.hasMore = result.hasMore || updated.LimitExceeded
		if changed := updated.Journal; changed != nil {
			result.Indexed += len(changed.Data.Adds) + len(changed.Data.Changes) + len(changed.Data.Removes)
			updatedIndices = append(updatedIndices, source.IndexFile)
		}
		if updated.Kept {
			result.kept = append(result.kept, source.Directory)
		}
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
	if err != nil && !errors.Is(err, extractor.ErrDamaged) {
		return result, fmt.Errorf("extract: %w", err)
	}
	result.Extracted = extracted.Processed
	built, err := database.Build(ctx, database.BuildOptions{
		IndexFiles: allIndices, Journal: journal, JournalIndexFiles: updatedIndices,
		StorageDir: options.StorageDir, DatabaseFile: options.DatabaseFile,
		Services: options.Services, Now: options.Now,
	})
	if err != nil {
		return result, fmt.Errorf("database: %w", err)
	}
	result.Entries, result.Changed = built.Entries, built.Changed
	for _, indexFile := range updatedIndices {
		if _, err := galleryindex.ApplyJournal(indexFile, journal, false, false); err != nil {
			return result, fmt.Errorf("commit index %s: %w", indexFile, err)
		}
	}
	for _, failure := range extracted.Failures {
		result.Unreadable = append(result.Unreadable, failure.Entry)
		if options.Logf != nil {
			options.Logf("Cannot read %s: %s", failure.Entry, failure.Error)
		}
	}
	return result, nil
}

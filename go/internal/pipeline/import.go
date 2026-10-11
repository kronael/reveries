// Package pipeline coordinates durable index, extraction, and database stages.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/database"
	"github.com/reveries-gallery/reveries/go/internal/extractor"
	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

// Source is one source directory and its durable index.
type Source struct {
	Directory        string
	IndexFile        string
	Excludes         []string
	ExcludeFromFile  string
	ExcludeIfPresent string
	MaxFileSize      string
	Matcher          string
}

// ImportOptions configures one transactional import attempt.
type ImportOptions struct {
	Sources      []Source
	StorageDir   string
	DatabaseFile string
	Journal      string
	Services     *plugins.Services
	Runner       extractor.CommandRunner
	Now          func() time.Time
}

// ImportResult summarizes one completed import.
type ImportResult struct {
	Indexed   int
	Extracted int
	Entries   int
	Changed   bool
}

// Import runs index, extract, and database, then commits every index journal.
func Import(ctx context.Context, options ImportOptions) (ImportResult, error) {
	if len(options.Sources) == 0 {
		return ImportResult{}, errors.New("import requires at least one source")
	}
	journal := options.Journal
	if journal == "" {
		journal = fmt.Sprintf("import-%d", time.Now().UnixNano())
		if options.Now != nil {
			journal = fmt.Sprintf("import-%d", options.Now().UnixNano())
		}
	}
	result := ImportResult{}
	indices := make([]string, 0, len(options.Sources))
	for _, source := range options.Sources {
		updated, err := galleryindex.Update(ctx, source.Directory, source.IndexFile, galleryindex.Options{
			Checksum: true, Journal: journal, Matcher: source.Matcher,
			Excludes: source.Excludes, ExcludeFromFile: source.ExcludeFromFile,
			ExcludeIfPresent: source.ExcludeIfPresent, MaxFileSize: source.MaxFileSize,
			KeepKnown: true, Now: options.Now,
		})
		if err != nil {
			return result, fmt.Errorf("index %s: %w", source.Directory, err)
		}
		result.Indexed += len(updated.Journal.Data.Adds) + len(updated.Journal.Data.Changes)
		indices = append(indices, source.IndexFile)
	}
	extracted, err := extractor.RunPipeline(ctx, extractor.PipelineOptions{
		IndexFiles: indices, Journal: journal, StorageDir: options.StorageDir,
		Services: options.Services, Runner: options.Runner, Now: options.Now,
	})
	if err != nil {
		return result, fmt.Errorf("extract: %w", err)
	}
	result.Extracted = extracted.Processed
	built, err := database.Build(ctx, database.BuildOptions{
		IndexFiles: indices, Journal: journal, StorageDir: options.StorageDir,
		DatabaseFile: options.DatabaseFile, Services: options.Services, Now: options.Now,
	})
	if err != nil {
		return result, fmt.Errorf("database: %w", err)
	}
	result.Entries, result.Changed = built.Entries, built.Changed
	for _, source := range options.Sources {
		if _, err := galleryindex.ApplyJournal(source.IndexFile, journal, false, false); err != nil {
			return result, fmt.Errorf("commit index %s: %w", source.IndexFile, err)
		}
	}
	return result, nil
}

// Watch repeatedly imports until cancellation, using polling on every platform.
func Watch(ctx context.Context, options ImportOptions, interval time.Duration, importOnStart bool, report func(ImportResult, error) error) error {
	if interval <= 0 {
		interval = time.Second
	}
	if importOnStart {
		result, err := Import(ctx, options)
		if report != nil {
			if reportErr := report(result, err); reportErr != nil {
				return reportErr
			}
		}
		if err != nil {
			return err
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			result, err := Import(ctx, options)
			if report != nil {
				if reportErr := report(result, err); reportErr != nil {
					return reportErr
				}
			}
			if err != nil {
				return err
			}
		}
	}
}

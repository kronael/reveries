package pipeline

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
)

// WatchOptions controls polling, debounce, maximum delay, and startup import.
type WatchOptions struct {
	PollInterval  time.Duration
	Delay         time.Duration
	MaxDelay      time.Duration
	ImportOnStart bool
	// Again asks for an import on the next poll, without the delay.
	Again <-chan struct{}
}

// Watch polls sources, debounces bursts, retains changes seen during imports, and retries failures.
func Watch(ctx context.Context, options ImportOptions, watch WatchOptions, report func(ImportResult, error) error) error {
	if watch.PollInterval <= 0 {
		watch.PollInterval = time.Second
	}
	watch.Delay = max(0, watch.Delay)
	watch.MaxDelay = max(0, watch.MaxDelay)
	observed, err := sourceFingerprint(options.Sources)
	if err != nil {
		return err
	}
	var pendingSince time.Time
	var lastChange time.Time
	if watch.ImportOnStart {
		var retry bool
		observed, retry, err = importAndScan(ctx, options, report, observed)
		if err != nil {
			return err
		}
		if retry {
			pendingSince = time.Now()
			lastChange = pendingSince
		}
	}
	ticker := time.NewTicker(watch.PollInterval)
	defer ticker.Stop()
	lastScanError := ""
	asked := false
	for {
		var now time.Time
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-watch.Again:
			asked = true
			continue
		case now = <-ticker.C:
		}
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
		if pendingSince.IsZero() && !asked {
			continue
		}
		dueQuiet := watch.Delay == 0 || now.Sub(lastChange) >= watch.Delay
		dueMaximum := watch.MaxDelay > 0 && now.Sub(pendingSince) >= watch.MaxDelay
		if !dueQuiet && !dueMaximum && !asked {
			continue
		}
		asked = false
		var retry bool
		observed, retry, err = importAndScan(ctx, options, report, observed)
		if err != nil {
			return err
		}
		if retry {
			pendingSince, lastChange = now, now
		} else {
			pendingSince = time.Time{}
		}
	}
}

func importAndScan(ctx context.Context, options ImportOptions,
	report func(ImportResult, error) error, before string,
) (fingerprint string, retry bool, err error) {
	runErr := runAndReport(ctx, options, report)
	if errors.Is(runErr, context.Canceled) {
		return before, false, runErr
	}
	after, scanErr := sourceFingerprint(options.Sources)
	if scanErr != nil {
		after = before
	}
	return after, after != before || runErr != nil, nil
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
		root, err := filepath.EvalSymlinks(source.Directory)
		if err != nil {
			return "", fmt.Errorf("scan source %s: %w", source.Directory, err)
		}
		err = filepath.WalkDir(root, func(filename string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if _, denied := galleryindex.DeniedFolder(root, filename, entry, walkErr); denied {
					return nil
				}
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
			// hash.Hash.Write never returns an error.
			_, _ = fmt.Fprintf(hash, "%s\x00%s\x00%d:%d",
				source.IndexFile, relative, info.Size(), info.ModTime().UnixNano())
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("scan source %s: %w", source.Directory, err)
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

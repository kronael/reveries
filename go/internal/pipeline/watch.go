package pipeline

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/notice"
	"github.com/kronael/reveries/go/internal/presence"
)

// mountsFile lists what is mounted. The kernel answers it from memory, and a
// disk that is mounted gives no notice.
var mountsFile = "/proc/self/mountinfo"

// retryLimit is the longest wait between two tries of a failing import.
const retryLimit = 24 * time.Hour

// WatchOptions controls debounce, maximum delay, retry and startup import.
type WatchOptions struct {
	// PollInterval is how often the waiting notices are read while somebody is
	// there.
	PollInterval time.Duration
	Delay        time.Duration
	MaxDelay     time.Duration
	// Retry is the wait after a first failed import, doubled after each next.
	Retry         time.Duration
	ImportOnStart bool
	// Again asks for an import at once.
	Again <-chan struct{}
	// Presence says when somebody is there, nil means always.
	Presence *presence.Presence
}

type watcher struct {
	options ImportOptions
	watch   WatchOptions
	report  func(ImportResult, error) error
	folders *notice.Folders
	// observed is what the sources held before the last import.
	observed  string
	mounts    string
	looked    time.Time
	scanError string
	// since and latest are the first and last change not yet imported.
	since  time.Time
	latest time.Time
	wait   time.Duration
	retry  time.Time
}

// Watch imports what changes in the sources. The kernel tells about changes,
// and nothing is read while nobody is there. A burst is debounced, changes seen
// during an import are retained and a failed import is tried again later.
func Watch(ctx context.Context, options ImportOptions, watch WatchOptions, report func(ImportResult, error) error) error {
	if watch.PollInterval <= 0 {
		watch.PollInterval = time.Second
	}
	if watch.Retry <= 0 {
		watch.Retry = 10 * time.Second
	}
	watch.Delay = max(0, watch.Delay)
	watch.MaxDelay = max(0, watch.MaxDelay)
	watcher := &watcher{options: options, watch: watch, report: report, folders: notice.NewFolders(options.Logf)}
	defer watcher.folders.Close()
	observed, _, err := watcher.scan()
	if err != nil {
		// A source that cannot be read at start ends nothing: it is read later.
		if err := watcher.lose(err); err != nil {
			return err
		}
	}
	watcher.observed = observed
	arrivals := watch.Presence.Arrivals()
	if watch.ImportOnStart {
		if err := watcher.run(ctx); err != nil {
			return err
		}
	}
	ticker := time.NewTicker(watch.PollInterval)
	defer ticker.Stop()
	for {
		asked, arrived := false, false
		tick := watch.Presence.While(ticker.C)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-watch.Again:
			asked = true
		case <-arrivals:
			arrived = true
		case <-tick:
		}
		if !asked && !watch.Presence.Here() {
			continue
		}
		if err := watcher.turn(ctx, asked, arrived); err != nil {
			return err
		}
	}
}

// turn reads the notices and imports if it is time to.
func (watcher *watcher) turn(ctx context.Context, asked, arrived bool) error {
	now := time.Now()
	if watcher.folders.Read(nil) {
		if watcher.since.IsZero() {
			watcher.since = now
		}
		// Nobody knows when the notices of an absence came, the files tell.
		if !arrived {
			watcher.latest = now
		}
	}
	still := !watcher.since.IsZero() && (now.Sub(watcher.latest) >= watcher.watch.Delay || watcher.overdue(now))
	retry := watcher.wait > 0 && !now.Before(watcher.retry)
	if !asked && !still && !retry && !watcher.folders.Due(watcher.looked, arrived) &&
		mounts() == watcher.mounts {
		return nil
	}
	found, changed, err := watcher.scan()
	if err != nil {
		return watcher.lose(err)
	}
	if found == watcher.observed && !asked && !retry {
		watcher.since = time.Time{}
		return nil
	}
	if found != watcher.observed && !asked {
		// New files are no retry of the old ones.
		watcher.wait = 0
		if watcher.since.IsZero() {
			watcher.since = now
		}
		if now.Sub(changed) < watcher.watch.Delay && !watcher.overdue(now) {
			watcher.latest = changed
			return nil
		}
	}
	watcher.observed = found
	return watcher.run(ctx)
}

func (watcher *watcher) overdue(now time.Time) bool {
	return watcher.watch.MaxDelay > 0 && now.Sub(watcher.since) >= watcher.watch.MaxDelay
}

// lose reports a source that cannot be read, once, and leaves it to the next
// look.
func (watcher *watcher) lose(scanErr error) error {
	watcher.folders.Fail()
	watcher.since = time.Time{}
	watcher.retry = time.Now().Add(watcher.wait)
	if scanErr.Error() == watcher.scanError || watcher.report == nil {
		return nil
	}
	watcher.scanError = scanErr.Error()
	return watcher.report(ImportResult{}, scanErr)
}

// run imports and, after a failure, sets the time of the next try.
func (watcher *watcher) run(ctx context.Context) error {
	watcher.since = time.Time{}
	err := runAndReport(ctx, watcher.options, watcher.report)
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case err != nil:
		watcher.wait = nextWait(watcher.wait, watcher.watch.Retry)
		watcher.retry = time.Now().Add(watcher.wait)
	default:
		watcher.wait = 0
	}
	return nil
}

func nextWait(wait, first time.Duration) time.Duration {
	return min(max(2*wait, first), retryLimit)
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

// scan watches every folder of the sources and then reads it. It returns a
// fingerprint of the files and the last time something changed.
func (watcher *watcher) scan() (string, time.Time, error) {
	watcher.looked = time.Now()
	watcher.mounts = mounts()
	watcher.folders.Reset()
	seen := scanned{hash: sha1.New()}
	for _, source := range watcher.options.Sources {
		if err := watcher.scanSource(source, &seen); err != nil {
			return "", time.Time{}, fmt.Errorf("scan source %s: %w", source.Directory, err)
		}
	}
	watcher.scanError = ""
	return hex.EncodeToString(seen.hash.Sum(nil)), seen.changed, nil
}

// mounts is "" where the list cannot be read, so nothing changes there.
func mounts() string {
	list, err := os.ReadFile(mountsFile)
	if err != nil {
		return ""
	}
	return string(list)
}

type scanned struct {
	hash    hash.Hash
	changed time.Time
}

// add takes the change time, which the kernel sets and no copy tool can set
// back. A time ahead of the clock, from a network drive, says nothing.
func (seen *scanned) add(info fs.FileInfo) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	changed := time.Unix(stat.Ctim.Unix())
	if changed.After(seen.changed) && !changed.After(time.Now()) {
		seen.changed = changed
	}
}

func (watcher *watcher) scanSource(source Source, seen *scanned) error {
	root, err := filepath.EvalSymlinks(source.Directory)
	// The import keeps the photos of a source that is away and says which.
	if errors.Is(err, fs.ErrNotExist) {
		watcher.folders.Fail()
		return nil
	}
	if err != nil {
		return err
	}
	ignored, err := galleryindex.Ignored(source.Excludes, source.ExcludeFromFile)
	if err != nil {
		return err
	}
	empty := true
	err = galleryindex.Walk(root, func(filename string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if _, denied := galleryindex.DeniedFolder(root, filename, entry, walkErr); denied {
				return nil
			}
			return galleryindex.SkipVanished(root, filename, walkErr)
		}
		relative, err := filepath.Rel(root, filename)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if filename != root {
			empty = false
			if ignored.Excluded(relative, entry.IsDir()) {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if entry.IsDir() {
			watcher.folders.Add(filename)
		}
		// The target of a link that is away gives no notice of its return.
		if entry.Type()&fs.ModeSymlink != 0 {
			watcher.folders.Fail()
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		seen.add(info)
		if !entry.IsDir() {
			// hash.Hash.Write never returns an error.
			_, _ = fmt.Fprintf(seen.hash, "%s\x00%s\x00%d:%d",
				source.IndexFile, relative, info.Size(), info.ModTime().UnixNano())
			return nil
		}
		if filename != root && source.ExcludeIfPresent != "" {
			marker, err := os.Stat(filepath.Join(filename, source.ExcludeIfPresent))
			if err == nil {
				_, _ = fmt.Fprintf(seen.hash, "%s\x00%s\x00%d", source.IndexFile, relative, marker.Size())
				return filepath.SkipDir
			}
		}
		return nil
	}, func(string) {})
	// A disk that is not mounted shows an empty folder and gives no notice of
	// its return.
	if empty {
		watcher.folders.Fail()
	}
	return err
}

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestImportInvalidUTF8FilenameWarningUsesLogf(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "photos")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "bad\xff.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var messages []string
	_, err := Import(context.Background(), ImportOptions{
		Sources:    []Source{{Directory: source, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: importRunner{},
		Logf: func(format string, args ...any) {
			messages = append(messages, fmt.Sprintf(format, args...))
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `Skipped 1 names that are not valid UTF-8, first "bad\xff.jpg"`
	if len(messages) != 1 || messages[0] != want {
		t.Fatalf("warnings = %q, want [%q]", messages, want)
	}
}

func TestWatchNamesAMissingSourceOnceUntilItIsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root := t.TempDir()
		source := filepath.Join(root, "photos")
		write := func() {
			t.Helper()
			if err := os.Mkdir(source, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(source, "a.jpg"), []byte("a"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		remove := func() {
			t.Helper()
			if err := os.Remove(filepath.Join(source, "a.jpg")); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(source); err != nil {
				t.Fatal(err)
			}
		}
		write()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var away atomic.Int32
		options := ImportOptions{
			Sources:    []Source{{Directory: source, IndexFile: filepath.Join(root, "photos.idx")}},
			StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
			Runner: importRunner{},
			Logf: func(format string, args ...any) {
				if strings.Contains(fmt.Sprintf(format, args...), source+" is away") {
					away.Add(1)
				}
			},
		}
		var watchErr error
		go func() {
			watchErr = Watch(ctx, options, WatchOptions{PollInterval: 10 * time.Millisecond, ImportOnStart: true},
				func(_ ImportResult, err error) error {
					if err != nil {
						t.Errorf("import = %v", err)
					}
					return nil
				})
		}()
		expect := func(want int32, wait time.Duration) {
			t.Helper()
			time.Sleep(wait)
			synctest.Wait()
			if got := away.Load(); got != want {
				t.Errorf("missing source named %d times, want %d", got, want)
			}
		}
		expect(0, time.Second)
		remove()
		expect(1, 20*time.Minute)
		write()
		// A source that returns gives no notice, the next look finds it.
		expect(1, 10*time.Minute+time.Second)
		remove()
		expect(2, time.Second)
		cancel()
		synctest.Wait()
		if !errors.Is(watchErr, context.Canceled) {
			t.Fatalf("Watch = %v, want cancellation", watchErr)
		}
	})
}

// Two sources that share one IndexFile are rejected before anything is
// published.
func TestImportRejectsSourcesSharingAnIndexBeforePublishing(t *testing.T) {
	root := t.TempDir()
	indexFile := filepath.Join(root, "photos.idx")
	sources := []Source{}
	for _, dir := range []string{"a/photos", "b/photos"} {
		sourceDir := filepath.Join(root, dir)
		if err := os.MkdirAll(sourceDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sourceDir, dir[:1]+".jpg"), []byte(dir), 0o644); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, Source{Directory: sourceDir, IndexFile: indexFile})
	}
	databaseFile := filepath.Join(root, "database.db")
	_, err := Import(context.Background(), ImportOptions{
		Sources: sources, StorageDir: filepath.Join(root, "storage"),
		DatabaseFile: databaseFile, Runner: importRunner{},
	})
	if err == nil {
		t.Fatal("import accepted two sources sharing one index")
	}
	if _, statErr := os.Stat(databaseFile); !os.IsNotExist(statErr) {
		t.Fatalf("database published before the error %q: stat err=%v", err, statErr)
	}
}

// A failed import leaves no journal once a later import succeeds; each
// attempt names its own import-<nanos> journal and only removes that one.
func TestFailedImportsLeaveNoJournalsAfterASuccessfulImport(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	options := ImportOptions{
		Sources:    []Source{{Directory: sourceDir, IndexFile: indexFile}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: importRunner{fail: true},
	}
	for range 3 {
		if _, err := Import(context.Background(), options); err == nil {
			t.Fatal("import with a failing runner succeeded")
		}
		time.Sleep(time.Millisecond)
	}
	options.Runner = importRunner{}
	if _, err := Import(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	left, err := filepath.Glob(indexFile + ".*.journal")
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("%d journals of abandoned attempts remain: %v", len(left), left)
	}
}

type failOnceRunner struct {
	failures *atomic.Int32
}

func (runner failOnceRunner) Run(ctx context.Context, name string, arguments ...string) ([]byte, error) {
	if runner.failures.Add(-1) >= 0 {
		return nil, errors.New("transient tool failure")
	}
	return importRunner{}.Run(ctx, name, arguments...)
}

// Watch retries a failed startup import on its next poll as it does for
// later failures.
func TestWatchRetriesAFailedStartupImport(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	var failures atomic.Int32
	failures.Store(1)
	options := ImportOptions{
		Sources:    []Source{{Directory: sourceDir, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: failOnceRunner{&failures},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	succeeded := make(chan struct{})
	var once sync.Once
	err := Watch(ctx, options, WatchOptions{PollInterval: 10 * time.Millisecond, Retry: 10 * time.Millisecond, ImportOnStart: true},
		func(_ ImportResult, runErr error) error {
			if runErr == nil {
				once.Do(func() {
					close(succeeded)
					cancel()
				})
			}
			return nil
		})
	select {
	case <-succeeded:
	default:
		t.Fatalf("watch gave up after the failed startup import instead of retrying: %v", err)
	}
}

// A source that disappears right after the startup import keeps its
// photos, and Watch keeps running.
func TestWatchKeepsRunningWhenASourceDisappearsAfterTheStartupImport(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	options := ImportOptions{
		Sources:    []Source{{Directory: sourceDir, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: importRunner{},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	imported := false
	var renameErr, secondErr error
	var second ImportResult
	err := Watch(ctx, options, WatchOptions{PollInterval: 10 * time.Millisecond, ImportOnStart: true},
		func(result ImportResult, runErr error) error {
			if runErr == nil && !imported {
				imported = true
				renameErr = os.Rename(sourceDir, sourceDir+"-unavailable")
				return nil
			}
			second, secondErr = result, runErr
			cancel()
			return nil
		})
	if !imported || renameErr != nil {
		t.Fatalf("startup import succeeded = %t, rename error = %v, report = %v", imported, renameErr, secondErr)
	}
	if !errors.Is(err, context.Canceled) || secondErr != nil || second.Entries != 1 {
		t.Fatalf("watch error = %v, second import = %+v, %v", err, second, secondErr)
	}
}

package pipeline

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
)

type importRunner struct{ fail bool }

func (runner importRunner) Run(_ context.Context, name string, arguments ...string) ([]byte, error) {
	if runner.fail {
		return nil, errors.New("injected extraction failure")
	}
	if name == "exiftool" {
		return []byte(`[{"ImageWidth":2,"ImageHeight":1}]`), nil
	}
	if name == "ffmpeg" {
		if arguments[len(arguments)-1] == "pipe:1" {
			return []byte{255, 0, 0, 0, 128, 0}, nil
		}
		return nil, writeImportJPEG(arguments[len(arguments)-1])
	}
	return nil, nil
}

func writeImportJPEG(filename string) error {
	handle, err := os.Create(filename)
	if err != nil {
		return err
	}
	fixture := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		fixture.Set(x, 0, color.RGBA{R: 255, A: 255})
		fixture.Set(x, 1, color.RGBA{G: 128, A: 255})
	}
	return errors.Join(jpeg.Encode(handle, fixture, nil), handle.Close())
}

func TestImportCommitsJournalOnlyAfterDatabase(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	result, err := Import(context.Background(), ImportOptions{
		Sources:    []Source{{Directory: sourceDir, IndexFile: indexFile}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Journal: "test", Runner: importRunner{}, Now: func() time.Time { return time.Unix(1, 0).UTC() },
	})
	if err != nil || result.Indexed != 1 || result.Extracted != 1 || result.Entries != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	index, exists, err := galleryindex.Read(indexFile)
	if err != nil || !exists || len(index.Data) != 1 {
		t.Fatalf("index=%+v exists=%v err=%v", index, exists, err)
	}
	if _, err := os.Stat(galleryindex.JournalFilename(indexFile, "test")); !os.IsNotExist(err) {
		t.Fatalf("journal remains: %v", err)
	}
}

func TestImportFailureLeavesJournalForRecovery(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	_, err := Import(context.Background(), ImportOptions{
		Sources:    []Source{{Directory: sourceDir, IndexFile: indexFile}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Journal: "recover", Runner: importRunner{fail: true},
	})
	if err == nil {
		t.Fatal("failed import succeeded")
	}
	index, _, readErr := galleryindex.Read(indexFile)
	if readErr != nil || len(index.Data) != 0 {
		t.Fatalf("index advanced: %+v err=%v", index, readErr)
	}
	if _, statErr := os.Stat(galleryindex.JournalFilename(indexFile, "recover")); statErr != nil {
		t.Fatalf("journal missing: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(root, "database.db")); !os.IsNotExist(statErr) {
		t.Fatalf("database published: %v", statErr)
	}
}

func TestImportAddChangeDeleteNoChangeOfflineAndRestart(t *testing.T) {
	root := t.TempDir()
	onlineDir := filepath.Join(root, "online")
	offlineDir := filepath.Join(root, "offline")
	for _, directory := range []string{onlineDir, offlineDir} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(onlineDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(offlineDir, "kept.jpg"), []byte("offline"), 0o644); err != nil {
		t.Fatal(err)
	}
	onlineIndex := filepath.Join(root, "online.idx")
	offlineIndex := filepath.Join(root, "offline.idx")
	if _, err := galleryindex.Update(context.Background(), offlineDir, offlineIndex, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	options := ImportOptions{
		Sources:    []Source{{Directory: onlineDir, IndexFile: onlineIndex}, {Directory: filepath.Join(root, "unmounted"), IndexFile: offlineIndex, Offline: true}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"), Runner: importRunner{},
	}
	first, err := Import(context.Background(), options)
	if err != nil || first.Indexed != 1 || first.Entries != 2 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	unchanged, err := Import(context.Background(), options)
	if err != nil || unchanged.Indexed != 0 || unchanged.Changed {
		t.Fatalf("unchanged=%+v err=%v", unchanged, err)
	}
	if err := os.WriteFile(filepath.Join(onlineDir, "one.jpg"), []byte("one changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(onlineDir, "two.jpg"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := Import(context.Background(), options)
	if err != nil || changed.Indexed != 2 || changed.Entries != 3 {
		t.Fatalf("changed=%+v err=%v", changed, err)
	}
	if err := os.Remove(filepath.Join(onlineDir, "one.jpg")); err != nil {
		t.Fatal(err)
	}
	deleted, err := Import(context.Background(), options)
	if err != nil || deleted.Indexed != 1 || deleted.Entries != 2 {
		t.Fatalf("deleted=%+v err=%v", deleted, err)
	}

	recoveryRoot := t.TempDir()
	recoveryDir := filepath.Join(recoveryRoot, "photos")
	if err := os.Mkdir(recoveryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(recoveryDir, "recover.jpg"), []byte("recover"), 0o644); err != nil {
		t.Fatal(err)
	}
	recovery := ImportOptions{Sources: []Source{{Directory: recoveryDir, IndexFile: filepath.Join(recoveryRoot, "photos.idx")}}, StorageDir: filepath.Join(recoveryRoot, "storage"), DatabaseFile: filepath.Join(recoveryRoot, "database.db"), Journal: "restart", Runner: importRunner{fail: true}}
	if _, err := Import(context.Background(), recovery); err == nil {
		t.Fatal("injected restart failure succeeded")
	}
	recovery.Runner = importRunner{}
	resumed, err := Import(context.Background(), recovery)
	if err != nil || resumed.Entries != 1 {
		t.Fatalf("resumed=%+v err=%v", resumed, err)
	}
}

type queueingRunner struct {
	once      sync.Once
	directory string
}

func (runner *queueingRunner) Run(_ context.Context, name string, arguments ...string) ([]byte, error) {
	if name == "exiftool" {
		runner.once.Do(func() { _ = os.WriteFile(filepath.Join(runner.directory, "queued.jpg"), []byte("queued"), 0o644) })
		return []byte(`[{"ImageWidth":2,"ImageHeight":1}]`), nil
	}
	if name == "ffmpeg" {
		if arguments[len(arguments)-1] == "pipe:1" {
			return []byte{255, 0, 0, 0, 128, 0}, nil
		}
		return nil, writeImportJPEG(arguments[len(arguments)-1])
	}
	return nil, nil
}

func TestWatchPreservesChangesQueuedDuringImport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root := t.TempDir()
		sourceDir := filepath.Join(root, "photos")
		if err := os.Mkdir(sourceDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sourceDir, "first.jpg"), []byte("first"), 0o644); err != nil {
			t.Fatal(err)
		}
		runner := &queueingRunner{directory: sourceDir}
		options := ImportOptions{Sources: []Source{{Directory: sourceDir, IndexFile: filepath.Join(root, "photos.idx")}}, StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"), Runner: runner}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			done <- Watch(ctx, options, WatchOptions{PollInterval: 10 * time.Millisecond, Delay: 10 * time.Millisecond, MaxDelay: 50 * time.Millisecond, ImportOnStart: true}, func(result ImportResult, err error) error {
				if err == nil && result.Entries == 2 {
					cancel()
				}
				return nil
			})
		}()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("watch error=%v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("watch did not import the startup arrival")
		}
		index, _, err := galleryindex.Read(filepath.Join(root, "photos.idx"))
		if err != nil || len(index.Data) != 2 {
			t.Fatalf("index entries=%d err=%v", len(index.Data), err)
		}
	})
}

func TestSourceFingerprintFollowsASymlinkedRoot(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	sources := []Source{{Directory: link, IndexFile: filepath.Join(root, "i.idx")}}
	empty, err := sourceFingerprint(sources)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "a.jpg"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, err := sourceFingerprint(sources)
	if err != nil {
		t.Fatal(err)
	}
	if added == empty {
		t.Fatal("a file added under a symlinked source root did not change the fingerprint")
	}
}

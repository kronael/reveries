package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/notice"
	"github.com/kronael/reveries/go/internal/presence"
)

const (
	quiet = 300 * time.Millisecond
	idle  = time.Second
)

type attempt struct {
	at      time.Time
	entries int
	err     error
}

type watched struct {
	t        *testing.T
	root     string
	source   string
	presence *presence.Presence
	attempts chan attempt
}

// startWatching watches root/photos, imports it and returns with somebody there.
func startWatching(t *testing.T, root string, configure func(*ImportOptions, *WatchOptions)) *watched {
	t.Helper()
	source := filepath.Join(root, "photos")
	if _, err := os.Lstat(source); err != nil {
		if err := os.Mkdir(source, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	watched := &watched{t: t, root: root, source: source, presence: presence.New(idle),
		attempts: make(chan attempt, 100)}
	options := ImportOptions{
		Sources:    []Source{{Directory: source, IndexFile: filepath.Join(root, "photos.idx")}},
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: filepath.Join(root, "database.db"),
		Runner: importRunner{},
	}
	watch := WatchOptions{PollInterval: 20 * time.Millisecond, Delay: quiet, MaxDelay: time.Minute,
		Retry: 100 * time.Millisecond, ImportOnStart: true, Presence: watched.presence}
	if configure != nil {
		configure(&options, &watch)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Watch(ctx, options, watch, func(result ImportResult, err error) error {
			watched.attempts <- attempt{at: time.Now(), entries: result.Entries, err: err}
			return nil
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("watch: %v", err)
		}
	})
	watched.next()
	watched.presence.Seen()
	return watched
}

func (watched *watched) write(name string) {
	watched.t.Helper()
	file := filepath.Join(watched.source, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		watched.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(name), 0o644); err != nil {
		watched.t.Fatal(err)
	}
}

func (watched *watched) next() attempt {
	watched.t.Helper()
	select {
	case next := <-watched.attempts:
		return next
	case <-time.After(10 * time.Second):
		watched.t.Fatal("no import")
		return attempt{}
	}
}

// expect waits, with somebody there, for an import that gives so many entries.
func (watched *watched) expect(entries int) {
	watched.t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		watched.presence.Seen()
		select {
		case next := <-watched.attempts:
			if next.err != nil {
				watched.t.Fatal(next.err)
			}
			if next.entries == entries {
				return
			}
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			watched.t.Fatalf("no import with %d entries", entries)
		}
	}
}

func (watched *watched) nothing(for_ time.Duration) {
	watched.t.Helper()
	select {
	case next := <-watched.attempts:
		watched.t.Fatalf("an import ran: %d entries, %v", next.entries, next.err)
	case <-time.After(for_):
	}
}

func (watched *watched) leave() {
	for watched.presence.Here() {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
}

func TestWatchImportsWhatNoticesTell(t *testing.T) {
	watched := startWatching(t, t.TempDir(), nil)
	watched.write("a.jpg")
	watched.expect(1)
	// The folder and its files exist before a watch can be set on it.
	watched.write("2026/trip/b.jpg")
	watched.write("2026/trip/c.jpg")
	watched.expect(3)
	// The new folder has its own watch now.
	watched.write("2026/trip/d.jpg")
	watched.expect(4)
	if err := os.Rename(filepath.Join(watched.source, "2026/trip"), filepath.Join(watched.source, "moved")); err != nil {
		t.Fatal(err)
	}
	watched.expect(4)
	watched.write("moved/e.jpg")
	watched.expect(5)
	for _, name := range []string{"b", "c", "d", "e"} {
		if err := os.Remove(filepath.Join(watched.source, "moved", name+".jpg")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(watched.source, "moved")); err != nil {
		t.Fatal(err)
	}
	watched.expect(1)
}

func TestNoticesWaitWhileNobodyIsThere(t *testing.T) {
	watched := startWatching(t, t.TempDir(), func(_ *ImportOptions, watch *WatchOptions) {
		watch.Delay = 2 * time.Second
	})
	watched.write("seed.jpg")
	watched.expect(1)
	watched.leave()
	watched.write("folder/a.jpg")
	watched.nothing(3 * time.Second)
	arrived := time.Now()
	watched.presence.Seen()
	// The files lay still for longer than the quiet time, so no new wait.
	if next := watched.next(); next.entries != 2 || next.at.Sub(arrived) >= time.Second {
		t.Fatalf("import of %d entries %s after the visit", next.entries, next.at.Sub(arrived))
	}
}

// A visit with no notice reads nothing: a change that gives none waits for the
// daily walk.
func TestAVisitWithNoNoticeReadsNothing(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"first/a.jpg", "second/a.jpg", "second/b.jpg"} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target string) {
		t.Helper()
		_ = os.Remove(filepath.Join(root, "photos"))
		if err := os.Symlink(filepath.Join(root, target), filepath.Join(root, "photos")); err != nil {
			t.Fatal(err)
		}
	}
	link("first")
	watched := startWatching(t, root, nil)
	watched.leave()
	link("second")
	watched.presence.Seen()
	watched.nothing(2 * quiet)
}

// A source that is away, as an unmounted disk is, keeps its photos and is read
// again at the next visit, for its return gives no notice.
func TestASourceThatWasAwayIsReadAtTheNextVisit(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"disk/a.jpg", "empty/.keep"} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(root, "empty/.keep")); err != nil {
		t.Fatal(err)
	}
	link := func(target string) {
		t.Helper()
		_ = os.Remove(filepath.Join(root, "photos"))
		if err := os.Symlink(filepath.Join(root, target), filepath.Join(root, "photos")); err != nil {
			t.Fatal(err)
		}
	}
	link("disk")
	watched := startWatching(t, root, nil)
	if err := os.Rename(filepath.Join(root, "disk/a.jpg"), filepath.Join(root, "a.jpg")); err != nil {
		t.Fatal(err)
	}
	link("empty")
	watched.expect(1) // the guard keeps the photo
	watched.leave()
	if err := os.WriteFile(filepath.Join(root, "disk/b.jpg"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "a.jpg"), filepath.Join(root, "disk/a.jpg")); err != nil {
		t.Fatal(err)
	}
	link("disk")
	watched.nothing(2 * quiet)
	watched.expect(2)
}

func TestANewPhotoInALinkedFolderIsNoticed(t *testing.T) {
	root, disk := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(disk, "a.jpg"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	photos := filepath.Join(root, "photos")
	if err := os.Mkdir(photos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(disk, filepath.Join(photos, "20240518-trip")); err != nil {
		t.Fatal(err)
	}
	watched := startWatching(t, root, nil)
	if err := os.WriteFile(filepath.Join(disk, "b.jpg"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	watched.expect(2)
}

func TestLostNoticesLoseNoPhoto(t *testing.T) {
	watched := startWatching(t, t.TempDir(), nil)
	watched.write("a.jpg")
	watched.expect(1)
	watched.leave()
	churn := filepath.Join(watched.source, "churn")
	for range 20000 {
		if err := os.WriteFile(churn, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(churn); err != nil {
			t.Fatal(err)
		}
	}
	// The queue is full, so the kernel tells nothing of this one.
	watched.write("late.jpg")
	watched.expect(2)
}

// An unreadable file, or a tool that is killed, fails each import. The next try
// waits twice as long, and there is none while nobody is there.
func TestAFailingImportIsTriedLessAndLessOften(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	root := t.TempDir()
	source := filepath.Join(root, "photos")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "locked.jpg"), []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	watched := startWatching(t, root, nil)
	tries := []time.Time{time.Now()}
	for len(tries) < 5 {
		watched.presence.Seen()
		select {
		case next := <-watched.attempts:
			if next.err == nil {
				t.Fatal("the unreadable file was imported")
			}
			tries = append(tries, next.at)
		case <-time.After(20 * time.Millisecond):
		}
	}
	for number := 2; number < len(tries); number++ {
		wait := 100 * time.Millisecond << (number - 1)
		if gap := tries[number].Sub(tries[number-1]); gap < wait {
			t.Fatalf("try %d came after %s, want at least %s", number+1, gap, wait)
		}
	}
	watched.leave()
	for len(watched.attempts) > 0 {
		<-watched.attempts
	}
	watched.nothing(4 * time.Second)
	// A change in the sources is tried at once.
	watched.write("new.jpg")
	changed := time.Now()
	watched.presence.Seen()
	if next := watched.next(); next.at.Sub(changed) > 2*time.Second {
		t.Fatalf("a change waited %s", next.at.Sub(changed))
	}
}

// watches counts the folders this process asks the kernel about.
func watches(t *testing.T) int {
	t.Helper()
	files, err := filepath.Glob("/proc/self/fdinfo/*")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, file := range files {
		// A descriptor of the listing itself is gone by now.
		data, _ := os.ReadFile(file)
		count += strings.Count(string(data), "inotify wd:")
	}
	return count
}

func TestEveryFolderThatIsReadHasOneWatch(t *testing.T) {
	source := t.TempDir()
	for _, folder := range []string{"a/b", "c", "skip/deep", "marked/deep"} {
		if err := os.MkdirAll(filepath.Join(source, folder), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "marked/.nomedia"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	watcher := &watcher{
		options: ImportOptions{Sources: []Source{{Directory: source,
			Excludes: []string{"skip"}, ExcludeIfPresent: ".nomedia"}}},
		folders: notice.NewFolders(nil),
	}
	defer watcher.folders.Close()
	before := watches(t)
	if _, _, err := watcher.scan(); err != nil {
		t.Fatal(err)
	}
	// The source, a, a/b, c and marked: its marker may go.
	if count := watches(t) - before; count != 5 {
		t.Fatalf("watches = %d, want 5", count)
	}
	if err := os.RemoveAll(filepath.Join(source, "a")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := watcher.scan(); err != nil {
		t.Fatal(err)
	}
	if count := watches(t) - before; count != 3 {
		t.Fatalf("watches after a folder went = %d, want 3", count)
	}
}

// A disk that is mounted inside a source gives no notice: the changed list of
// mounts asks for the walk.
func TestAMountedDiskIsReadWithoutANotice(t *testing.T) {
	previous := mountsFile
	mountsFile = filepath.Join(t.TempDir(), "mountinfo")
	t.Cleanup(func() { mountsFile = previous })
	list := func(content string) {
		t.Helper()
		if err := os.WriteFile(mountsFile, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list("one disk")
	source := t.TempDir()
	watcher := &watcher{
		options: ImportOptions{Sources: []Source{{Directory: source}}},
		folders: notice.NewFolders(nil),
	}
	defer watcher.folders.Close()
	observed, _, err := watcher.scan()
	if err != nil {
		t.Fatal(err)
	}
	watcher.observed = observed
	// Dropping the watches stands in for a mount, which tells nothing.
	watcher.folders.Reset()
	if err := os.WriteFile(filepath.Join(source, "a.jpg"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	turn := func(want bool) {
		t.Helper()
		if err := watcher.turn(context.Background(), false, false); err != nil {
			t.Fatal(err)
		}
		if read := watcher.observed != observed; read != want {
			t.Fatalf("read the source = %t, want %t", read, want)
		}
	}
	turn(false)
	list("two disks")
	turn(true)
}

// The gallery shows each batch of its own import, with or without anybody there.
func TestAnImportTellsWhatItPublished(t *testing.T) {
	published := make(chan struct{}, 10)
	watched := startWatching(t, t.TempDir(), func(options *ImportOptions, _ *WatchOptions) {
		options.Published = func() { published <- struct{}{} }
	})
	watched.write("a.jpg")
	before := len(published)
	watched.expect(1)
	if len(published) != before+1 {
		t.Fatalf("published %d times", len(published)-before)
	}
	watched.write("note.txt")
	watched.expect(1)
	if len(published) != before+1 {
		t.Fatal("an import that changed nothing was published")
	}
}

func TestTheWaitBetweenTriesStopsAtADay(t *testing.T) {
	wait := time.Duration(0)
	waits := []time.Duration{}
	for range 16 {
		wait = nextWait(wait, 10*time.Second)
		waits = append(waits, wait)
	}
	if waits[0] != 10*time.Second || waits[1] != 20*time.Second || waits[2] != 40*time.Second ||
		waits[14] != 24*time.Hour || waits[15] != 24*time.Hour {
		t.Fatalf("waits = %v", waits)
	}
}

// A source that cannot be read at start ended the server, and whatever starts
// it again did so for ever.
func TestAnUnreadableSourceAtStartIsReadLater(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	root := t.TempDir()
	source := filepath.Join(root, "photos")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "a.jpg"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(source, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(source, 0o755) })
	watched := startWatching(t, root, nil) // which waits for the report of the failure
	if err := os.Chmod(source, 0o755); err != nil {
		t.Fatal(err)
	}
	for watched.presence.Seen(); ; watched.presence.Seen() {
		if next := watched.next(); next.err == nil && next.entries == 1 {
			return
		}
	}
}

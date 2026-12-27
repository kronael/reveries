package notice

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func watched(t *testing.T) (*Folders, string, *[]string) {
	t.Helper()
	logged := &[]string{}
	folders := NewFolders(func(format string, args ...any) {
		*logged = append(*logged, fmt.Sprintf(format, args...))
	})
	t.Cleanup(folders.Close)
	directory := t.TempDir()
	folders.Add(directory)
	return folders, directory, logged
}

func write(t *testing.T, file string) {
	t.Helper()
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNoticesWaitUntilTheyAreRead(t *testing.T) {
	folders, directory, _ := watched(t)
	if folders.Read(nil) {
		t.Fatal("a notice with no change")
	}
	write(t, filepath.Join(directory, "a.jpg"))
	write(t, filepath.Join(directory, "b.jpg"))
	seen := []string{}
	folders.Read(func(path string) bool {
		seen = append(seen, path)
		return false
	})
	if !slices.Contains(seen, filepath.Join(directory, "b.jpg")) {
		t.Fatalf("paths = %q", seen)
	}
	if folders.Read(nil) {
		t.Fatal("a notice was read twice")
	}
}

func TestANoticeOfAnotherFileDoesNotMatter(t *testing.T) {
	folders, directory, _ := watched(t)
	wanted := filepath.Join(directory, "database.db")
	write(t, filepath.Join(directory, "other"))
	if folders.Read(func(path string) bool { return path == wanted }) {
		t.Fatal("another file matters")
	}
	write(t, wanted)
	if !folders.Read(func(path string) bool { return path == wanted }) {
		t.Fatal("the file gave no notice")
	}
}

func TestLostNoticesAskForALook(t *testing.T) {
	folders, directory, _ := watched(t)
	limit, err := os.ReadFile("/proc/sys/fs/inotify/max_queued_events")
	if err != nil {
		t.Skip(err)
	}
	queued, err := strconv.Atoi(strings.TrimSpace(string(limit)))
	if err != nil || queued > 100000 {
		t.Skipf("queue of %s notices", limit)
	}
	for range queued/2 + 1 {
		file := filepath.Join(directory, "churn")
		write(t, file)
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	nothing := func(string) bool { return false }
	if folders.Due(time.Now(), false) {
		t.Fatal("a look is due before the notices are read")
	}
	if !folders.Read(nothing) || !folders.Due(time.Now(), false) {
		t.Fatal("lost notices did not ask for a look")
	}
	folders.Reset()
	if folders.Due(time.Now(), false) {
		t.Fatal("a look is still due after the reset")
	}
}

// The first visit of a day looks, however short the time since the last look.
func TestALookIsDueOnceADay(t *testing.T) {
	folders := NewFolders(nil)
	defer folders.Close()
	year, month, day := time.Now().Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.Local)
	if folders.Due(midnight, true) {
		t.Error("a second look on the day of the last one")
	}
	if !folders.Due(midnight.Add(-time.Second), false) {
		t.Error("no look on a new day")
	}
}

func TestMoreFoldersThanTheKernelAllowsIsSaidOnceAndLookedAtOftener(t *testing.T) {
	folders, directory, logged := watched(t)
	folders.miss(directory, unix.ENOSPC)
	folders.Reset()
	folders.miss(directory, unix.ENOSPC)
	if len(*logged) != 1 || !strings.Contains((*logged)[0], "fs.inotify.max_user_watches") {
		t.Fatalf("log = %q", *logged)
	}
	if !folders.Due(time.Now(), true) || !folders.Due(time.Now().Add(-10*time.Minute), false) {
		t.Fatal("an unwatched folder waits for a day")
	}
	if folders.Due(time.Now().Add(-9*time.Minute), false) {
		t.Fatal("an unwatched folder is read all the time")
	}
}

// The lost+found of a disk must not stop the watch of the other folders.
func TestAFolderThatMayNotBeReadIsNoFailure(t *testing.T) {
	folders, directory, logged := watched(t)
	locked := filepath.Join(directory, "lost+found")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	folders.Add(locked)
	folders.Add(filepath.Join(directory, "gone"))
	if len(*logged) != 0 || folders.Due(time.Now(), true) {
		t.Fatalf("log = %q, a look is due = %t", *logged, folders.Due(time.Now(), true))
	}
}

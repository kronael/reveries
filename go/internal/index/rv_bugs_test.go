package index

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSkipVanished(t *testing.T) {
	missing := fmt.Errorf("read directory: %w", fs.ErrNotExist)
	for _, test := range []struct {
		name     string
		filename string
		err      error
		want     error
	}{
		{"vanished child", "photos/gone", missing, filepath.SkipDir},
		{"vanished root", "photos", missing, missing},
		{"another error", "photos/gone", fs.ErrPermission, fs.ErrPermission},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := SkipVanished("photos", test.filename, test.err); !errors.Is(got, test.want) {
				t.Fatalf("SkipVanished = %v, want %v", got, test.want)
			}
		})
	}
}

type removeDirectoryContext struct {
	context.Context
	t         *testing.T
	directory string
	calls     int
}

func (ctx *removeDirectoryContext) Err() error {
	ctx.calls++
	if ctx.calls == 2 {
		if err := os.Remove(ctx.directory); err != nil {
			ctx.t.Fatal(err)
		}
	}
	return ctx.Context.Err()
}

func TestUpdateSkipsADirectoryRemovedBetweenListingAndRead(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "photos")
	gone := filepath.Join(source, "gone")
	if err := os.MkdirAll(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "kept.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := &removeDirectoryContext{
		Context: context.Background(), t: t, directory: gone,
	}
	result, err := Update(ctx, source, filepath.Join(root, "i.idx"), Options{})
	if err != nil {
		t.Fatalf("vanished directory failed the index: %v", err)
	}
	if len(result.Index.Data) != 1 || result.Index.Data[0].Filename != "kept.jpg" {
		t.Fatalf("index = %+v, want only kept.jpg", result.Index.Data)
	}
}

// A source directory that is a symlink indexes its target's files;
// filepath.WalkDir does not follow a symlinked root, so the walk yields
// nothing and the index comes back empty.
func TestSymlinkedSourceRootIndexesItsTargetFiles(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "a.jpg"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	result, err := Update(context.Background(), link, filepath.Join(root, "i.idx"), Options{Checksum: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Index.Data) != 1 || result.Index.Data[0].Filename != "a.jpg" {
		t.Fatalf("symlinked source root indexed %d entries, want a.jpg", len(result.Index.Data))
	}
	second, err := Update(context.Background(), link, filepath.Join(root, "i.idx"), Options{Checksum: true, Journal: "j"})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(second.Journal.Data.Adds) + len(second.Journal.Data.Removes); n != 0 {
		t.Fatalf("unchanged symlinked root reports %d adds/removes on the second update", n)
	}
}

// A file removed after the directory listing but before its lstat is skipped;
// the walk calls item.Info() lazily and fails the whole run on ENOENT.
// Options.Now runs once per listed entry, after that entry's stat, so the
// callback for a.jpg removes the already listed b.jpg deterministically.
func TestUpdateSkipsAFileRemovedBetweenListingAndStat(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "photos")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jpg", "b.jpg"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	removeOnFirstCall := func() time.Time {
		_ = os.Remove(filepath.Join(source, "b.jpg"))
		return time.Now()
	}
	result, err := Update(context.Background(), source, filepath.Join(root, "i.idx"), Options{Now: removeOnFirstCall})
	if err != nil {
		t.Fatalf("a file that vanished mid-walk failed the whole index: %v", err)
	}
	if len(result.Index.Data) != 1 || result.Index.Data[0].Filename != "a.jpg" {
		t.Fatalf("index after the vanish = %d entries, want only a.jpg", len(result.Index.Data))
	}
}

// A file removed after the walk but before its checksum is skipped; the
// checksum loop opens each file and fails the run on ENOENT. Options.Now
// runs once per walked entry and once more right before the checksum loop,
// so the third call removes b.jpg after the walk listed it.
func TestUpdateSkipsAFileRemovedBetweenWalkAndChecksum(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "photos")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jpg", "b.jpg"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	removeOnThirdCall := func() time.Time {
		calls++
		if calls == 3 {
			_ = os.Remove(filepath.Join(source, "b.jpg"))
		}
		return time.Now()
	}
	result, err := Update(context.Background(), source, filepath.Join(root, "i.idx"), Options{Checksum: true, Now: removeOnThirdCall})
	if err != nil {
		t.Fatalf("a file that vanished before its checksum failed the whole index: %v", err)
	}
	for _, entry := range result.Index.Data {
		if entry.Filename == "a.jpg" && entry.SHA1Sum != "" {
			return
		}
	}
	t.Fatalf("a.jpg is missing or has no checksum: %+v", result.Index.Data)
}

// The index and its journal follow the umask, so another user can read them.
func TestIndexFilePermissionsFollowUmask(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	root := t.TempDir()
	source := filepath.Join(root, "src")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "a.jpg"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "i.idx")
	if _, err := Update(context.Background(), source, indexFile, Options{Checksum: true, Journal: "j"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{indexFile, JournalFilename(indexFile, "j")} {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o644 {
			t.Errorf("%s mode = %v, want 0644 under umask 022", filepath.Base(name), info.Mode().Perm())
		}
	}
}

// A filename that is not valid UTF-8 round-trips through the index unchanged;
// json.Marshal stores it with U+FFFD, so the next walk sees a different name
// and reports the same file as one add and one remove on every update.
func TestInvalidUTF8FilenameIsStableAcrossUpdates(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "src")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "bad\xff.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "i.idx")
	if _, err := Update(context.Background(), source, indexFile, Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	second, err := Update(context.Background(), source, indexFile, Options{Checksum: true, Journal: "j"})
	if err != nil {
		t.Fatal(err)
	}
	names := func(entries []Entry) []string {
		result := []string{}
		for _, entry := range entries {
			result = append(result, entry.Filename)
		}
		return result
	}
	if n := len(second.Journal.Data.Adds) + len(second.Journal.Data.Removes); n != 0 {
		t.Fatalf("unchanged tree reports %d adds/removes on the second update: adds=%q removes=%q",
			n, names(second.Journal.Data.Adds), names(second.Journal.Data.Removes))
	}
}

func TestInvalidUTF8FilenameWarningUsesLogf(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "src")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "bad\xff.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var messages []string
	_, err := Update(context.Background(), source, filepath.Join(root, "i.idx"), Options{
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

// maxFilesize limits files only; the walk compares every entry's size,
// including a 4 KiB directory entry, so a 1K limit prunes the whole subtree.
func TestMaxFileSizeDoesNotPruneDirectories(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "src")
	if err := os.MkdirAll(filepath.Join(source, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "sub", "small.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Update(context.Background(), source, filepath.Join(root, "i.idx"), Options{MaxFileSize: "1K"})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range result.Index.Data {
		if entry.Filename == "sub/small.jpg" {
			return
		}
	}
	t.Fatalf("a 1-byte file was dropped under a 1K limit: %d entries", len(result.Index.Data))
}

// A symlink entry carries the link's own birthtime; statx is called with
// flags 0, which follows the link and reports the target's birthtime.
func TestSymlinkBirthtimeIsTheLinksOwn(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "t")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	link := filepath.Join(dir, "l")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	entry := statEntry("l", link, info, info.ModTime())
	if entry.BirthtimeMs < entry.CtimeMs-1 {
		t.Fatalf("symlink birthtime %.3f predates the link (ctime %.3f): statx followed the link", entry.BirthtimeMs, entry.CtimeMs)
	}
}

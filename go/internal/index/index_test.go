package index

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWriteMatchesPinnedNodeFileIndexV1(t *testing.T) {
	fixture, err := os.ReadFile("testdata/node-fileindex-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	stamp := "2026-10-11T12:13:14.000Z"
	index := File{
		Type: Type, Created: stamp, Base: "/fixture/photos",
		Data: []Entry{{
			Dev: 7, Mode: 33188, Nlink: 2, UID: 1000, GID: 1001, Blksize: 4096,
			Ino: 42, Size: 687, Blocks: 8,
			AtimeMs: 1700000000123.25, MtimeMs: 1700000001123.5,
			CtimeMs: 1700000002123.75, BirthtimeMs: 1700000003123.875,
			Created: stamp, Filename: "photo.jpg",
			SHA1Sum: "444180890f443f8653953d291a402a5878f390d0", SHA1SumDate: &stamp,
			IsFile: true, FileType: "f",
		}},
	}
	filename := filepath.Join(t.TempDir(), "index.json.gz")
	if err := Write(filename, index); err != nil {
		t.Fatal(err)
	}
	handle, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	actual, readErr := readJSONGzip(handle)
	closeErr := handle.Close()
	if readErr != nil || closeErr != nil {
		t.Fatalf("read=%v close=%v", readErr, closeErr)
	}
	if !bytes.Equal(actual, bytes.TrimSpace(fixture)) {
		t.Fatalf("Go file-index JSON differs from Node v22.23.2 fixture\nactual: %s\nfixture: %s", actual, fixture)
	}
	var object map[string]any
	if err := json.Unmarshal(actual, &object); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateChecksumsRealJPEGCorpusFixture(t *testing.T) {
	media, err := os.ReadFile(filepath.Join("..", "..", "parity", "fixtures", "photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(media) < 3 || !bytes.Equal(media[:3], []byte{0xff, 0xd8, 0xff}) {
		t.Fatal("pinned corpus fixture is not a JPEG")
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "photo.jpg"), media, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Update(context.Background(), directory, filepath.Join(t.TempDir(), "index.idx"), Options{
		Checksum: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Index.Data) != 1 || result.Index.Data[0].SHA1Sum != "88f4a507d88c84411c6f59d4bb619b3f7db756ac" {
		t.Fatalf("real media entry = %+v", result.Index.Data)
	}
}

func TestUpdateCreatesStableChecksumsAndIncrementalChanges(t *testing.T) {
	dir := t.TempDir()
	indexFile := filepath.Join(t.TempDir(), "photos.idx")
	writeFixture(t, filepath.Join(dir, "2024", "b.jpg"), "beta")
	writeFixture(t, filepath.Join(dir, "2024", "a.jpg"), "alpha")
	clock := func() time.Time {
		return time.Date(2026, 10, 11, 12, 13, 14, 0, time.UTC)
	}
	result, err := Update(context.Background(), dir, indexFile, Options{
		Checksum: true, Matcher: "size", Now: clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Index.Data) != 3 {
		t.Fatalf("entries = %d", len(result.Index.Data))
	}
	wantNames := []string{"2024", "2024/a.jpg", "2024/b.jpg"}
	gotNames := []string{}
	for _, entry := range result.Index.Data {
		gotNames = append(gotNames, entry.Filename)
		if entry.IsFile {
			data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(entry.Filename)))
			if err != nil {
				t.Fatal(err)
			}
			digest := sha1.Sum(data)
			if entry.SHA1Sum != hex.EncodeToString(digest[:]) {
				t.Errorf("%s checksum = %s", entry.Filename, entry.SHA1Sum)
			}
		}
	}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("names = %v", gotNames)
	}
	created := result.Index.Created

	unchanged, err := Update(context.Background(), dir, indexFile, Options{
		Checksum: true, Matcher: "size", Now: clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Index.Created != created {
		t.Fatalf("unchanged index was republished: %s", unchanged.Index.Created)
	}

	if err := os.WriteFile(filepath.Join(dir, "2024", "a.jpg"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "2024", "b.jpg")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(dir, "2024", "c.jpg"), "new")
	updated, err := Update(context.Background(), dir, indexFile, Options{
		Checksum: true, Matcher: "size", Now: clock,
	})
	if err != nil {
		t.Fatal(err)
	}
	gotNames = gotNames[:0]
	for _, entry := range updated.Index.Data {
		gotNames = append(gotNames, entry.Filename)
	}
	if want := []string{"2024", "2024/a.jpg", "2024/c.jpg"}; !reflect.DeepEqual(gotNames, want) {
		t.Fatalf("updated names = %v", gotNames)
	}
}

func TestJournalApplyRejectsAnotherIndexAndPreservesInputs(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(t.TempDir(), "first.idx")
	second := filepath.Join(t.TempDir(), "second.idx")
	writeFixture(t, filepath.Join(dir, "one.jpg"), "one")
	options := Options{Checksum: true, Matcher: "size", Journal: "batch"}
	result, err := Update(context.Background(), dir, first, options)
	if err != nil {
		t.Fatal(err)
	}
	if result.Journal == nil {
		t.Fatal("journal is nil")
	}
	if _, err := ApplyJournal(first, "batch", false, false); err != nil {
		t.Fatal(err)
	}
	index, _, err := Read(first)
	if err != nil {
		t.Fatal(err)
	}
	if len(index.Data) != 1 || index.Data[0].Filename != "one.jpg" {
		t.Fatalf("data = %+v", index.Data)
	}

	writeFixture(t, filepath.Join(dir, "two.jpg"), "two")
	if _, err := Update(context.Background(), dir, first, options); err != nil {
		t.Fatal(err)
	}
	journalFile := JournalFilename(first, "batch")
	otherJournal := JournalFilename(second, "batch")
	data, err := os.ReadFile(journalFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherJournal, data, 0o644); err != nil {
		t.Fatal(err)
	}
	other := File{Type: Type, Created: "different", Base: dir, Data: []Entry{}}
	if err := Write(second, other); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyJournal(second, "batch", false, false); err == nil {
		t.Fatal("foreign journal applied")
	}
	after, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, before) {
		t.Fatal("failed apply changed the index")
	}
	if _, err := os.Stat(otherJournal); err != nil {
		t.Fatal("failed apply removed the journal")
	}
}

func TestJournalPublishesAndReplaysAffectedSidecars(t *testing.T) {
	directory := t.TempDir()
	indexFilename := filepath.Join(t.TempDir(), "photos.idx")
	writeFixture(t, filepath.Join(directory, "photo.jpg"), "primary image")
	writeFixture(t, filepath.Join(directory, "photo.jpg.xmp"), "xmp")
	if _, err := Update(context.Background(), directory, indexFilename, Options{
		Checksum: true, Matcher: "size",
	}); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(directory, "photo.jpg.xmp"), "changed xmp")
	if _, err := Update(context.Background(), directory, indexFilename, Options{
		Checksum: true, Matcher: "size", Journal: "sidecar",
	}); err != nil {
		t.Fatal(err)
	}
	journal, err := ReadJournal(indexFilename, "sidecar")
	if err != nil {
		t.Fatal(err)
	}
	changed := make([]string, len(journal.Data.Changes))
	for index, entry := range journal.Data.Changes {
		changed[index] = entry.Filename
	}
	if want := []string{"photo.jpg", "photo.jpg.xmp"}; !reflect.DeepEqual(changed, want) {
		t.Fatalf("journal changes = %v, want %v", changed, want)
	}
	applied, err := ApplyJournal(indexFilename, "sidecar", false, false)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(applied.Data))
	for index, entry := range applied.Data {
		names[index] = entry.Filename
	}
	if want := []string{"photo.jpg", "photo.jpg.xmp"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("replayed entries = %v, want %v", names, want)
	}
}

func TestUpdateHonorsExcludesMarkerLimitsAndCancellation(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "keep.jpg"), "keep")
	writeFixture(t, filepath.Join(dir, "skip.tmp"), "skip")
	writeFixture(t, filepath.Join(dir, "private", ".galleryignore"), "")
	writeFixture(t, filepath.Join(dir, "private", "hidden.jpg"), "hidden")
	result, err := Update(context.Background(), dir, filepath.Join(t.TempDir(), "index.idx"), Options{
		Excludes: []string{"*.tmp"}, ExcludeIfPresent: ".galleryignore",
		AddLimits: "1,1,1,1", Matcher: "size",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.LimitExceeded || len(result.Index.Data) != 1 || result.Index.Data[0].Filename != "keep.jpg" {
		t.Fatalf("result = %+v", result)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Update(ctx, dir, filepath.Join(t.TempDir(), "cancel.idx"), Options{}); err == nil {
		t.Fatal("cancelled update succeeded")
	}
}

func TestGitignorePatternsMarkerAndSymlinkBoundary(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, filepath.Join(dir, "keep.tmp"), "keep")
	writeFixture(t, filepath.Join(dir, "drop.tmp"), "drop")
	writeFixture(t, filepath.Join(dir, "root.txt"), "root")
	writeFixture(t, filepath.Join(dir, "nested", "root.txt"), "nested")
	writeFixture(t, filepath.Join(dir, "private", ".galleryignore"), "")
	writeFixture(t, filepath.Join(dir, "private", "hidden.jpg"), "hidden")
	outside := t.TempDir()
	writeFixture(t, filepath.Join(outside, "outside.jpg"), "outside")
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	excludes := filepath.Join(t.TempDir(), ".gitignore")
	if err := os.WriteFile(excludes, []byte("# comment\n*.tmp\n!keep.tmp\n/root.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Update(context.Background(), dir, filepath.Join(t.TempDir(), "index.idx"), Options{
		ExcludeFromFile: excludes, ExcludeIfPresent: ".galleryignore", AddLimits: "100,100,1,100",
	})
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(result.Index.Data))
	for _, entry := range result.Index.Data {
		names = append(names, entry.Filename)
	}
	want := []string{"private", "private/.galleryignore", "nested", "nested/root.txt", "escape", "keep.tmp"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("entries = %v, want %v", names, want)
	}
	for _, name := range names {
		if strings.Contains(name, "outside.jpg") || strings.Contains(name, "hidden.jpg") {
			t.Fatalf("walk escaped a boundary: %v", names)
		}
	}
}

func TestGitignoreNegationDoesNotImplicitlyIncludeDescendants(t *testing.T) {
	parentOnly, err := newIgnoreMatcher([]string{"**", "!/kept"})
	if err != nil {
		t.Fatal(err)
	}
	if parentOnly.excluded("kept", true) || !parentOnly.excluded("kept/hidden.jpg", false) {
		t.Fatal("parent negation implicitly included its descendants")
	}
	withChildren, err := newIgnoreMatcher([]string{"**", "!/kept", "!/kept/**"})
	if err != nil {
		t.Fatal(err)
	}
	if withChildren.excluded("kept/visible.jpg", false) {
		t.Fatal("explicit descendant negation did not include the file")
	}
}

func TestReadRejectsCorruptGzipTailAndOfflineUpdatePreservesIndex(t *testing.T) {
	directory := t.TempDir()
	writeFixture(t, filepath.Join(directory, "photo.jpg"), "photo")
	indexFilename := filepath.Join(t.TempDir(), "index.idx")
	if _, err := Update(context.Background(), directory, indexFilename, Options{}); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(indexFilename)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(directory, directory+".offline"); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(context.Background(), directory, indexFilename, Options{}); err == nil {
		t.Fatal("offline source update succeeded")
	}
	after, err := os.ReadFile(indexFilename)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, original) {
		t.Fatal("offline source failure changed the published index")
	}
	corrupt := append([]byte(nil), original...)
	corrupt[len(corrupt)-1] ^= 0xff
	if err := os.WriteFile(indexFilename, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(indexFilename); err == nil {
		t.Fatal("corrupt gzip tail was accepted")
	}
	journalID := "corrupt"
	journalFilename := JournalFilename(indexFilename, journalID)
	if err := writeJSONGzip(journalFilename, Journal{
		Type: JournalType, Created: "2026-10-11T00:00:00.000Z",
		Base: directory, IndexCreated: "2026-10-11T00:00:00.000Z",
		Data: Changes{Adds: []Entry{}, Changes: []Entry{}, Removes: []Entry{}},
	}); err != nil {
		t.Fatal(err)
	}
	journalData, err := os.ReadFile(journalFilename)
	if err != nil {
		t.Fatal(err)
	}
	journalData[len(journalData)-1] ^= 0xff
	if err := os.WriteFile(journalFilename, journalData, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournal(indexFilename, journalID); err == nil {
		t.Fatal("journal with a corrupt gzip tail was accepted")
	}
}

func TestStatsReadsPublishedIndex(t *testing.T) {
	dir := t.TempDir()
	indexFile := filepath.Join(t.TempDir(), "index.idx")
	writeFixture(t, filepath.Join(dir, "a.jpg"), "1234")
	writeFixture(t, filepath.Join(dir, "b.bin"), "12")
	if _, err := Update(context.Background(), dir, indexFile, Options{}); err != nil {
		t.Fatal(err)
	}
	stats, err := ReadStats(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Files != 2 || stats.TotalSize != 6 || stats.FileTypes["image"].Count != 1 ||
		stats.FileTypes["unknown"].Count != 1 {
		t.Fatalf("stats = %+v", stats)
	}
}

func writeFixture(t *testing.T, filename, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

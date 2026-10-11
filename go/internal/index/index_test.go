package index

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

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

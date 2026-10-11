package storage

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestGetStoragePathsMatchesNodeSubstrAndJoin(t *testing.T) {
	cases := []struct {
		sha1sum string
		want    StoragePaths
	}{
		{"", StoragePaths{Dir: ".", Prefix: ""}},
		{"a", StoragePaths{Dir: "a", Prefix: ""}},
		{"abc", StoragePaths{Dir: "ab/c", Prefix: ""}},
		{"abcdef", StoragePaths{Dir: "ab/cd", Prefix: "ef"}},
		{"/abc", StoragePaths{Dir: "/a/bc", Prefix: ""}},
		{"🌌abc", StoragePaths{Dir: "🌌/ab", Prefix: "c"}},
		{"a/b/c", StoragePaths{Dir: "a/b/", Prefix: "c"}},
	}
	for _, test := range cases {
		t.Run(test.sha1sum, func(t *testing.T) {
			if got := GetStoragePaths(test.sha1sum); got != test.want {
				t.Fatalf("GetStoragePaths(%q) = %#v, want %#v", test.sha1sum, got, test.want)
			}
		})
	}
}

func TestGetMetaKeyNameMatchesNodePathAndRegexes(t *testing.T) {
	cases := map[string]string{
		"":                          "root",
		"/":                         "root",
		"foo":                       "foo",
		"abc-preview-image.json":    "previewImage",
		"ef/84/abcd-foo-bar.json":   "fooBar",
		"ABC-foo.JSON":              "ABCFoo",
		"deadbeef-.json":            "root",
		"a-b-c.json.gz":             "bC.json",
		"a.b-c":                     "a.bC",
		"\\win\\ab-meta.json":       "\\win\\abMeta",
		".json":                     "root",
		"abcd-hello-über-data.json": "hello-überData",
	}
	for filename, want := range cases {
		if got := GetMetaKeyName(filename); got != want {
			t.Errorf("GetMetaKeyName(%q) = %q, want %q", filename, got, want)
		}
	}
}

func TestMetadataPreservesJavaScriptPropertyOrder(t *testing.T) {
	var metadata Metadata
	if err := json.Unmarshal([]byte(`{"10":"ten","2":"two","b":1,"a":2,"b":3,"01":4}`), &metadata); err != nil {
		t.Fatal(err)
	}
	if want := []string{"2", "10", "b", "a", "01"}; !reflect.DeepEqual(metadata.Names(), want) {
		t.Fatalf("names = %v, want %v", metadata.Names(), want)
	}
	encoded, err := metadata.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"2":"two","10":"ten","b":3,"a":2,"01":4}`
	if string(encoded) != want {
		t.Fatalf("metadata JSON = %s, want %s", encoded, want)
	}
}

func TestMetadataRejectsPrototypeMutation(t *testing.T) {
	metadata := NewMetadata()
	if err := metadata.Set("__proto__", json.RawMessage(`{"polluted":true}`)); !errors.Is(err, ErrUnsafeMetadataKey) {
		t.Fatalf("Set error = %v, want %v", err, ErrUnsafeMetadataKey)
	}
	if err := json.Unmarshal([]byte(`{"__proto__":{"polluted":true}}`), &metadata); !errors.Is(err, ErrUnsafeMetadataKey) {
		t.Fatalf("UnmarshalJSON error = %v, want %v", err, ErrUnsafeMetadataKey)
	}
}

func TestEntryCacheNamesMatchProductionOracle(t *testing.T) {
	entry := Entry{IndexName: "idx", Filename: "dir/photo.jpg"}
	if got := GetEntryFilesCacheKey(entry); got != "idx:dir" {
		t.Fatalf("key = %q", got)
	}
	const wantID = "65dc80f1b736aaf13b0c6af63b410415bef1e3a3"
	if got := GetEntryFilesCacheID(entry); got != wantID {
		t.Fatalf("id = %q, want %q", got, wantID)
	}
	const wantFile = "65/dc/80f1b736aaf13b0c6af63b410415bef1e3a3-meta.cache"
	if got := GetEntryFilesCacheFilename(entry); got != wantFile {
		t.Fatalf("filename = %q, want %q", got, wantFile)
	}
}

func TestEntryFilesCacheRoundTripMatchesProductionJSON(t *testing.T) {
	root := newStorageTestRoot(t)
	filename := "entry.cache"
	fullFilename := filepath.Join(root, filename)
	t.Cleanup(func() {
		removeStorageTestPath(t, fullFilename)
		removeStorageTestPath(t, root)
	})
	fixed := func() time.Time {
		return time.Date(2026, 8, 2, 3, 4, 5, 678000000, time.UTC)
	}
	metadata := NewMetadata()
	if err := metadata.Set("z", json.RawMessage(`1`)); err != nil {
		t.Fatal(err)
	}
	if err := metadata.Set("a", json.RawMessage(`"x"`)); err != nil {
		t.Fatal(err)
	}
	entries := []Entry{
		{
			SHA1Sum: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Files:   []string{"aa/aa/x.json"}, Meta: metadata,
		},
		{
			SHA1Sum: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			Files:   []string{}, Meta: NewMetadata(),
		},
	}
	update, err := UpdateEntryFilesCache(root, filename, entries, fixed)
	if err != nil {
		t.Fatal(err)
	}
	if !update.Written() {
		t.Fatal("nonempty update did not write")
	}
	compressed, err := os.ReadFile(fullFilename)
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{0x1f, 0x8b, 0x08, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x03}; !bytes.Equal(compressed[:10], want) {
		t.Fatalf("gzip header = %x, want %x", compressed[:10], want)
	}
	data := gunzipStorageTest(t, compressed)
	const want = `{"type":"entryFilesCache","version":1,` +
		`"created":"2026-08-02T03:04:05.678Z","entries":{` +
		`"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":{` +
		`"files":["aa/aa/x.json"],"meta":{"z":1,"a":"x"}},` +
		`"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb":{` +
		`"files":[],"meta":{}}}}`
	if string(data) != want {
		t.Fatalf("cache JSON = %s, want %s", data, want)
	}
	cache, err := ReadEntryFilesCache(root, filename)
	if err != nil {
		t.Fatal(err)
	}
	if got := cache.Entries.Keys(); !reflect.DeepEqual(got, []string{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	}) {
		t.Fatalf("cache keys = %v", got)
	}
}

func TestEmptyEntryCacheUpdateDoesNotTouchStorage(t *testing.T) {
	root := newStorageTestRoot(t)
	t.Cleanup(func() { removeStorageTestPath(t, root) })
	update, err := UpdateEntryFilesCache(root, "empty.cache", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if update.Written() || update.Entries == nil || len(update.Entries) != 0 {
		t.Fatalf("empty update = %#v", update)
	}
	if _, err := os.Stat(filepath.Join(root, "empty.cache")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty cache stat error = %v", err)
	}
}

func TestStoragePathsCannotEscapeOrTraverseSymlinks(t *testing.T) {
	root := newStorageTestRoot(t)
	outside := newStorageTestRoot(t)
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		removeStorageTestPath(t, link)
		removeStorageTestPath(t, root)
		removeStorageTestPath(t, outside)
	})
	for _, filename := range []string{"../escape", "/absolute"} {
		if _, err := resolveStoragePath(root, filename); !errors.Is(err, ErrStoragePathEscape) {
			t.Errorf("resolveStoragePath(%q) error = %v", filename, err)
		}
	}
	if _, err := resolveStoragePath(root, "link/file"); !errors.Is(err, ErrStorageSymlink) {
		t.Fatalf("symlink error = %v, want %v", err, ErrStorageSymlink)
	}
}

func TestMediaCacheNamesMatchProductionOracle(t *testing.T) {
	media, err := NewMedia([]byte(`{"files":[{"indexName":"idx","filename":"dir/photo.jpg"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	key, err := GetMediaCacheKey(media)
	if err != nil {
		t.Fatal(err)
	}
	if key != "idx:dir" {
		t.Fatalf("key = %q", key)
	}
	const wantID = "65dc80f1b736aaf13b0c6af63b410415bef1e3a3"
	if id, err := GetMediaCacheID(media); err != nil || id != wantID {
		t.Fatalf("id = %q, error = %v", id, err)
	}
	const wantFile = "65/dc/80f1b736aaf13b0c6af63b410415bef1e3a3-media.cache"
	if filename, err := GetMediaCacheFilename(media); err != nil || filename != wantFile {
		t.Fatalf("filename = %q, error = %v", filename, err)
	}
	empty, err := NewMedia([]byte(`{"files":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := GetMediaCacheKey(empty); !errors.Is(err, ErrMediaFilesMissing) {
		t.Fatalf("empty media error = %v", err)
	}
	missingIndex, err := NewMedia([]byte(`{"files":[{"filename":"dir/photo.jpg"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if key, err := GetMediaCacheKey(missingIndex); err != nil || key != "undefined:dir" {
		t.Fatalf("missing-index key = %q, error = %v", key, err)
	}
}

func TestMediaCacheRoundTripMatchesProductionJSON(t *testing.T) {
	root := newStorageTestRoot(t)
	filename := "media.cache"
	fullFilename := filepath.Join(root, filename)
	t.Cleanup(func() {
		removeStorageTestPath(t, fullFilename)
		removeStorageTestPath(t, root)
	})
	fixed := func() time.Time {
		return time.Date(2026, 8, 2, 3, 4, 5, 678000000, time.UTC)
	}
	media, err := NewMedia([]byte(
		`{"id":"m1","files":[{"index":"idx",` +
			`"indexName":"idx","filename":"dir/a.jpg"}],"z":1,"a":2}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	cache, err := UpdateMediaCache(root, filename, []*Media{media}, fixed)
	if err != nil {
		t.Fatal(err)
	}
	if cache.Type != "home-galler/mediaCache@1.0" {
		t.Fatalf("cache type = %q", cache.Type)
	}
	compressed, err := os.ReadFile(fullFilename)
	if err != nil {
		t.Fatal(err)
	}
	data := gunzipStorageTest(t, compressed)
	const want = `{"type":"home-galler/mediaCache@1.0",` +
		`"created":"2026-08-02T03:04:05.678Z","data":{` +
		`"idx:dir/a.jpg":{"id":"m1","files":[{"index":"idx",` +
		`"indexName":"idx","filename":"dir/a.jpg"}],"z":1,"a":2}}}`
	if string(data) != want {
		t.Fatalf("cache JSON = %s, want %s", data, want)
	}
	read, err := ReadOrCreateMediaCache(root, filename, fixed)
	if err != nil {
		t.Fatal(err)
	}
	if got := read.Data.Keys(); !reflect.DeepEqual(got, []string{"idx:dir/a.jpg"}) {
		t.Fatalf("media cache keys = %v", got)
	}
}

func TestEmptyMediaCacheUpdateDoesNotTouchStorage(t *testing.T) {
	root := newStorageTestRoot(t)
	t.Cleanup(func() { removeStorageTestPath(t, root) })
	fixed := func() time.Time {
		return time.Date(2026, 8, 2, 3, 4, 5, 678000000, time.UTC)
	}
	cache, err := UpdateMediaCache(root, "empty.cache", nil, fixed)
	if err != nil {
		t.Fatal(err)
	}
	if cache.Type != "home-galler/mediaCache@1.0" || len(cache.Data.Keys()) != 0 {
		t.Fatalf("empty cache = %#v", cache)
	}
	if _, err := os.Stat(filepath.Join(root, "empty.cache")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty cache stat error = %v", err)
	}
}

func TestMediaCacheRejectsIncompatibleType(t *testing.T) {
	root := newStorageTestRoot(t)
	filename := "bad.cache"
	fullFilename := filepath.Join(root, filename)
	t.Cleanup(func() {
		removeStorageTestPath(t, fullFilename)
		removeStorageTestPath(t, root)
	})
	if err := writeJSONGzipFile(fullFilename, []byte(`{"type":"wrong@1.0","created":"now","data":{}}`)); err != nil {
		t.Fatal(err)
	}
	_, err := ReadOrCreateMediaCache(root, filename, nil)
	if err == nil || err.Error() != "Incompatible data type wrong@1.0. Expected home-galler/mediaCache@1.0" {
		t.Fatalf("compatibility error = %v", err)
	}
}

func TestStorageFileWriteReadAndEntryDiscovery(t *testing.T) {
	root := newStorageTestRoot(t)
	const sha1sum = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	paths := GetStoragePaths(sha1sum)
	jsonFilename := nodePathJoin(paths.Dir, paths.Prefix+"-preview-image.json")
	imageFilename := nodePathJoin(paths.Dir, paths.Prefix+"-preview.jpg")
	fullJSON := filepath.Join(root, jsonFilename)
	fullImage := filepath.Join(root, imageFilename)
	t.Cleanup(func() {
		removeStorageTestPath(t, fullImage)
		removeStorageTestPath(t, fullJSON)
		removeStorageTestPath(t, filepath.Join(root, paths.Dir))
		removeStorageTestPath(t, filepath.Join(root, paths.Dir[:2]))
		removeStorageTestPath(t, root)
	})
	entry := Entry{
		IndexName: "idx", Filename: "photos/a.jpg", SHA1Sum: sha1sum,
		Files: []string{}, Meta: NewMetadata(),
	}
	if err := WriteStorageFile(
		&entry, root, jsonFilename, []byte(`{"width":42,"label":"café"}`),
	); err != nil {
		t.Fatal(err)
	}
	if err := WriteStorageFile(
		&entry, root, imageFilename, []byte{0x00, 0xff, 0x42},
	); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(entry.Files, []string{jsonFilename, imageFilename}) {
		t.Fatalf("entry files = %v", entry.Files)
	}
	if value, ok := entry.Meta.Get("previewImage"); !ok || string(value) != `{"width":42,"label":"café"}` {
		t.Fatalf("preview metadata = %s, found = %v", value, ok)
	}
	if data, err := ReadStorageFile(root, imageFilename); err != nil || !bytes.Equal(data, []byte{0x00, 0xff, 0x42}) {
		t.Fatalf("ReadStorageFile = %x, error = %v", data, err)
	}
	discovered, err := ReadEntryFiles(entry, root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(discovered.Files, []string{jsonFilename, imageFilename}) {
		t.Fatalf("discovered files = %v", discovered.Files)
	}
	if value, ok := discovered.Meta.Get("previewImage"); !ok || string(value) != `{"width":42,"label":"café"}` {
		t.Fatalf("discovered metadata = %s, found = %v", value, ok)
	}
}

func TestWriteStorageFileValidatesJSONBeforePersistence(t *testing.T) {
	root := newStorageTestRoot(t)
	t.Cleanup(func() { removeStorageTestPath(t, root) })
	entry := Entry{Files: []string{}, Meta: NewMetadata()}
	filename := "aa/aa/value.json"
	err := WriteStorageFile(&entry, root, filename, []byte(`{"broken":`))
	if err == nil {
		t.Fatal("invalid JSON write succeeded")
	}
	if len(entry.Files) != 0 || len(entry.Meta.Names()) != 0 {
		t.Fatalf("invalid write mutated entry: %#v", entry)
	}
	if _, err := os.Stat(filepath.Join(root, filename)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid output stat error = %v", err)
	}
}

func TestReadEntryFilesReturnsCorruptMetadataError(t *testing.T) {
	root := newStorageTestRoot(t)
	const sha1sum = "cccccccccccccccccccccccccccccccccccccccc"
	paths := GetStoragePaths(sha1sum)
	filename := nodePathJoin(paths.Dir, paths.Prefix+"-bad.json")
	fullFilename := filepath.Join(root, filename)
	if err := os.MkdirAll(filepath.Dir(fullFilename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullFilename, []byte(`{"broken":`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		removeStorageTestPath(t, fullFilename)
		removeStorageTestPath(t, filepath.Join(root, paths.Dir))
		removeStorageTestPath(t, filepath.Join(root, paths.Dir[:2]))
		removeStorageTestPath(t, root)
	})
	_, err := ReadEntryFiles(Entry{SHA1Sum: sha1sum}, root)
	if err == nil || !strings.Contains(err.Error(), "parse metadata") {
		t.Fatalf("corrupt metadata error = %v", err)
	}
}

func TestCachedEntryFilesUsesCacheAndFallsBackOnlyWhenMissing(t *testing.T) {
	root := newStorageTestRoot(t)
	const sha1sum = "dddddddddddddddddddddddddddddddddddddddd"
	entry := Entry{
		IndexName: "idx", Filename: "photos/d.jpg", SHA1Sum: sha1sum,
		Files: []string{}, Meta: NewMetadata(),
	}
	storagePaths := GetStoragePaths(sha1sum)
	storageFilename := nodePathJoin(
		storagePaths.Dir, storagePaths.Prefix+"-meta.json",
	)
	if err := WriteStorageFile(
		&entry, root, storageFilename, []byte(`{"source":"disk"}`),
	); err != nil {
		t.Fatal(err)
	}
	cacheMeta := NewMetadata()
	if err := cacheMeta.Set("meta", json.RawMessage(`{"source":"cache"}`)); err != nil {
		t.Fatal(err)
	}
	cacheEntry := entry
	cacheEntry.Files = []string{"cached-file"}
	cacheEntry.Meta = cacheMeta
	cacheFilename := GetEntryFilesCacheFilename(entry)
	if _, err := UpdateEntryFilesCache(
		root, cacheFilename, []Entry{cacheEntry}, nil,
	); err != nil {
		t.Fatal(err)
	}
	cachePaths := GetStoragePaths(GetEntryFilesCacheID(entry))
	fullStorage := filepath.Join(root, storageFilename)
	fullCache := filepath.Join(root, cacheFilename)
	t.Cleanup(func() {
		removeStorageTestPath(t, fullCache)
		removeStorageTestPath(t, fullStorage)
		removeStorageTestPath(t, filepath.Join(root, cachePaths.Dir))
		removeStorageTestPath(t, filepath.Join(root, cachePaths.Dir[:2]))
		removeStorageTestPath(t, filepath.Join(root, storagePaths.Dir))
		removeStorageTestPath(t, filepath.Join(root, storagePaths.Dir[:2]))
		removeStorageTestPath(t, root)
	})
	reader := NewCachedEntryFilesReader(root, 2)
	got, err := reader.Read(entry)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Files, []string{"cached-file"}) {
		t.Fatalf("cached files = %v", got.Files)
	}
	reader.Clear()
	removeStorageTestPath(t, fullCache)
	got, err = reader.Read(entry)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Files, []string{storageFilename}) {
		t.Fatalf("fallback files = %v", got.Files)
	}
}

func TestCachedEntryFilesReturnsCorruptCacheError(t *testing.T) {
	root := newStorageTestRoot(t)
	entry := Entry{
		IndexName: "idx", Filename: "photos/e.jpg",
		SHA1Sum: "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
	}
	cacheFilename := GetEntryFilesCacheFilename(entry)
	fullCache := filepath.Join(root, cacheFilename)
	if err := os.MkdirAll(filepath.Dir(fullCache), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullCache, []byte("not gzip"), 0o644); err != nil {
		t.Fatal(err)
	}
	cachePaths := GetStoragePaths(GetEntryFilesCacheID(entry))
	t.Cleanup(func() {
		removeStorageTestPath(t, fullCache)
		removeStorageTestPath(t, filepath.Join(root, cachePaths.Dir))
		removeStorageTestPath(t, filepath.Join(root, cachePaths.Dir[:2]))
		removeStorageTestPath(t, root)
	})
	_, err := NewCachedEntryFilesReader(root, 2).Read(entry)
	if err == nil || !strings.Contains(err.Error(), "read entry files cache") {
		t.Fatalf("corrupt cache error = %v", err)
	}
}

func TestPurgeOrphanFilesMatchesDepthAndIDContracts(t *testing.T) {
	for _, dryRun := range []bool{true, false} {
		t.Run(fmt.Sprintf("dryRun=%v", dryRun), func(t *testing.T) {
			base := newStorageTestRoot(t)
			fixture := newPurgeFixture(t, base)
			const validDatabaseID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			const orphanID = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
			const validIndexID = "cccccccccccccccccccccccccccccccccccccccc"
			databaseFile := fixture.writeGzip(
				"database.json.gz",
				[]byte(`{"data":[{"files":[{"id":"`+validDatabaseID+`","index":"idx","filename":"photos/a.jpg"}]}]}`),
			)
			indexFile := fixture.writeGzip(
				"index.json.gz",
				[]byte(`{"data":[{"sha1sum":"`+validIndexID+`"},{"sha1sum":""}]}`),
			)
			fixture.writeStorageID(validDatabaseID, "preview.jpg", []byte("valid"))
			orphanFile := fixture.writeStorageID(orphanID, "preview.jpg", []byte("orphan"))
			fixture.writeStorageID(validIndexID, "preview.jpg", []byte("index"))
			cacheEntry := Entry{IndexName: "idx", Filename: "photos/a.jpg"}
			cacheID := GetEntryFilesCacheID(cacheEntry)
			fixture.writeStorageID(cacheID, "meta.cache", []byte("entry-cache"))
			fixture.writeStorageID(cacheID, "media.cache", []byte("media-cache"))
			fixture.writeRelative(
				nodePathJoin(GetStoragePaths(validDatabaseID).Dir, "notes.txt"),
				[]byte("not a storage file"),
			)
			fixture.writeRelative("root.txt", []byte("ignored at root"))
			fixture.writeRelative(
				nodePathJoin(
					GetStoragePaths(validDatabaseID).Dir,
					"deep",
					GetStoragePaths(orphanID).Prefix+"-deep.jpg",
				),
				[]byte("ignored below max depth"),
			)
			originalFiles := make(map[string][]byte, len(fixture.files))
			for _, filename := range fixture.files {
				data, err := os.ReadFile(filename)
				if err != nil {
					t.Fatal(err)
				}
				originalFiles[filename] = data
			}

			stats, err := PurgeOrphanFiles(PurgeOptions{
				StorageDir: fixture.storageDir, DatabaseFile: databaseFile,
				FileIndexFiles: []string{indexFile}, DryRun: dryRun,
			})
			if err != nil {
				t.Fatal(err)
			}
			if stats.Files != 6 || stats.RemovedFiles != 1 || stats.Directories != 9 {
				t.Fatalf("purge stats = %#v", stats)
			}
			_, statErr := os.Stat(orphanFile)
			if dryRun && statErr != nil {
				t.Fatalf("dry-run removed orphan: %v", statErr)
			}
			if !dryRun && !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("orphan stat error = %v", statErr)
			}
			for filename, expected := range originalFiles {
				if !dryRun && filename == orphanFile {
					continue
				}
				actual, err := os.ReadFile(filename)
				if err != nil || !bytes.Equal(actual, expected) {
					t.Errorf("purge changed retained file %s: %v", filename, err)
				}
			}
		})
	}
}

func TestPurgeRejectsStorageSymlink(t *testing.T) {
	base := newStorageTestRoot(t)
	fixture := newPurgeFixture(t, base)
	databaseFile := fixture.writeGzip("database.json.gz", []byte(`{"data":[]}`))
	outside := newStorageTestRoot(t)
	link := filepath.Join(fixture.storageDir, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		removeStorageTestPath(t, link)
		removeStorageTestPath(t, outside)
	})
	_, err := PurgeOrphanFiles(PurgeOptions{
		StorageDir:   fixture.storageDir,
		DatabaseFile: databaseFile,
	})
	if !errors.Is(err, ErrStorageSymlink) {
		t.Fatalf("purge symlink error = %v", err)
	}
}

type purgeFixture struct {
	t          *testing.T
	base       string
	storageDir string
	files      []string
	dirs       map[string]bool
}

func newPurgeFixture(t *testing.T, base string) *purgeFixture {
	t.Helper()
	storageDir := filepath.Join(base, "storage")
	if err := os.Mkdir(storageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := &purgeFixture{
		t: t, base: base, storageDir: storageDir,
		dirs: map[string]bool{storageDir: true},
	}
	t.Cleanup(fixture.cleanup)
	return fixture
}

func (fixture *purgeFixture) writeGzip(name string, data []byte) string {
	fixture.t.Helper()
	filename := filepath.Join(fixture.base, name)
	if err := writeJSONGzipFile(filename, data); err != nil {
		fixture.t.Fatal(err)
	}
	fixture.files = append(fixture.files, filename)
	return filename
}

func (fixture *purgeFixture) writeStorageID(
	id, suffix string,
	data []byte,
) string {
	fixture.t.Helper()
	paths := GetStoragePaths(id)
	return fixture.writeRelative(
		nodePathJoin(paths.Dir, paths.Prefix+"-"+suffix),
		data,
	)
}

func (fixture *purgeFixture) writeRelative(name string, data []byte) string {
	fixture.t.Helper()
	filename := filepath.Join(fixture.storageDir, name)
	directory := filepath.Dir(filename)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		fixture.t.Fatal(err)
	}
	for current := directory; current != fixture.base; current = filepath.Dir(current) {
		fixture.dirs[current] = true
	}
	if err := os.WriteFile(filename, data, 0o644); err != nil {
		fixture.t.Fatal(err)
	}
	fixture.files = append(fixture.files, filename)
	return filename
}

func (fixture *purgeFixture) cleanup() {
	fixture.t.Helper()
	for _, filename := range fixture.files {
		removeStorageTestPath(fixture.t, filename)
	}
	directories := make([]string, 0, len(fixture.dirs))
	for directory := range fixture.dirs {
		directories = append(directories, directory)
	}
	sort.Slice(directories, func(left, right int) bool {
		return len(directories[left]) > len(directories[right])
	})
	for _, directory := range directories {
		removeStorageTestPath(fixture.t, directory)
	}
	removeStorageTestPath(fixture.t, fixture.base)
}

func newStorageTestRoot(t *testing.T) string {
	t.Helper()
	if err := os.Mkdir("tmp", 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp("tmp", fmt.Sprintf("storage-%d-", os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func removeStorageTestPath(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("remove %s: %v", path, err)
	}
}

func gunzipStorageTest(t *testing.T, data []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	result, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	return result
}

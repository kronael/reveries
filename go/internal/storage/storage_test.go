package storage

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/common"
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
	metadata := NewMetadata()
	for _, entry := range []struct {
		name  string
		value string
	}{
		{"10", `"ten"`},
		{"2", `"two"`},
		{"b", `1`},
		{"a", `2`},
		{"b", `3`},
		{"01", `4`},
	} {
		if err := metadata.Set(entry.name, json.RawMessage(entry.value)); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"2", "10", "b", "a", "01"}; !reflect.DeepEqual(metadata.Names(), want) {
		t.Fatalf("names = %v, want %v", metadata.Names(), want)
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
	if data, err := os.ReadFile(filepath.Join(root, imageFilename)); err != nil || !bytes.Equal(data, []byte{0x00, 0xff, 0x42}) {
		t.Fatalf("stored image = %x, error = %v", data, err)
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
			cacheID := common.CreateHash("idx:photos")
			metaCacheFile := fixture.writeStorageID(cacheID, "meta.cache", []byte("entry-cache"))
			mediaCacheFile := fixture.writeStorageID(cacheID, "media.cache", []byte("media-cache"))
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
			if stats.Files != 6 || stats.RemovedFiles != 3 || stats.Directories != 9 {
				t.Fatalf("purge stats = %#v", stats)
			}
			removed := map[string]bool{
				orphanFile:     true,
				metaCacheFile:  true,
				mediaCacheFile: true,
			}
			for path := range removed {
				_, statErr := os.Stat(path)
				if dryRun && statErr != nil {
					t.Fatalf("dry-run removed orphan %s: %v", path, statErr)
				}
				if !dryRun && !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("orphan %s stat error = %v", path, statErr)
				}
			}
			for filename, expected := range originalFiles {
				if !dryRun && removed[filename] {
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
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	writer.Header.OS = 3
	if _, err := writer.Write(data); err != nil {
		fixture.t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		fixture.t.Fatal(err)
	}
	if err := writeSafe(filename, compressed.Bytes()); err != nil {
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

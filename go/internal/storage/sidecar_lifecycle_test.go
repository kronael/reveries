package storage_test

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/extractor"
	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	gallerypipeline "github.com/reveries-gallery/reveries/go/internal/pipeline"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

const oldXMP = `<?xml version="1.0"?>` +
	`<x:xmpmeta xmlns:x="adobe:ns:meta/">` +
	`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
	`<rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/">` +
	`<dc:subject><rdf:Bag><rdf:li>old-tag</rdf:li></rdf:Bag></dc:subject>` +
	`</rdf:Description></rdf:RDF></x:xmpmeta>`

const newXMP = `<?xml version="1.0"?>` +
	`<x:xmpmeta xmlns:x="adobe:ns:meta/">` +
	`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
	`<rdf:Description xmlns:dc="http://purl.org/dc/elements/1.1/">` +
	`<dc:subject><rdf:Bag><rdf:li>new-sidecar-tag</rdf:li></rdf:Bag></dc:subject>` +
	`</rdf:Description></rdf:RDF></x:xmpmeta>`

type sidecarLifecycleRunner struct{}

func (sidecarLifecycleRunner) Run(
	_ context.Context,
	name string,
	arguments ...string,
) ([]byte, error) {
	switch name {
	case "exiftool":
		source := arguments[len(arguments)-1]
		if strings.HasSuffix(source, ".xmp") {
			data, err := os.ReadFile(source)
			if err != nil {
				return nil, err
			}
			if strings.Contains(string(data), "new-sidecar-tag") {
				return []byte(`[{"Subject":["new-sidecar-tag"]}]`), nil
			}
			return []byte(`[{"Subject":["old-tag"]}]`), nil
		}
		return []byte(`[{"ImageWidth":2,"ImageHeight":1}]`), nil
	case "ffmpeg":
		if arguments[len(arguments)-1] == "pipe:1" {
			return []byte{255, 0, 0, 0, 128, 0}, nil
		}
		return nil, writeSidecarLifecycleJPEG(arguments[len(arguments)-1])
	default:
		return nil, fmt.Errorf("unexpected tool %q", name)
	}
}

func TestChangedXMPSidecarKeepsOldArtifactAndPublishesNewDurableState(
	t *testing.T,
) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeSidecarLifecycleJPEG(filepath.Join(sourceDir, "photo.jpg")); err != nil {
		t.Fatal(err)
	}
	sidecarFile := filepath.Join(sourceDir, "photo.jpg.xmp")
	if err := os.WriteFile(sidecarFile, []byte(oldXMP), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	storageDir := filepath.Join(root, "storage")
	databaseFile := filepath.Join(root, "database.db")
	options := gallerypipeline.ImportOptions{
		Sources: []gallerypipeline.Source{{
			Directory: sourceDir, IndexFile: indexFile, Matcher: "size",
		}},
		StorageDir: storageDir, DatabaseFile: databaseFile,
		Runner:    sidecarLifecycleRunner{},
		Extractor: extractor.PipelineOptions{PreviewSizes: []int{8}},
	}
	first, err := gallerypipeline.Import(context.Background(), options)
	if err != nil || first.Indexed != 2 || first.Extracted != 2 ||
		first.Entries != 1 || !first.Changed {
		t.Fatalf("first import = %+v, error = %v", first, err)
	}
	const oldID = "4d76019c2e19e82cf80ef9cb412c566426eb83ab"
	const newID = "c7a98096d4846ea0dd259a731f88166e634068d6"
	assertSidecarIndexID(t, indexFile, oldID)
	assertSidecarArtifact(t, storageDir, oldID, true)
	assertSidecarArtifact(t, storageDir, newID, false)
	if tags := readSidecarDatabaseTags(t, databaseFile); !reflect.DeepEqual(
		tags, []string{"old-tag"},
	) {
		t.Fatalf("first database tags = %v", tags)
	}

	cacheFilename := storage.GetEntryFilesCacheFilename(storage.Entry{
		IndexName: "photos", Filename: "photo.jpg",
	})
	cache, err := storage.ReadEntryFilesCache(storageDir, cacheFilename)
	if err != nil {
		t.Fatal(err)
	}
	if len(cache.Entries.Keys()) != 2 {
		t.Fatalf("first cache IDs = %v", cache.Entries.Keys())
	}

	if err := os.WriteFile(sidecarFile, []byte(newXMP), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := gallerypipeline.Import(context.Background(), options)
	if err != nil || second.Indexed != 2 || second.Extracted != 2 ||
		second.Entries != 1 || !second.Changed {
		t.Fatalf("second import = %+v, error = %v", second, err)
	}
	assertSidecarIndexID(t, indexFile, newID)
	assertSidecarArtifact(t, storageDir, oldID, true)
	assertSidecarArtifact(t, storageDir, newID, true)
	if tags := readSidecarDatabaseTags(t, databaseFile); !reflect.DeepEqual(
		tags, []string{"new-sidecar-tag"},
	) {
		t.Fatalf("second database tags = %v", tags)
	}
	cache, err = storage.ReadEntryFilesCache(storageDir, cacheFilename)
	if err != nil {
		t.Fatal(err)
	}
	cacheIDs := cache.Entries.Keys()
	sort.Strings(cacheIDs)
	if !slices.Contains(cacheIDs, oldID) || !slices.Contains(cacheIDs, newID) ||
		len(cacheIDs) != 3 {
		t.Fatalf("updated cache IDs = %v", cacheIDs)
	}
	cacheInfo, err := os.Stat(filepath.Join(storageDir, cacheFilename))
	if err != nil {
		t.Fatal(err)
	}
	databaseInfo, err := os.Stat(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	third, err := gallerypipeline.Import(context.Background(), options)
	if err != nil || third.Indexed != 0 || third.Extracted != 0 ||
		third.Entries != 1 || third.Changed {
		t.Fatalf("no-op import = %+v, error = %v", third, err)
	}
	assertUnchangedSidecarFile(t, filepath.Join(storageDir, cacheFilename), cacheInfo)
	assertUnchangedSidecarFile(t, databaseFile, databaseInfo)
}

func writeSidecarLifecycleJPEG(filename string) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	handle, err := os.Create(filename)
	if err != nil {
		return err
	}
	fixture := image.NewRGBA(image.Rect(0, 0, 2, 1))
	fixture.Set(0, 0, color.RGBA{R: 255, A: 255})
	fixture.Set(1, 0, color.RGBA{G: 128, A: 255})
	return errors.Join(jpeg.Encode(handle, fixture, nil), handle.Close())
}

func assertSidecarIndexID(t *testing.T, indexFile, want string) {
	t.Helper()
	index, exists, err := galleryindex.Read(indexFile)
	if err != nil || !exists {
		t.Fatalf("read index: exists=%v error=%v", exists, err)
	}
	for _, entry := range index.Data {
		if entry.Filename == "photo.jpg.xmp" {
			if entry.SHA1Sum != want {
				t.Fatalf("sidecar ID = %s, want %s", entry.SHA1Sum, want)
			}
			return
		}
	}
	t.Fatal("sidecar is missing from index")
}

func assertSidecarArtifact(t *testing.T, storageDir, id string, want bool) {
	t.Helper()
	filename := storage.EntryFilename(storageDir, id, "exif.json")
	info, err := os.Stat(filename)
	if want && (err != nil || info.Size() == 0) {
		t.Fatalf("sidecar artifact %s: info=%v error=%v", id, info, err)
	}
	if !want && !os.IsNotExist(err) {
		t.Fatalf("unexpected sidecar artifact %s: %v", id, err)
	}
}

func readSidecarDatabaseTags(t *testing.T, filename string) []string {
	t.Helper()
	handle, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	reader, err := gzip.NewReader(handle)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var document struct {
		Data []struct {
			Tags []string `json:"tags"`
		} `json:"data"`
	}
	if err := json.NewDecoder(reader).Decode(&document); err != nil {
		t.Fatal(err)
	}
	if len(document.Data) != 1 {
		t.Fatalf("database entries = %d", len(document.Data))
	}
	return document.Data[0].Tags
}

func assertUnchangedSidecarFile(t *testing.T, filename string, before os.FileInfo) {
	t.Helper()
	after, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("no-op changed %s: before=%v after=%v", filename, before, after)
	}
}

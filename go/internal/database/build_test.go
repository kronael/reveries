package database

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

type compiledFixtureMapper struct{}

func (compiledFixtureMapper) Name() string   { return "compiledFixture" }
func (compiledFixtureMapper) Order() float64 { return 1 }
func (compiledFixtureMapper) MapEntry(_ context.Context, input plugins.DatabaseInput) (any, error) {
	return map[string]any{"filename": input.Filename}, nil
}

func TestBuildCreatesStableDatabaseFromIndexAndStorage(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{
		Checksum: true, Now: func() time.Time { return time.Unix(1, 0).UTC() },
	}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	item := index.Data[0]
	storageDir := filepath.Join(root, "storage")
	stored := storage.Entry{IndexName: "photos", Filename: item.Filename, SHA1Sum: item.SHA1Sum, Meta: storage.NewMetadata()}
	if err := storage.WriteStorageFile(&stored, storageDir, storage.EntryStorageName(item.SHA1Sum, "exif.json"), []byte(`{"ImageWidth":2,"ImageHeight":1,"Orientation":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := storage.WriteStorageFile(&stored, storageDir, storage.EntryStorageName(item.SHA1Sum, "preview-800.jpg"), []byte("jpeg")); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	now := func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	result, err := Build(context.Background(), BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: databaseFile, Now: now,
	})
	if err != nil || result.Entries != 1 || !result.Changed {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	document := readBuildDocument(t, databaseFile)
	if document.Type != "home-gallery/database@1.3.0" || len(document.Data) != 1 {
		t.Fatalf("document=%+v", document)
	}
	entry := document.Data[0]
	if entry.ID != item.SHA1Sum || len(entry.Hash) != 40 || entry.Type != "image" {
		t.Fatalf("entry=%+v", entry)
	}
	if len(entry.Files) != 1 || entry.Files[0].Index != "photos" || len(entry.Previews) != 1 {
		t.Fatalf("entry files=%+v previews=%v", entry.Files, entry.Previews)
	}
	result, err = Build(context.Background(), BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: databaseFile,
		Now: func() time.Time { return time.Date(2030, 9, 8, 7, 6, 5, 0, time.UTC) },
	})
	if err != nil || result.Changed {
		t.Fatalf("unchanged result=%+v err=%v", result, err)
	}
}

func TestBuildExecutesCompiledDatabaseMapper(t *testing.T) {
	root := t.TempDir()
	indexFile, _ := createIndexedMedia(t, root, "compiled.jpg", "image")
	registry := plugins.NewExtensionRegistry([]plugins.SchemaBinding{{Type: "database", Schema: plugins.DatabaseSchema}}, nil, nil)
	if err := registry.RegisterDatabaseMapper(&plugins.Plugin{Name: "fixture", Version: "1.0.0"}, compiledFixtureMapper{}); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	if _, err := Build(plugins.WithRegistry(context.Background(), registry), BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"), DatabaseFile: databaseFile,
	}); err != nil {
		t.Fatal(err)
	}
	entry := readBuildMaps(t, databaseFile)[0]
	pluginValues := entry["plugin"].(map[string]any)
	mapped := pluginValues["compiledFixture"].(map[string]any)
	if mapped["filename"] != "compiled.jpg" {
		t.Fatalf("compiled mapping=%#v", mapped)
	}
}

func TestBuildMapsNormalizedNativeAndLegacyMetadata(t *testing.T) {
	root := t.TempDir()
	indexFile, item := createIndexedMedia(t, root, "photo.jpg", "large-primary-image")
	storageDir := filepath.Join(root, "storage")
	stored := storage.Entry{IndexName: "photos", Filename: item.Filename, SHA1Sum: item.SHA1Sum, Meta: storage.NewMetadata()}
	artifacts := map[string]string{
		"exif.json":                  `{"ImageWidth":100,"ImageHeight":50,"Orientation":6,"DateTimeOriginal":{"rawValue":"2024:01:02 03:04:05","tzoffsetMinutes":120},"tz":"Europe/Berlin","GPSLatitude":52.500006,"GPSLongitude":13.400004,"GPSAltitude":34.126,"TagList":["z","a"],"ImageDescription":" caption "}`,
		"vibrant.json":               `{"Vibrant":{"rgb":[255,0,16]},"Muted":{"rgb":[0,128,64]}}`,
		"objects.json":               `{"width":100,"height":50,"data":[{"bbox":[10,5,20,10],"score":0.876,"class":"cat"},{"bbox":[0,0,1,1],"score":0.6,"class":"edge"}]}`,
		"faces.json":                 `{"width":100,"height":50,"descriptorModel":"face-api@1","data":[{"alignedRect":{"score":0.9,"box":{"x":10,"y":5,"width":20,"height":10}},"age":22.26,"gender":"female","genderProbability":0.8,"expressions":{"happy":0.8,"neutral":0.4,"sad":0.2},"descriptor":{"0":0.123456,"1":-0.55555}}]}`,
		"similarity-embeddings.json": `{"model":"mobilenet","data":[2.875,0,0,0,0,0,0,0,0,0,0,0]}`,
		"semantic-embeddings.json":   `{"model":"siglip","version":"v1","revision":"rev-a","data":[0.25,-0.5]}`,
		"geo-reverse.json":           `{"addresstype":"house","address":{"country":"DE","hamlet":"old","city":"Berlin","road":"Main","house_number":"7"}}`,
	}
	for suffix, data := range artifacts {
		if err := storage.WriteStorageFile(&stored, storageDir, storage.EntryStorageName(item.SHA1Sum, suffix), []byte(data)); err != nil {
			t.Fatalf("%s: %v", suffix, err)
		}
	}
	if err := storage.WriteStorageFile(&stored, storageDir, storage.EntryStorageName(item.SHA1Sum, "image-preview-800.jpg"), []byte("jpeg")); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	if _, err := Build(context.Background(), BuildOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: databaseFile}); err != nil {
		t.Fatal(err)
	}
	entry := readBuildMaps(t, databaseFile)[0]
	want := map[string]any{
		"width": float64(50), "height": float64(100), "orientation": float64(6),
		"date": "2024-01-02T01:04:05.000Z", "tz": "Europe/Berlin",
		"latitude": 52.50001, "longitude": 13.4, "altitude": 34.13,
		"vibrantColors": []any{"#FF0010", "#008040"}, "tags": []any{"a", "z"},
		"description": "caption", "country": "DE", "city": "Berlin", "road": "Main", "house_number": "7",
		"similarityHash": "wA==",
	}
	for key, expected := range want {
		if !reflect.DeepEqual(entry[key], expected) {
			t.Errorf("%s=%#v want %#v", key, entry[key], expected)
		}
	}
	objects := entry["objects"].([]any)
	if len(objects) != 1 || objects[0].(map[string]any)["score"] != 0.88 {
		t.Fatalf("objects=%#v", objects)
	}
	faces := entry["faces"].([]any)
	if len(faces) != 1 || !reflect.DeepEqual(faces[0].(map[string]any)["expressions"], []any{"happy", "neutral"}) {
		t.Fatalf("faces=%#v", faces)
	}
	semantic := entry["semanticEmbedding"].(map[string]any)
	if semantic["revision"] != "rev-a" || semantic["dimensions"] != float64(2) {
		t.Fatalf("semantic=%#v", semantic)
	}
}

func TestBuildGroupsSidecarsAndPublishesMediaCache(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "photo.jpg"), []byte("large-primary-image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "photo.xmp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	index, _, _ := galleryindex.Read(indexFile)
	storageDir := filepath.Join(root, "storage")
	for _, item := range index.Data {
		if strings.HasSuffix(item.Filename, ".xmp") {
			stored := storage.Entry{IndexName: "photos", Filename: item.Filename, SHA1Sum: item.SHA1Sum, Meta: storage.NewMetadata()}
			if err := storage.WriteStorageFile(&stored, storageDir, storage.EntryStorageName(item.SHA1Sum, "exif.json"), []byte(`{"Keywords":["sidecar-tag"]}`)); err != nil {
				t.Fatal(err)
			}
		}
	}
	databaseFile := filepath.Join(root, "database.db")
	if _, err := Build(context.Background(), BuildOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: databaseFile}); err != nil {
		t.Fatal(err)
	}
	entry := readBuildMaps(t, databaseFile)[0]
	if files := entry["files"].([]any); len(files) != 2 {
		t.Fatalf("files=%#v", files)
	}
	if tags := entry["tags"].([]any); !reflect.DeepEqual(tags, []any{"sidecar-tag"}) {
		t.Fatalf("tags=%#v", tags)
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	media, err := storage.NewMedia(data)
	if err != nil {
		t.Fatal(err)
	}
	cacheFile, err := storage.GetMediaCacheFilename(media)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := storage.ReadMediaCache(storageDir, cacheFile)
	if err != nil || len(cache.Data.Keys()) != 1 {
		t.Fatalf("cache keys=%v err=%v", cache.Data.Keys(), err)
	}
}

func TestBuildReportsCorruptExtractionWithIdentity(t *testing.T) {
	root := t.TempDir()
	indexFile, item := createIndexedMedia(t, root, "broken.jpg", "image")
	storageDir := filepath.Join(root, "storage")
	stored := storage.Entry{SHA1Sum: item.SHA1Sum, Meta: storage.NewMetadata()}
	name := storage.EntryStorageName(item.SHA1Sum, "objects.json")
	filename := storage.EntryFilename(storageDir, item.SHA1Sum, "objects.json")
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(`{"bad":`), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = stored
	_, err := Build(context.Background(), BuildOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: filepath.Join(root, "database.db")})
	if err == nil || !strings.Contains(err.Error(), "broken.jpg") || !strings.Contains(err.Error(), name) {
		t.Fatalf("error=%v", err)
	}
}

func TestBuildAppliesConfiguredFiltersAndSupportedTypes(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"keep.jpg": "keep", "skip.jpg": "skip"} {
		if err := os.WriteFile(filepath.Join(sourceDir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	excludeFile := filepath.Join(root, "database-excludes")
	if err := os.WriteFile(excludeFile, []byte("# fixture\nskip.jpg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	result, err := Build(context.Background(), BuildOptions{IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"), DatabaseFile: databaseFile, ExcludeFromFile: excludeFile})
	if err != nil || result.Entries != 1 {
		t.Fatalf("filtered=%+v err=%v", result, err)
	}
	entries := readBuildMaps(t, databaseFile)
	if entries[0]["files"].([]any)[0].(map[string]any)["filename"] != "keep.jpg" {
		t.Fatalf("entries=%#v", entries)
	}
	result, err = Build(context.Background(), BuildOptions{IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"), DatabaseFile: databaseFile, SupportedTypes: []string{"rawImage"}})
	if err != nil || result.Entries != 0 {
		t.Fatalf("supported=%+v err=%v", result, err)
	}
}

func createIndexedMedia(t *testing.T, root, filename, contents string) (string, galleryindex.Entry) {
	t.Helper()
	sourceDir := filepath.Join(root, "photos")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, filename), []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true, Now: func() time.Time { return time.Unix(1, 0).UTC() }}); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	return indexFile, index.Data[0]
}

func readBuildMaps(t *testing.T, filename string) []map[string]any {
	t.Helper()
	file, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var document struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.NewDecoder(reader).Decode(&document); err != nil {
		t.Fatal(err)
	}
	return document.Data
}

func TestBuildRefusesToReplaceCorruptDatabase(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	original := []byte("not-gzip")
	if err := os.WriteFile(databaseFile, original, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Build(context.Background(), BuildOptions{IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"), DatabaseFile: databaseFile})
	if err == nil {
		t.Fatal("corrupt database was replaced")
	}
	after, readErr := os.ReadFile(databaseFile)
	if readErr != nil || string(after) != string(original) {
		t.Fatalf("after=%q err=%v", after, readErr)
	}
}

func TestBuildProjectsJournalWithoutMutatingIndex(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "two.jpg"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := galleryindex.Update(context.Background(), sourceDir, indexFile, galleryindex.Options{Checksum: true, Journal: "next"}); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	result, err := Build(context.Background(), BuildOptions{
		IndexFiles: []string{indexFile}, Journal: "next",
		StorageDir: filepath.Join(root, "storage"), DatabaseFile: databaseFile,
	})
	if err != nil || result.Entries != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil || len(index.Data) != 1 {
		t.Fatalf("journal mutated index: entries=%d err=%v", len(index.Data), err)
	}
}

type buildDocument struct {
	Type string `json:"type"`
	Data []struct {
		ID    string `json:"id"`
		Hash  string `json:"hash"`
		Type  string `json:"type"`
		Files []struct {
			Index string `json:"index"`
		} `json:"files"`
		Previews []string `json:"previews"`
	} `json:"data"`
}

func readBuildDocument(t *testing.T, filename string) buildDocument {
	t.Helper()
	file, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var document buildDocument
	if err := json.NewDecoder(reader).Decode(&document); err != nil {
		t.Fatal(err)
	}
	return document
}

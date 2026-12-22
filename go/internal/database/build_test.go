package database

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/storage"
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
	if entry.Files[0].MtimeMs != item.MtimeMs || entry.Files[0].CtimeMs != item.CtimeMs ||
		entry.Date != item.Mtime {
		t.Fatalf("source times = %+v, date = %q", entry.Files[0], entry.Date)
	}
	for _, test := range []struct {
		mtime, ctime float64
		fields       string
	}{
		{0, 0, `"mtimeMs":0`},
		{12.25, 34.5, `"mtimeMs":12.25,"ctimeMs":34.5`},
	} {
		item.MtimeMs, item.CtimeMs = test.mtime, test.ctime
		raw, err := json.Marshal(orderedFile(item, "photos", "image"))
		want := `{"id":"` + item.SHA1Sum + `","index":"photos","type":"image","size":3,"filename":"one.jpg",` + test.fields + "}"
		if err != nil || string(raw) != want {
			t.Errorf("file JSON = %s, %v; want %s", raw, err, want)
		}
	}
	before, err := os.ReadFile(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	beforeStat, err := os.Stat(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	result, err = Build(context.Background(), BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: databaseFile,
		Now: func() time.Time { return time.Date(2030, 9, 8, 7, 6, 5, 0, time.UTC) },
	})
	if err != nil || result.Changed {
		t.Fatalf("unchanged result=%+v err=%v", result, err)
	}
	after, err := os.ReadFile(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	afterStat, err := os.Stat(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, before) || !afterStat.ModTime().Equal(beforeStat.ModTime()) ||
		afterStat.Size() != beforeStat.Size() {
		t.Fatalf("no-op build changed database persistence")
	}
}

func TestBuildWritesTheDatabaseUnderTheUmask(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	root := t.TempDir()
	indexFile, _ := createIndexedMedia(t, root, "one.jpg", "one")
	databaseFile := filepath.Join(root, "database.db")
	if _, err := Build(context.Background(), BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"),
		DatabaseFile: databaseFile,
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("database.db mode = %v, want 0644 under umask 022", info.Mode().Perm())
	}
}

func TestBuildExecutesCompiledDatabaseMapper(t *testing.T) {
	root := t.TempDir()
	indexFile, _ := createIndexedMedia(t, root, "compiled.jpg", "image")
	registry := plugins.NewExtensionRegistry()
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

func TestBuildMapsOnlyCapabilitiesWithDatabaseHook(t *testing.T) {
	root := t.TempDir()
	indexFile, item := createIndexedMedia(t, root, "photo.jpg", "image")
	storageDir := filepath.Join(root, "storage")
	fields := func(name string) []plugins.RemoteField {
		return []plugins.RemoteField{{From: "title", To: "plugin." + name}}
	}
	descriptor := plugins.RemoteDescriptor{
		Name: "editorial", Version: "1.0.0", APIVersion: "1.0",
		Capabilities: []plugins.RemoteCapability{
			{Name: "caption", Hooks: []string{"extractor"}, EntrySuffix: "caption.json",
				MediaTypes: []string{"image"}, Fields: fields("caption")},
			{Name: "headline", Hooks: []string{"database"}, EntrySuffix: "headline.json",
				MediaTypes: []string{"image"}, Fields: fields("headline")},
		},
	}
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body any
		switch request.URL.Path {
		case "/plugin.json":
			body = descriptor
		case "/extract.schema.json":
			body = map[string]string{"type": "object"}
		case "/ready":
			body = map[string]bool{"ready": true}
		default:
			http.NotFound(writer, request)
			return
		}
		if err := json.NewEncoder(writer).Encode(body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(service.Close)
	services, err := plugins.LoadServices(t.Context(), []string{service.URL}, plugins.ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	stored := storage.Entry{
		IndexName: "photos", Filename: item.Filename, SHA1Sum: item.SHA1Sum,
		Meta: storage.NewMetadata(),
	}
	for _, capability := range descriptor.Capabilities {
		name := storage.EntryStorageName(item.SHA1Sum, capability.EntrySuffix)
		if err := storage.WriteStorageFile(&stored, storageDir, name, []byte(`{"title":"fixture title"}`)); err != nil {
			t.Fatal(err)
		}
	}
	databaseFile := filepath.Join(root, "database.db")
	if _, err := Build(t.Context(), BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: storageDir,
		DatabaseFile: databaseFile, Services: services,
	}); err != nil {
		t.Fatal(err)
	}
	entry := readBuildMaps(t, databaseFile)[0]
	if !reflect.DeepEqual(entry["plugin"], map[string]any{"headline": "fixture title"}) {
		t.Fatalf("mapped plugin fields = %#v", entry["plugin"])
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

func TestBuildMapsTownOrVillageToCity(t *testing.T) {
	for _, test := range []struct {
		name string
		geo  string
		city any
	}{
		{"village", `{"address":{"country":"PT","village":"Azenhas do Mar"}}`, "Azenhas do Mar"},
		{"town", `{"address":{"country":"PT","town":"Sintra"}}`, "Sintra"},
		{"country only", `{"address":{"country":"PT"}}`, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			indexFile, item := createIndexedMedia(t, root, "photo.jpg", "image")
			storageDir := filepath.Join(root, "storage")
			stored := storage.Entry{
				IndexName: "photos", Filename: item.Filename,
				SHA1Sum: item.SHA1Sum, Meta: storage.NewMetadata(),
			}
			name := storage.EntryStorageName(item.SHA1Sum, "geo-reverse.json")
			if err := storage.WriteStorageFile(&stored, storageDir, name, []byte(test.geo)); err != nil {
				t.Fatal(err)
			}
			databaseFile := filepath.Join(root, "database.db")
			if _, err := Build(context.Background(), BuildOptions{
				IndexFiles: []string{indexFile}, StorageDir: storageDir,
				DatabaseFile: databaseFile,
			}); err != nil {
				t.Fatal(err)
			}
			entry := readBuildMaps(t, databaseFile)[0]
			city, exists := entry["city"]
			if city != test.city || exists != (test.city != nil) {
				t.Fatalf("city=%#v present=%v, want %#v", city, exists, test.city)
			}
		})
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
	for name, data := range map[string]string{
		"clip.mp4": "video", "keep.jpg": "keep", "raw.dng": "raw", "skip.jpg": "skip",
	} {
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
	tests := []struct {
		name            string
		supported       string
		excludeFromFile string
		wantFilename    string
	}{
		{name: "image", supported: "image", excludeFromFile: excludeFile, wantFilename: "keep.jpg"},
		{name: "raw image", supported: "rawImage", wantFilename: "raw.dng"},
		{name: "video", supported: "video", wantFilename: "clip.mp4"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			databaseFile := filepath.Join(root, test.name+".db")
			result, err := Build(context.Background(), BuildOptions{
				IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"),
				DatabaseFile: databaseFile, ExcludeFromFile: test.excludeFromFile,
				SupportedTypes: []string{test.supported},
			})
			if err != nil || result.Entries != 1 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			entries := readBuildMaps(t, databaseFile)
			filename := entries[0]["files"].([]any)[0].(map[string]any)["filename"]
			if filename != test.wantFilename {
				t.Fatalf("filename=%v, want %s", filename, test.wantFilename)
			}
		})
	}
}

func TestBuildUsesSidecarMetadataPrecedenceForDateAndGPS(t *testing.T) {
	files := map[string]string{
		"photo.dng":     strings.Repeat("d", 100),
		"photo.jpg":     strings.Repeat("j", 80),
		"photo.xmp":     strings.Repeat("g", 60),
		"photo.dng.xmp": strings.Repeat("r", 50),
		"photo.jpg.xmp": strings.Repeat("m", 40),
	}
	metadata := map[string]struct {
		exif string
		geo  string
	}{
		"photo.dng": {
			exif: `{"DateTimeOriginal":"2024:01:01 01:01:01Z","GPSLatitude":10.11111,"GPSLongitude":20.22222,"GPSAltitude":1}`,
			geo:  `{"address":{"city":"Main"}}`,
		},
		"photo.xmp": {
			exif: `{"DateTimeOriginal":"2024:04:04 04:04:04Z","GPSLatitude":40.44444,"GPSLongitude":50.55555,"GPSAltitude":4}`,
			geo:  `{"address":{"city":"Group"}}`,
		},
		"photo.dng.xmp": {
			exif: `{"DateTimeOriginal":"2024:03:03 03:03:03Z","GPSLatitude":30.33333,"GPSLongitude":40.44444,"GPSAltitude":3}`,
			geo:  `{"address":{"city":"Primary sidecar"}}`,
		},
		"photo.jpg.xmp": {
			exif: `{"DateTimeOriginal":"2024:02:02 02:02:02Z","GPSLatitude":20.22222,"GPSLongitude":30.33333,"GPSAltitude":2}`,
			geo:  `{"address":{"city":"Any sidecar"}}`,
		},
	}
	tests := []struct {
		name      string
		filenames []string
		date      string
		latitude  float64
		longitude float64
		altitude  float64
		city      string
	}{
		{
			name: "main file", filenames: []string{"photo.dng"},
			date: "2024-01-01T01:01:01.000Z", latitude: 10.11111,
			longitude: 20.22222, altitude: 1, city: "Main",
		},
		{
			name: "group sidecar",
			filenames: []string{
				"photo.dng", "photo.jpg", "photo.dng.xmp", "photo.jpg.xmp", "photo.xmp",
			},
			date: "2024-04-04T04:04:04.000Z", latitude: 40.44444,
			longitude: 50.55555, altitude: 4, city: "Group",
		},
		{
			name: "primary file sidecar",
			filenames: []string{
				"photo.dng", "photo.jpg", "photo.dng.xmp", "photo.jpg.xmp",
			},
			date: "2024-03-03T03:03:03.000Z", latitude: 30.33333,
			longitude: 40.44444, altitude: 3, city: "Primary sidecar",
		},
		{
			name:      "any metadata sidecar",
			filenames: []string{"photo.dng", "photo.jpg", "photo.jpg.xmp"},
			date:      "2024-02-02T02:02:02.000Z", latitude: 20.22222,
			longitude: 30.33333, altitude: 2, city: "Any sidecar",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			selected := make(map[string]string, len(test.filenames))
			for _, filename := range test.filenames {
				selected[filename] = files[filename]
			}
			indexFile, entries := createIndexedFiles(t, root, selected)
			storageDir := filepath.Join(root, "storage")
			for filename, values := range metadata {
				entry, exists := entries[filename]
				if !exists {
					continue
				}
				writeStoredArtifact(t, storageDir, entry, "exif.json", values.exif)
				writeStoredArtifact(t, storageDir, entry, "geo-reverse.json", values.geo)
			}
			databaseFile := filepath.Join(root, "database.db")
			result, err := Build(context.Background(), BuildOptions{
				IndexFiles: []string{indexFile}, StorageDir: storageDir,
				DatabaseFile: databaseFile,
			})
			if err != nil || result.Entries != 1 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			entry := readBuildMaps(t, databaseFile)[0]
			want := map[string]any{
				"date": test.date, "latitude": test.latitude,
				"longitude": test.longitude, "altitude": test.altitude,
				"city": test.city,
			}
			for name, expected := range want {
				if !reflect.DeepEqual(entry[name], expected) {
					t.Errorf("%s=%#v, want %#v", name, entry[name], expected)
				}
			}
		})
	}
}

func TestBuildJournalAppliesSidecarGroupTransitions(t *testing.T) {
	tests := []struct {
		name          string
		before        map[string]string
		after         map[string]string
		wantID        string
		wantFilenames []string
		wantTags      []any
	}{
		{
			name: "remove duplicate file",
			before: map[string]string{
				"photo.jpg": "main-primary", "other/photo.jpg": "main-primary",
			},
			after:         map[string]string{"other/photo.jpg": "main-primary"},
			wantID:        "593774a74235b661fff40693ca7bda160aadfb74",
			wantFilenames: []string{"other/photo.jpg"}, wantTags: []any{"main"},
		},
		{
			name:          "rename file",
			before:        map[string]string{"photo.jpg": "main-primary"},
			after:         map[string]string{"renamed.jpg": "main-primary"},
			wantID:        "593774a74235b661fff40693ca7bda160aadfb74",
			wantFilenames: []string{"renamed.jpg"}, wantTags: []any{"main"},
		},
		{
			name:   "add sidecar",
			before: map[string]string{"photo.jpg": "main-primary"},
			after: map[string]string{
				"photo.jpg": "main-primary", "photo.jpg.xmp": "x",
			},
			wantID:        "593774a74235b661fff40693ca7bda160aadfb74",
			wantFilenames: []string{"photo.jpg", "photo.jpg.xmp"},
			wantTags:      []any{"main", "side-old"},
		},
		{
			name: "change sidecar",
			before: map[string]string{
				"photo.jpg": "main-primary", "photo.jpg.xmp": "x",
			},
			after: map[string]string{
				"photo.jpg": "main-primary", "photo.jpg.xmp": "xx",
			},
			wantID:        "593774a74235b661fff40693ca7bda160aadfb74",
			wantFilenames: []string{"photo.jpg", "photo.jpg.xmp"},
			wantTags:      []any{"main", "side-new"},
		},
		{
			name: "remove sidecar",
			before: map[string]string{
				"photo.jpg": "main-primary", "photo.jpg.xmp": "x",
			},
			after:         map[string]string{"photo.jpg": "main-primary"},
			wantID:        "593774a74235b661fff40693ca7bda160aadfb74",
			wantFilenames: []string{"photo.jpg"}, wantTags: []any{"main"},
		},
		{
			name:   "add main file",
			before: map[string]string{"photo.small.jpg": "small"},
			after: map[string]string{
				"photo.jpg": "main-primary", "photo.small.jpg": "small",
			},
			wantID:        "593774a74235b661fff40693ca7bda160aadfb74",
			wantFilenames: []string{"photo.jpg", "photo.small.jpg"},
			wantTags:      []any{"main", "small"},
		},
		{
			name: "remove main file",
			before: map[string]string{
				"photo.jpg": "main-primary", "photo.small.jpg": "small",
			},
			after:         map[string]string{"photo.small.jpg": "small"},
			wantID:        "89f6229a11ac4ebaa553c1a3ea96d78fa7483735",
			wantFilenames: []string{"photo.small.jpg"}, wantTags: []any{"small"},
		},
	}
	tags := map[string]string{
		"main-primary": "main", "small": "small", "x": "side-old", "xx": "side-new",
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			indexFile, entries := createIndexedFiles(t, root, test.before)
			storageDir := filepath.Join(root, "storage")
			for filename, contents := range test.before {
				writeStoredArtifact(
					t, storageDir, entries[filename], "exif.json",
					`{"TagList":["`+tags[contents]+`"]}`,
				)
			}
			databaseFile := filepath.Join(root, "database.db")
			if _, err := Build(context.Background(), BuildOptions{
				IndexFiles: []string{indexFile}, StorageDir: storageDir,
				DatabaseFile: databaseFile,
			}); err != nil {
				t.Fatal(err)
			}
			originalIndex, err := os.ReadFile(indexFile)
			if err != nil {
				t.Fatal(err)
			}
			sourceDir := filepath.Join(root, "photos")
			for filename := range test.before {
				if _, exists := test.after[filename]; !exists {
					if err := os.Remove(filepath.Join(sourceDir, filename)); err != nil {
						t.Fatal(err)
					}
				}
			}
			for filename, contents := range test.after {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(sourceDir, filename)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(
					filepath.Join(sourceDir, filename), []byte(contents), 0o644,
				); err != nil {
					t.Fatal(err)
				}
			}
			updated, err := galleryindex.Update(
				context.Background(), sourceDir, indexFile,
				galleryindex.Options{Checksum: true, Matcher: "size", Journal: "next"},
			)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Journal == nil {
				t.Fatal("journal is nil")
			}
			changed := append(
				append([]galleryindex.Entry{}, updated.Journal.Data.Adds...),
				updated.Journal.Data.Changes...,
			)
			for _, entry := range changed {
				contents, exists := test.after[entry.Filename]
				if !exists {
					continue
				}
				writeStoredArtifact(
					t, storageDir, entry, "exif.json",
					`{"TagList":["`+tags[contents]+`"]}`,
				)
			}
			result, err := Build(context.Background(), BuildOptions{
				IndexFiles: []string{indexFile}, Journal: "next",
				StorageDir: storageDir, DatabaseFile: databaseFile,
			})
			if err != nil || result.Entries != 1 || !result.Changed {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			entry := readBuildMaps(t, databaseFile)[0]
			if entry["id"] != test.wantID || !reflect.DeepEqual(entry["tags"], test.wantTags) {
				t.Fatalf("entry=%#v", entry)
			}
			files := entry["files"].([]any)
			filenames := make([]string, len(files))
			for index, file := range files {
				filenames[index] = file.(map[string]any)["filename"].(string)
			}
			if !reflect.DeepEqual(filenames, test.wantFilenames) {
				t.Errorf("filenames=%v, want %v", filenames, test.wantFilenames)
			}
			currentIndex, err := os.ReadFile(indexFile)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(currentIndex, originalIndex) {
				t.Fatal("database journal build changed the source index")
			}
		})
	}
}

func TestBuildExcludesFollowGitignoreSemantics(t *testing.T) {
	root := t.TempDir()
	indexFile, _ := createIndexedFiles(t, root, map[string]string{
		"d/x.png": "x", "d/keep.png": "keep", "a/thumbs/y.jpg": "y", "z.jpg": "z",
	})
	databaseFile := filepath.Join(root, "database.db")
	result, err := Build(context.Background(), BuildOptions{
		IndexFiles: []string{indexFile}, StorageDir: filepath.Join(root, "storage"),
		DatabaseFile: databaseFile, Excludes: []string{"*.png", "thumbs/", "!keep.png"},
	})
	if err != nil || result.Entries != 2 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	var got []string
	for _, entry := range readBuildMaps(t, databaseFile) {
		got = append(got, entry["files"].([]any)[0].(map[string]any)["filename"].(string))
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"d/keep.png", "z.jpg"}) {
		t.Fatalf("built %v, want [d/keep.png z.jpg]", got)
	}
}

func createIndexedFiles(
	t *testing.T, root string, files map[string]string,
) (string, map[string]galleryindex.Entry) {
	t.Helper()
	sourceDir := filepath.Join(root, "photos")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for filename, contents := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(sourceDir, filename)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sourceDir, filename), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(root, "photos.idx")
	if _, err := galleryindex.Update(
		context.Background(), sourceDir, indexFile,
		galleryindex.Options{Checksum: true, Matcher: "size"},
	); err != nil {
		t.Fatal(err)
	}
	index, _, err := galleryindex.Read(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string]galleryindex.Entry, len(index.Data))
	for _, entry := range index.Data {
		entries[entry.Filename] = entry
	}
	return indexFile, entries
}

func writeStoredArtifact(
	t *testing.T, storageDir string, item galleryindex.Entry, suffix, data string,
) {
	t.Helper()
	stored := storage.Entry{
		IndexName: "photos", Filename: item.Filename,
		SHA1Sum: item.SHA1Sum, Meta: storage.NewMetadata(),
	}
	name := storage.EntryStorageName(item.SHA1Sum, suffix)
	if err := storage.WriteStorageFile(&stored, storageDir, name, []byte(data)); err != nil {
		t.Fatal(err)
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
	original := filepath.Join(sourceDir, "one.jpg")
	mtime := time.Unix(1600000000, 123500000)
	if err := os.Chtimes(original, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	chmodChangingCtime(t, original, 0o600)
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
	journal, err := galleryindex.ReadJournal(indexFile, "next")
	if err != nil || len(journal.Data.Changes) != 1 {
		t.Fatalf("journal changes = %+v, %v", journal.Data.Changes, err)
	}
	changed := journal.Data.Changes[0]
	if changed.MtimeMs != 1600000000123.5 || changed.CtimeMs == index.Data[0].CtimeMs {
		t.Fatalf("indexed file = %+v", changed)
	}
	for _, entry := range readBuildDocument(t, databaseFile).Data {
		if entry.ID == changed.SHA1Sum {
			if entry.Files[0].MtimeMs != changed.MtimeMs || entry.Files[0].CtimeMs != changed.CtimeMs {
				t.Fatalf("projected file = %+v, indexed = %+v", entry.Files[0], changed)
			}
			return
		}
	}
	t.Fatalf("projected catalogue is missing %s", changed.SHA1Sum)
}

// chmodChangingCtime sets mode and retries until ctime moves: tmpfs stamps ctime at
// clock-tick resolution, so a chmod right after the index run can keep the indexed ctime.
func chmodChangingCtime(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	var before, after syscall.Stat_t
	if err := syscall.Stat(path, &before); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Stat(path, &after); err != nil {
			t.Fatal(err)
		}
		if after.Ctim != before.Ctim {
			return
		}
		time.Sleep(5 * time.Millisecond)
		if err := os.Chmod(path, mode|0o040); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("ctime of %s did not change", path)
}

type buildDocument struct {
	Type string `json:"type"`
	Data []struct {
		ID    string `json:"id"`
		Hash  string `json:"hash"`
		Type  string `json:"type"`
		Date  string `json:"date"`
		Files []struct {
			Index   string  `json:"index"`
			MtimeMs float64 `json:"mtimeMs"`
			CtimeMs float64 `json:"ctimeMs"`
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

func TestBuildMapsAnOfflineGeoNamesArtifact(t *testing.T) {
	root := t.TempDir()
	indexFile, item := createIndexedMedia(t, root, "photo.jpg", "large-primary-image")
	storageDir := filepath.Join(root, "storage")
	stored := storage.Entry{IndexName: "photos", Filename: item.Filename, SHA1Sum: item.SHA1Sum, Meta: storage.NewMetadata()}
	artifact := `{"addresstype":"city","address":{"country":"Czechia","state":"South Moravian","city":"Brno"}}`
	if err := storage.WriteStorageFile(&stored, storageDir, storage.EntryStorageName(item.SHA1Sum, "geo-reverse.json"), []byte(artifact)); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	if _, err := Build(context.Background(), BuildOptions{IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: databaseFile}); err != nil {
		t.Fatal(err)
	}
	entry := readBuildMaps(t, databaseFile)[0]
	want := map[string]any{"city": "Brno", "state": "South Moravian", "country": "Czechia"}
	for key, expected := range want {
		if entry[key] != expected {
			t.Errorf("%s=%#v want %#v", key, entry[key], expected)
		}
	}
}

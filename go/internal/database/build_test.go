package database

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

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
		IndexFiles: []string{indexFile}, StorageDir: storageDir, DatabaseFile: databaseFile, Now: now,
	})
	if err != nil || result.Changed {
		t.Fatalf("unchanged result=%+v err=%v", result, err)
	}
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

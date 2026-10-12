package extractor

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"testing"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

func TestJournalExtractionSelectsFreshAddChangeRenameDeleteAndNoopArtifacts(
	t *testing.T,
) {
	tests := []struct {
		name          string
		fresh         bool
		mutate        func(*testing.T, string)
		wantFilenames []string
	}{
		{name: "fresh index creates every artifact", fresh: true,
			wantFilenames: []string{"stable.jpg", "target.jpg"}},
		{name: "added file creates only its artifacts",
			mutate: func(t *testing.T, sourceDir string) {
				writeJournalJPEG(t, filepath.Join(sourceDir, "added.jpg"), 0x33)
			}, wantFilenames: []string{"added.jpg"}},
		{name: "changed file creates only its new artifacts",
			mutate: func(t *testing.T, sourceDir string) {
				writeJournalJPEG(t, filepath.Join(sourceDir, "target.jpg"), 0x99)
			}, wantFilenames: []string{"target.jpg"}},
		{name: "renamed file creates only its artifacts",
			mutate: func(t *testing.T, sourceDir string) {
				if err := os.Rename(
					filepath.Join(sourceDir, "target.jpg"),
					filepath.Join(sourceDir, "renamed.jpg"),
				); err != nil {
					t.Fatal(err)
				}
			}, wantFilenames: []string{"renamed.jpg"}},
		{name: "deleted file creates no artifacts",
			mutate: func(t *testing.T, sourceDir string) {
				if err := os.Remove(filepath.Join(sourceDir, "target.jpg")); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "unchanged index creates no artifacts"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			sourceDir := filepath.Join(root, "photos")
			writeJournalJPEG(t, filepath.Join(sourceDir, "stable.jpg"), 0x22)
			writeJournalJPEG(t, filepath.Join(sourceDir, "target.jpg"), 0x66)
			indexFile := filepath.Join(root, "photos.idx")
			baseline := []galleryindex.Entry{}
			if !test.fresh {
				result, err := galleryindex.Update(
					context.Background(), sourceDir, indexFile,
					galleryindex.Options{Checksum: true},
				)
				if err != nil {
					t.Fatal(err)
				}
				baseline = result.Index.Data
			}
			if test.mutate != nil {
				test.mutate(t, sourceDir)
			}
			updated, err := galleryindex.Update(
				context.Background(), sourceDir, indexFile,
				galleryindex.Options{Checksum: true, Journal: "next"},
			)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Journal == nil {
				t.Fatal("journal is nil")
			}
			selected := append(
				append([]galleryindex.Entry{}, updated.Journal.Data.Adds...),
				updated.Journal.Data.Changes...,
			)
			filenames := make([]string, len(selected))
			for index, entry := range selected {
				filenames[index] = entry.Filename
			}
			sort.Strings(filenames)
			if !slices.Equal(filenames, test.wantFilenames) {
				t.Fatalf("selected files = %v, want %v", filenames, test.wantFilenames)
			}

			storageDir := filepath.Join(root, "storage")
			result, err := RunPipeline(context.Background(), PipelineOptions{
				IndexFiles: []string{indexFile}, Journal: "next",
				StorageDir: storageDir, Runner: &pipelineRunner{},
				PreviewSizes: []int{8},
			})
			if err != nil || result.Processed != len(test.wantFilenames) {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			selectedIDs := make([]string, len(selected))
			for index, entry := range selected {
				selectedIDs[index] = entry.SHA1Sum
				for _, suffix := range []string{ExifSuffix, "image-preview-8.jpg"} {
					filename := storage.EntryFilename(storageDir, entry.SHA1Sum, suffix)
					if info, err := os.Stat(filename); err != nil || info.Size() == 0 {
						t.Errorf("artifact %s: info=%v error=%v", filename, info, err)
					}
				}
			}
			for _, entry := range baseline {
				if !entry.IsFile || contains(selectedIDs, entry.SHA1Sum) {
					continue
				}
				filename := storage.EntryFilename(storageDir, entry.SHA1Sum, ExifSuffix)
				if _, err := os.Stat(filename); !os.IsNotExist(err) {
					t.Errorf("unselected artifact %s: %v", entry.Filename, err)
				}
			}
			if len(selected) == 0 {
				return
			}
			cacheFilename := storage.GetEntryFilesCacheFilename(storage.Entry{
				IndexName: "photos", Filename: selected[0].Filename,
			})
			cache, err := storage.ReadEntryFilesCache(storageDir, cacheFilename)
			if err != nil {
				t.Fatal(err)
			}
			gotIDs := cache.Entries.Keys()
			sort.Strings(gotIDs)
			sort.Strings(selectedIDs)
			if !reflect.DeepEqual(gotIDs, selectedIDs) {
				t.Fatalf("cache IDs = %v, want %v", gotIDs, selectedIDs)
			}
		})
	}
}

func writeJournalJPEG(t *testing.T, filename string, red uint8) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	handle, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	fixture := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		for y := range 2 {
			fixture.Set(x, y, color.RGBA{R: red, G: uint8(x * 30), B: uint8(y * 90), A: 255})
		}
	}
	if err := errors.Join(jpeg.Encode(handle, fixture, nil), handle.Close()); err != nil {
		t.Fatal(err)
	}
}

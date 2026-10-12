package extractor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
)

func TestCollectJobsMatchesJPEGCompanions(t *testing.T) {
	cases := []struct {
		raw   string
		jpeg  string
		match bool
	}{
		{"photo.cr2", "photo.jpg", true},
		{"photo.2025.cr2", "photo.2025.jpg", true},
		{"photo.cr2", "photo.cr2.jpg", true},
		{"photo.2025.cr2", "photo.2025.cr2.jpg", true},
		{"photo.2025.cr2", "photo.2026.jpg", false},
		{"photo.v1.cr2", "photo.v2.jpg", false},
	}
	for _, test := range cases {
		t.Run(test.raw+"/"+test.jpeg, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{test.raw, test.jpeg} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			indexFile := filepath.Join(t.TempDir(), "photos.idx")
			if _, err := galleryindex.Update(context.Background(), root, indexFile, galleryindex.Options{Checksum: true}); err != nil {
				t.Fatal(err)
			}
			jobs, _, err := collectJobs(context.Background(), PipelineOptions{
				IndexFiles: []string{indexFile},
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, job := range jobs {
				if job.item.Filename != test.raw {
					continue
				}
				want := ""
				if test.match {
					want = filepath.Join(root, test.jpeg)
				}
				if job.jpeg != want {
					t.Fatalf("JPEG companion = %q, want %q", job.jpeg, want)
				}
				return
			}
			t.Fatal("RAW extraction job missing")
		})
	}
}

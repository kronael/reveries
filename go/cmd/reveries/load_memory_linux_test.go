package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

type countedAnswer struct {
	header http.Header
	size   int
}

func (answer *countedAnswer) Header() http.Header { return answer.header }
func (answer *countedAnswer) WriteHeader(int)     {}
func (answer *countedAnswer) Write(data []byte) (int, error) {
	answer.size += len(data)
	return len(data), nil
}

// A gallery reads its whole database at start and again after each import, and
// an answer may hold all of it.
func TestLoadMemory(t *testing.T) {
	if os.Getenv("REVERIES_LATENCY") != "1" {
		t.Skip("set REVERIES_LATENCY=1 to measure the memory of loading a database")
	}
	const photos = 12000
	gallery := newGallery(t, "")
	gallery.DatabaseFile = filepath.Join(t.TempDir(), "database.db")
	for _, city := range []string{"Prague", "Brno"} {
		if err := writeAnalysedPhotos(gallery.DatabaseFile, photos, city); err != nil {
			t.Fatal(err)
		}
		if err := gallery.reload(); err != nil {
			t.Fatal(err)
		}
		if count := gallery.entryCount(); count != photos {
			t.Fatalf("%d entries, want %d", count, photos)
		}
	}
	answer := &countedAnswer{header: http.Header{}}
	gallery.handleDatabase(answer, httptest.NewRequest(http.MethodGet, "/api/database.json", nil))
	if answer.size < photos*15000 {
		t.Fatalf("the database answer has %d bytes", answer.size)
	}
	search := httptest.NewRequest(http.MethodGet, "/api/database.json", nil)
	found := httptest.NewRecorder()
	gallery.handleDatabase(found, search.WithContext(context.WithValue(t.Context(), withoutVectors{}, true)))
	if size := found.Body.Len(); size < photos*300 || size > photos*3000 {
		t.Fatalf("the search answer has %d bytes", size)
	}
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	t.Logf("peak resident memory: %.1f MiB", float64(usage.Maxrss)/1024)
	if usage.Maxrss > 512*1024 {
		t.Errorf("peak resident memory exceeds 512 MiB: %d KiB", usage.Maxrss)
	}
}

// writeAnalysedPhotos writes photos with an embedding and a face each, which the
// database holds twice. Only the first photo has the city.
func writeAnalysedPhotos(filename string, photos int, city string) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	writer, err := gzip.NewWriterLevel(file, gzip.BestSpeed)
	if err != nil {
		return errors.Join(err, file.Close())
	}
	_, err = io.WriteString(writer, `{"type":"home-gallery/database@1.3.0","data":[`)
	for index := 0; index < photos && err == nil; index++ {
		embedding, descriptor := make([]float64, 768), make([]float64, 128)
		for dimension := range embedding {
			embedding[dimension] = float64(float32((index*31+dimension*17)%2003-1001) / 28657)
		}
		for dimension := range descriptor {
			descriptor[dimension] = float64((index*13+dimension*7)%2003-1001) / 10000
		}
		found := make([]float64, len(descriptor))
		for dimension := range found {
			found[dimension] = float64(float32((index*13+dimension*7)%2003-1001) / 9973)
		}
		fields := map[string]any{
			"id": fmt.Sprintf("%040x", index+1), "type": "image", "date": "2026-01-02T03:04:05.000Z",
			"width": 4032, "height": 3024,
			"files": []map[string]any{{"index": "photos", "filename": fmt.Sprintf("trip%03d/IMG_%06d.jpg", index/200, index)}},
			"semanticEmbedding": map[string]any{
				"schema": 1, "model": "siglip", "version": "test",
				"encoding": "float32", "dimensions": 768, "data": embedding,
			},
			"plugin": map[string]any{"inferenceVision": map[string]any{"faces": map[string]any{
				"descriptorModel": peopleModel, "data": []map[string]any{{"descriptor": found}},
			}}},
			"faces": []map[string]any{{
				"descriptorModel": peopleModel, "descriptor": descriptor,
				"x": 0.4, "y": 0.4, "width": 0.1, "height": 0.1,
			}},
		}
		if index == 0 {
			fields["city"] = city
		} else if _, err = io.WriteString(writer, ","); err != nil {
			break
		}
		err = json.NewEncoder(writer).Encode(fields)
	}
	_, endErr := io.WriteString(writer, "]}")
	return errors.Join(err, endErr, writer.Close(), file.Close())
}

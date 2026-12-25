package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

func TestSearchLatency(t *testing.T) {
	if os.Getenv("REVERIES_LATENCY") != "1" {
		t.Skip("set REVERIES_LATENCY=1 to measure the routes; RV169 pins prefix suggestion latency")
	}
	t.Cleanup(func() {
		var usage syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
			t.Fatal(err)
		}
		t.Logf("peak resident memory: %.1f MiB", float64(usage.Maxrss)/1024)
		if usage.Maxrss > 512*1024 {
			t.Errorf("peak resident memory exceeds 512 MiB: %d KiB", usage.Maxrss)
		}
	})
	gallery := stateTestGallery(t, nil)
	var calls atomic.Int32
	stub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		vector := make([]float64, 768)
		for dimension := range vector {
			vector[dimension] = float64(dimension%17) / 16
		}
		writeJSON(writer, http.StatusOK, map[string]any{"model": "siglip", "version": "test", "data": vector})
	}))
	defer stub.Close()
	executor, err := server.NewQueryExecutor(server.QuerySettings{APIServerURL: stub.URL, APIServerTimeout: time.Second}, gallery.logf)
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState.queries = executor
	entries := make([]*query.Entry, 100000)
	for index := range entries {
		tags := make([]string, index%4)
		for tag := range tags {
			tags[tag] = fmt.Sprintf("tag%02d", (index+tag)%50)
		}
		// 5,000 runs of 20 photos over twenty years, one run every 35 hours.
		fields := map[string]any{
			"id": fmt.Sprintf("%040x", index+1), "type": "image",
			"date": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).
				Add(-time.Duration(index/20)*35*time.Hour - time.Duration(index%20)*5*time.Minute).
				Format(time.RFC3339),
			"width": 1920, "height": 1080, "tags": tags,
			"files":    []map[string]any{{"filename": fmt.Sprintf("dir%03d/photo%06d.jpg", index%200, index)}},
			"previews": []string{fmt.Sprintf("%040x-image-preview-128.jpg", index+1)},
		}
		if index%10 == 0 {
			fields["latitude"], fields["longitude"] = 40.0, 18.0
			fields["city"] = fmt.Sprintf("City %d", index%100)
			vector := make([]float64, 768)
			for dimension := range vector {
				vector[dimension] = float64((index+dimension)%17) / 16
			}
			fields["semanticEmbedding"] = map[string]any{
				"schema": 1, "model": "siglip", "version": "test",
				"encoding": "float32", "dimensions": 768, "data": vector,
			}
			fields["faces"] = []map[string]any{{
				"descriptorModel": "face-api", "descriptor": make([]float64, 128),
				"width": 0.1, "height": 0.1,
			}}
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		entries[index], err = query.DecodeEntry(raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	faces := new(faceMemory)
	groups := faces.group(entries)
	for len(faces.waiting) > 0 {
		groups = faces.groupWaiting()
	}
	elapsed := time.Since(start)
	t.Logf("face grouping: %s", elapsed)
	if elapsed > 5*time.Second {
		t.Errorf("face grouping %s exceeds 5s", elapsed)
	}
	if len(groups) != 1 || len(groups[0].members) != 10000 {
		t.Fatalf("face groups = %v, want one group with 10000 members", groups)
	}
	gallery.generation = newGeneration(gallery.generation.header, entries,
		entries, nil, groups, personNames(groups, entries))
	runtime.GC()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	t.Logf("generation heap: %.1f MiB", float64(memory.HeapAlloc)/(1<<20))
	if memory.HeapAlloc > 512<<20 {
		t.Fatalf("generation heap exceeds 512 MiB: %d", memory.HeapAlloc)
	}
	routes := gallery.routes()
	cases := []struct{ name, path string }{
		{"empty", "/api/search.json?limit=200"},
		{"tag", "/api/search.json?limit=200&q=tag:tag01"},
		{"year", "/api/search.json?limit=200&q=year:2024"},
		{"around", "/api/search.json?limit=200&around=" + fmt.Sprintf("%040x", 50001)},
		{"suggest", "/api/suggest.json"},
		{"suggest-text", "/api/suggest.json?text=tag0"},
		{"suggest-query", "/api/suggest.json?q=" + url.QueryEscape("tag:tag01")},
		{"semantic", "/api/search.json?limit=200&q=semantic:test"},
		{"similar", "/api/search.json?limit=200&q=similar:" + fmt.Sprintf("%040x", 1)},
		{"browse-home", "/api/suggest.json?browse=home"},
		{"browse-sections", "/api/suggest.json?browse=years"},
		{"browse-groups", "/api/suggest.json?browse=years&section=2024"},
		{"slideshow", "/api/search.json?limit=200&slideshow=1"},
		{"browse-similar", "/api/suggest.json?limit=48&browse=similar:" + fmt.Sprintf("%040x", 1)},
		{"browse-similar-lane", fmt.Sprintf("/api/suggest.json?limit=48&browse=similar:%040x&section=%040x", 1, 1)},
		{"browse-on-this-day", "/api/suggest.json?limit=48&browse=years&day=2030-06-15"},
		{"browse-on-this-day-row", "/api/suggest.json?limit=48&browse=years&section=day:2030-06-15"},
		{"browse-stories", "/api/suggest.json?limit=48&browse=stories"},
		{"browse-stories-row", "/api/suggest.json?limit=48&browse=stories&section=2024-05"},
		{"browse-stories-viewer", "/api/search.json?limit=200&q=" + url.QueryEscape(`(story:"2024-05") order by date asc`)},
		{"browse-stories-search", "/api/suggest.json?limit=48&browse=stories&q=tag:tag01"},
		{"browse-stories-after", "/api/suggest.json?limit=48&browse=after&q=" + url.QueryEscape(`(story:"2024-05") order by date asc`)},
	}
	semanticMeasured := false
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			bound := 50 * time.Millisecond
			if strings.HasPrefix(test.name, "browse-") || test.name == "slideshow" {
				bound = 200 * time.Millisecond
			}
			if test.name == "semantic" || test.name == "similar" {
				if test.name == "semantic" {
					semanticMeasured = true
				}
				bound = 200 * time.Millisecond
				warm := httptest.NewRecorder()
				routes.ServeHTTP(warm, httptest.NewRequest(http.MethodGet, "http://localhost"+test.path, nil))
				if warm.Code != http.StatusOK {
					t.Fatalf("warm = %d %s", warm.Code, warm.Body)
				}
			}
			if test.name == "browse-stories-search" {
				gallery.generation.stories.lists = nil
				start := time.Now()
				routes.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost"+test.path, nil))
				t.Logf("first build: %s", time.Since(start))
			}
			samples := make([]time.Duration, 50)
			for index := range samples {
				path := test.path
				if strings.HasPrefix(test.name, "browse-stories") {
					// A new address each time, so no answer comes from the answer cache.
					path += fmt.Sprintf("&sample=%d", index)
				}
				request := httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil)
				response := httptest.NewRecorder()
				start := time.Now()
				routes.ServeHTTP(response, request)
				samples[index] = time.Since(start)
				if response.Code != http.StatusOK {
					t.Fatalf("%d: %s", response.Code, response.Body)
				}
				if !strings.Contains(response.Header().Get("Content-Type"), "application/json") {
					t.Fatal("route did not return JSON")
				}
			}
			slices.Sort(samples)
			p95 := samples[47]
			t.Logf("p95: %s", p95)
			if p95 > bound {
				t.Errorf("p95 %s exceeds %s", p95, bound)
			}
		})
	}
	if semanticMeasured && calls.Load() != 1 {
		t.Fatalf("embedding service calls = %d, want one warm request", calls.Load())
	}
}

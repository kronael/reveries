package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

// queryLimit holds on a slow CI machine too, where the costliest query takes
// about one second. A cost that grows faster than the query takes far longer.
const queryLimit = 2 * time.Second

// The costliest queries the limits accept, on 20,000 entries. None matches, so
// the answer adds nothing to the time and memory of the query.
func TestLongQueryLatency(t *testing.T) {
	if os.Getenv("REVERIES_LATENCY") != "1" {
		t.Skip("set REVERIES_LATENCY=1 to measure the longest queries")
	}
	gallery := newGallery(t, "")
	entries := make([]*query.Entry, 20000)
	for index := range entries {
		entry, err := query.DecodeEntry(fmt.Appendf(nil,
			`{"id":"%040x","type":"image","date":"2026-01-02T03:04:05.000Z","city":"Prague","country":"Czechia",`+
				`"tags":["Family","Summer Trip"],"objects":[{"class":"Person"}],`+
				`"files":[{"index":"Photos","filename":"Holiday/IMG_%06d.JPG","size":2048}]}`, index+1, index))
		if err != nil {
			t.Fatal(err)
		}
		entries[index] = query.PrepareEntry(entry)
	}
	gallery.snapshot().entries = entries
	routes := gallery.routes()

	// terms joins as many conditions as the limit takes.
	terms := func(join, format string) string {
		parts := make([]string, 500)
		for index := range parts {
			parts[index] = fmt.Sprintf(format, index+1000)
		}
		return strings.Join(parts, join)
	}
	nested := "qz"
	for index := range 499 {
		nested = fmt.Sprintf("(q%d %s %s)", index, []string{"or", "and"}[index%2], nested)
	}
	// filled is as many values as the length limit takes.
	filled := func(prefix, value, suffix string) string {
		return prefix + strings.Repeat(value, (query.MaxLength-len(prefix)-len(suffix))/len(value)) + suffix
	}
	for name, text := range map[string]string{
		"nested":   nested,
		"words":    terms(" or ", "q%d"),
		"location": terms(" or ", "location:q%d"),
		"file":     terms(" or ", "file~q%d"),
		"filename": terms(" or ", "filename~q%d"),
		"object":   terms(" or ", "object:q%d"),
		"tag":      terms(" or ", "tag~q%d"),
		// An even number of not, so that it matches nothing either.
		"not":    strings.Repeat("not ", 16382) + "qz",
		"parens": strings.Repeat("(", 32000) + "qz" + strings.Repeat(")", 32000),
		"list":   filled("tags in (", "q,", "q)"),
		"quoted": filled(`"`, "z", `"`),
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		start := time.Now()
		recorder := call{path: "/api/database.json?q=" + url.QueryEscape(text), peer: loopback}.serve(routes)
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		allocated := (after.TotalAlloc - before.TotalAlloc) >> 20
		t.Logf("%s: %d bytes, %v, %d MiB", name, len(text), elapsed.Round(time.Millisecond), allocated)
		if recorder.Code != http.StatusOK {
			t.Errorf("%s = %d %.200s", name, recorder.Code, recorder.Body.String())
		}
		if elapsed > queryLimit || allocated > 100 {
			t.Errorf("%s took %v and allocated %d MiB", name, elapsed, allocated)
		}
	}
}

// The most picture conditions a query takes, on 20,000 entries whose pictures
// and faces all have vectors. The gallery runs in 512 MiB, so a query may add
// only a small part of it.
func TestPictureQueryLatency(t *testing.T) {
	if os.Getenv("REVERIES_LATENCY") != "1" {
		t.Skip("set REVERIES_LATENCY=1 to measure the picture queries")
	}
	vector := func(length int) string {
		return "[" + strings.Repeat("0.036,", length-1) + "0.036]"
	}
	stub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(writer, `{"model":"siglip","version":"v1","data":%s}`, vector(768))
	}))
	defer stub.Close()
	entries := make([]json.RawMessage, 20000)
	for index := range entries {
		entries[index] = mediaEntry(index+1, `"faces":[{"descriptor":`+vector(128)+`}],`+
			mediaEmbedding("siglip", "v1", vector(768), 768))
	}
	gallery := stateTestGallery(t, entries)
	executor, err := server.NewQueryExecutor(server.QuerySettings{APIServerURL: stub.URL}, gallery.logf)
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState.queries = executor
	routes := gallery.routes()
	for name, term := range map[string]string{
		"words": "q%d", "semantic": "semantic:q%d", "similar": "similar:%040x", "face": "face:%040x.0",
	} {
		terms := make([]string, 32)
		for index := range terms {
			terms[index] = fmt.Sprintf(term, index+1)
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		start := time.Now()
		recorder := call{path: "/api/search.json?q=" + url.QueryEscape(strings.Join(terms, " or ")), peer: loopback}.serve(routes)
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		allocated := (after.TotalAlloc - before.TotalAlloc) >> 20
		t.Logf("%s: %v, %d MiB allocated on a %d MiB heap", name, elapsed.Round(time.Millisecond), allocated, before.HeapAlloc>>20)
		if recorder.Code != http.StatusOK {
			t.Errorf("%s = %d %.200s", name, recorder.Code, recorder.Body.String())
		}
		if elapsed > queryLimit || allocated > 128 {
			t.Errorf("%s took %v and allocated %d MiB", name, elapsed, allocated)
		}
	}
}

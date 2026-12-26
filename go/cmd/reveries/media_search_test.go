package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/server"
)

func mediaEntry(index int, fields string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"id":"%040x","type":"image","date":"2026-01-%02d","tags":["visible"],%s}`, index, 1+index%28, fields))
}

func mediaEmbedding(model, version, data string, dimensions int) string {
	return fmt.Sprintf(`"semanticEmbedding":{"schema":1,"model":%q,"version":%q,"encoding":"float32","dimensions":%d,"data":%s}`, model, version, dimensions, data)
}

func searchIDs(t *testing.T, gallery *Gallery, text string) []string {
	t.Helper()
	var page searchPage
	searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(text), &page)
	ids := []string{}
	for _, item := range page.Items {
		ids = append(ids, item.ID)
	}
	return ids
}

func TestSimilarSearchRespectsEmbeddingIdentityAndLegacyHashes(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		mediaEntry(1, mediaEmbedding("siglip", "v1", "[1,0]", 2)+`,"similarityHash":"//"`),
		mediaEntry(2, mediaEmbedding("siglip", "v1", "[0.6,0.8]", 2)),
		mediaEntry(3, mediaEmbedding("siglip", "v1", "[0,1]", 2)),
		mediaEntry(4, mediaEmbedding("siglip", "v2", "[1,0]", 2)),
		mediaEntry(5, mediaEmbedding("siglip", "v1", "[1,0,0]", 3)),
		mediaEntry(6, mediaEmbedding("other", "v1", "[1,0]", 2)),
		mediaEntry(7, `"similarityHash":"//"`),
		mediaEntry(8, mediaEmbedding("siglip", "v2", "[1,0]", 2)+`,"similarityHash":"//"`),
		mediaEntry(9, `"similarityHash":"AA"`),
		mediaEntry(10, strings.Replace(mediaEmbedding("siglip", "v1", "[1,0]", 2), `"version":"v1"`, `"version":"v1","revision":"different"`, 1)),
	})
	id := fmt.Sprintf("%040x", 1)
	got := searchIDs(t, gallery, "similar:"+id+" order by similar desc")
	want := []string{fmt.Sprintf("%040x", 8), fmt.Sprintf("%040x", 7), id, fmt.Sprintf("%040x", 2)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("similar = %v, want %v", got, want)
	}
	if got := searchIDs(t, gallery, "similar:"+strings.Repeat("f", 12)); len(got) != 0 {
		t.Fatalf("missing seed = %v", got)
	}
}

func TestFaceSearchUsesModelThresholdsAndFullIdentity(t *testing.T) {
	for _, model := range []string{"face-api", "opencv/face_recognition_sface@v1"} {
		t.Run(model, func(t *testing.T) {
			face := func(model, data string) string {
				return fmt.Sprintf(`"faces":[{"descriptorModel":%q,"descriptor":%s}]`, model, data)
			}
			gallery := stateTestGallery(t, []json.RawMessage{
				mediaEntry(1, face(model, "[1,0]")),
				mediaEntry(2, face(model, "[0.4,0.916515138991168]")),
				mediaEntry(3, face(model, "[1,0,0]")),
				mediaEntry(4, face(model+"other", "[1,0]")),
				mediaEntry(5, face(model, "[0.45,0]")),
				mediaEntry(6, `"faces":[{"descriptor":[1,0]}]`),
			})
			got := searchIDs(t, gallery, fmt.Sprintf("face:%040x.0 order by date asc", 1))
			want := []string{fmt.Sprintf("%040x", 1), fmt.Sprintf("%040x", 6)}
			if strings.HasPrefix(model, "opencv/") {
				want = []string{fmt.Sprintf("%040x", 1), fmt.Sprintf("%040x", 2), fmt.Sprintf("%040x", 5)}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("faces = %v, want %v", got, want)
			}
		})
	}
	gallery := stateTestGallery(t, []json.RawMessage{mediaEntry(1, `"faces":[{"descriptorModel":"unknown","descriptor":[1,0]}]`)})
	for _, text := range []string{fmt.Sprintf("face:%040x.0", 1), "face:invalid", fmt.Sprintf("face:%040x.-1", 1)} {
		if response := searchResponse(t, gallery, "/api/search.json?q="+url.QueryEscape(text), nil); response.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d %s", text, response.Code, response.Body)
		}
	}
}

func TestMediaSearchFiltersSeedsAndResults(t *testing.T) {
	fields := mediaEmbedding("siglip", "v1", "[1,0]", 2) + `,"faces":[{"descriptor":[1,0]}]`
	gallery := stateTestGallery(t, []json.RawMessage{
		mediaEntry(1, fields),
		json.RawMessage(strings.Replace(string(mediaEntry(2, fields)), `"visible"`, `"hidden"`, 1)),
	})
	filterSearchGallery(t, gallery, "tag:visible")
	for _, key := range []string{"similar", "face"} {
		for index := 1; index <= 2; index++ {
			text := fmt.Sprintf("%s:%040x", key, index)
			if key == "face" {
				text += ".0"
			}
			got := searchIDs(t, gallery, text)
			if index == 1 && (len(got) != 1 || got[0] != fmt.Sprintf("%040x", 1)) || index == 2 && len(got) != 0 {
				t.Fatalf("%s = %v", text, got)
			}
		}
	}
}

func TestPreparedSemanticSearchDoesNotInspectHiddenMismatch(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{"model": "siglip", "version": "v1", "data": []float64{1, 0}})
	}))
	defer stub.Close()
	gallery := stateTestGallery(t, []json.RawMessage{
		mediaEntry(1, mediaEmbedding("siglip", "v1", "[1,0]", 2)),
		json.RawMessage(strings.Replace(string(mediaEntry(2, mediaEmbedding("siglip", "hidden-version", "[1,0]", 2))), `"visible"`, `"hidden"`, 1)),
	})
	filter := "tag:visible"
	executor, err := server.NewQueryExecutor(server.QuerySettings{PublicFilter: &filter, APIServerURL: stub.URL, APIServerTimeout: time.Second}, gallery.logf)
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState.queries = executor
	if got := searchIDs(t, gallery, "semantic:test"); len(got) != 1 {
		t.Fatalf("semantic = %v", got)
	}
}

func TestAQueryHasAtMost32PictureConditions(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{"model": "siglip", "version": "v1", "data": []float64{1, 0}})
	}))
	defer stub.Close()
	gallery := stateTestGallery(t, []json.RawMessage{
		mediaEntry(1, mediaEmbedding("siglip", "v1", "[1,0]", 2)),
	})
	executor, err := server.NewQueryExecutor(server.QuerySettings{APIServerURL: stub.URL}, gallery.logf)
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState.queries = executor
	for name, term := range map[string]string{
		"words": "q%d", "semantic": "semantic:q%d", "similar": "similar:%040x", "face": "face:%040x.0",
	} {
		for count, status := range map[int]int{32: http.StatusOK, 33: http.StatusBadRequest} {
			terms := make([]string, count)
			for index := range terms {
				terms[index] = fmt.Sprintf(term, index+1)
			}
			text := url.QueryEscape(strings.Join(terms, " or "))
			recorder := call{path: "/api/search.json?q=" + text, peer: loopback}.serve(gallery.routes())
			refused := strings.Contains(recorder.Body.String(), "searches for more than 32 things at once")
			if recorder.Code != status || refused != (status == http.StatusBadRequest) {
				t.Errorf("%d %s = %d %.200s", count, name, recorder.Code, recorder.Body.String())
			}
		}
	}
}

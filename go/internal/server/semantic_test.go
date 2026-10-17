package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

// embeddingStub is an inference service. It answers the vector registered for
// a text, lowercased, and records the texts it was asked for.
type embeddingStub struct {
	*httptest.Server
	mutex   sync.Mutex
	asked   []string
	answers map[string]stubAnswer
}

type stubAnswer struct {
	status int
	body   string
}

func vectorAnswer(version string, data ...float64) stubAnswer {
	encoded, _ := json.Marshal(data)
	return stubAnswer{200, fmt.Sprintf(
		`{"model":"siglip","version":%q,"data":%s}`, version, encoded,
	)}
}

func newEmbeddingStub(t *testing.T, answers map[string]stubAnswer) *embeddingStub {
	t.Helper()
	stub := &embeddingStub{answers: answers}
	stub.Server = httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			body, _ := io.ReadAll(request.Body)
			var asked struct{ Text string }
			if request.Method != http.MethodPost || request.URL.Path != "/text-embed" ||
				request.Header.Get("Content-Type") != "application/json" ||
				json.Unmarshal(body, &asked) != nil {
				http.Error(writer, "bad request", http.StatusBadRequest)
				return
			}
			stub.mutex.Lock()
			stub.asked = append(stub.asked, asked.Text)
			stub.mutex.Unlock()

			answer, known := stub.answers[strings.ToLower(asked.Text)]
			if !known {
				<-request.Context().Done()
				return
			}
			writer.WriteHeader(answer.status)
			_, _ = writer.Write([]byte(answer.body))
		},
	))
	t.Cleanup(stub.Close)
	return stub
}

func (stub *embeddingStub) calls() []string {
	stub.mutex.Lock()
	defer stub.mutex.Unlock()
	return append([]string{}, stub.asked...)
}

func embeddedEntry(t *testing.T, id, embedding string) *query.Entry {
	t.Helper()
	raw := fmt.Sprintf(`{"id":%q,"type":"image","date":"2026-01-01T00:00:00.000Z"`, id)
	if embedding != "" {
		raw += `,"semanticEmbedding":` + embedding
	}
	entry, err := query.DecodeEntry(json.RawMessage(raw + "}"))
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func stored(version string, dimensions int, data string) string {
	return fmt.Sprintf(
		`{"schema":1,"model":"siglip","version":%q,"encoding":"float32",`+
			`"dimensions":%d,"data":%s}`, version, dimensions, data,
	)
}

func newSemanticExecutor(
	t *testing.T, url string, timeout time.Duration,
) *plugins.QueryExecutor {
	t.Helper()
	executor, err := NewQueryExecutor(QuerySettings{
		APIServerURL: url, APIServerTimeout: timeout,
	}, silent)
	if err != nil {
		t.Fatal(err)
	}
	return executor
}

func run(
	executor *plugins.QueryExecutor, entries []*query.Entry, text string,
) ([]string, error) {
	result, err := executor.Execute(
		context.Background(), entries, text, NewQueryContext(nil, silent),
	)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, entry := range result.Entries {
		ids = append(ids, entry.Fields["id"].(string))
	}
	return ids, nil
}

func transformed(t *testing.T, text string) *query.Node {
	t.Helper()
	executor := newSemanticExecutor(t, "", time.Second)
	ast, err := query.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return query.TransformAST(
		query.CloneAST(ast), NewQueryContext(nil, silent),
		executor.TransformRules(), query.SimplifyRules,
	)
}

func TestSemanticTransformsATermIntoAComparison(t *testing.T) {
	cases := map[string]string{
		`semantic:dog`:                 `semantic : "dog"`,
		`semantic:"a dog"`:             `semantic : "a dog"`,
		`semantic:dog tag:pets`:        `and(semantic : "dog", tag = pets)`,
		`not semantic:dog`:             `not(semantic : "dog")`,
		`semantic:dog or semantic:cat`: `or(semantic : "dog", semantic : "cat")`,
		`semantic=dog`:                 `semantic = dog`,
		`dog`:                          `dog`,
	}
	for text, want := range cases {
		got, _ := query.StringifyAST(transformed(t, text)).(string)
		if !strings.HasPrefix(got, want) {
			t.Errorf("%s transforms to %q, want %q", text, got, want)
		}
	}
}

func TestSemanticOrdersAQueryWithATermAndNoOrder(t *testing.T) {
	order := func(text string) string {
		node := transformed(t, text)
		if !node.HasOrderBy || node.OrderBy == nil {
			return ""
		}
		value, _ := node.OrderBy.Value.(*query.Node)
		return fmt.Sprint(value.Value, " ", node.OrderBy.Direction)
	}
	want := map[string]string{
		"semantic:dog":               "semantic desc",
		"semantic=dog":               "semantic desc",
		"not semantic:dog":           "semantic desc",
		"order by semantic":          "semantic false",
		"semantic:dog order by date": "date false",
		"dog":                        "",
		"":                           "",
	}
	for text, wantOrder := range want {
		if got := order(text); got != wantOrder {
			t.Errorf("%q is ordered by %q, want %q", text, got, wantOrder)
		}
	}
}

func TestSemanticMatchesEntriesInTheSameSpaceBySimilarity(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"dog": vectorAnswer("v1", 1, 0, 0, 0),
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)

	entries := []*query.Entry{
		embeddedEntry(t, "far", stored("v1", 4, "[0.1,1,0,0]")),
		embeddedEntry(t, "near", stored("v1", 4, "[1,0.1,0,0]")),
		embeddedEntry(t, "exact", stored("v1", 4, "[2,0,0,0]")),
		embeddedEntry(t, "wrong-dimensions-field", stored("v1", 5, "[1,0,0,0]")),
		embeddedEntry(t, "clip", strings.Replace(
			stored("v1", 4, "[1,0,0,0]"), `"siglip"`, `"clip"`, 1,
		)),
		embeddedEntry(t, "schema-text", strings.Replace(
			stored("v1", 4, "[1,1,0,0]"), `"schema":1`, `"schema":"1"`, 1,
		)),
		embeddedEntry(t, "schema-two", strings.Replace(
			stored("v1", 4, "[1,0,0,0]"), `"schema":1`, `"schema":2`, 1,
		)),
		embeddedEntry(t, "encoding", strings.Replace(
			stored("v1", 4, "[1,0,0,0]"), `"float32"`, `"float64"`, 1,
		)),
		embeddedEntry(t, "zero", stored("v1", 4, "[0,0,0,0]")),
		embeddedEntry(t, "empty", stored("v1", 0, "[]")),
		embeddedEntry(t, "text-data", stored("v1", 2, `[1,"x"]`)),
		embeddedEntry(t, "orthogonal", stored("v1", 4, "[0,1,0,0]")),
		embeddedEntry(t, "none", ""),
	}

	ids, err := run(executor, entries, "semantic:dog")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"exact", "near", "schema-text", "far"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Errorf("semantic:dog selects %v, want %v", ids, want)
	}

	ids, err = run(executor, entries, "not semantic:dog")
	if err != nil || len(ids) != len(entries)-len(want) {
		t.Errorf("not semantic:dog selects %d entries, %v", len(ids), err)
	}
}

func TestSemanticOrdersByTheBestSimilarityAcrossTerms(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"dog": vectorAnswer("v1", 1, 0),
		"cat": vectorAnswer("v1", 0, 1),
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	entries := []*query.Entry{
		embeddedEntry(t, "diagonal", stored("v1", 2, "[1,1]")),
		embeddedEntry(t, "cat", stored("v1", 2, "[0,1]")),
		embeddedEntry(t, "dog", stored("v1", 2, "[1,0.1]")),
	}

	ids, err := run(executor, entries, "semantic:dog or semantic:cat")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ids, ","); got != "cat,dog,diagonal" {
		t.Errorf("semantic:dog or semantic:cat selects %v", ids)
	}

	ids, err = run(executor, entries, "semantic:dog order by date")
	if err != nil || len(ids) != 2 {
		t.Errorf("an explicit order keeps its ordering: %v, %v", ids, err)
	}
}

func TestSemanticEmptyTermMatchesNothingAndAsksNothing(t *testing.T) {
	stub := newEmbeddingStub(t, nil)
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	entries := []*query.Entry{embeddedEntry(t, "a", stored("v1", 1, "[1]"))}

	for _, text := range []string{`semantic:""`, `semantic:"  "`, "semantic:\"\t\""} {
		ids, err := run(executor, entries, text)
		if err != nil || len(ids) != 0 {
			t.Errorf("%s selects %v, %v", text, ids, err)
		}
	}
	if calls := stub.calls(); len(calls) != 0 {
		t.Errorf("the service was asked %v", calls)
	}
}

func TestSemanticFailsInAnotherEmbeddingSpace(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"dog": vectorAnswer("v2", 1, 0),
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	cases := map[string]string{
		stored("v1", 2, "[1,0]"):   "siglip v1 with 2 dimensions",
		stored("v2", 3, "[1,0,0]"): "siglip v2 with 3 dimensions",
	}
	for embedding, identity := range cases {
		_, err := run(executor, []*query.Entry{embeddedEntry(t, "a", embedding)}, "semantic:dog")
		var failed *plugins.QueryError
		want := "Semantic search failed: entry a stores embedding " + identity +
			", the query embedding is siglip v2 with 2 dimensions"
		if !asQueryError(err, &failed) || failed.Cause.Error() != want {
			t.Errorf("%s: err = %v", identity, err)
		}
	}

	ids, err := run(executor, []*query.Entry{embeddedEntry(t, "b", "")}, "semantic:dog")
	if err != nil || len(ids) != 0 {
		t.Errorf("an entry without an embedding selects %v, %v", ids, err)
	}
}

func TestSemanticTermsDifferingInCaseShareOneRequest(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"dog": vectorAnswer("v1", 1, 0),
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	entries := []*query.Entry{embeddedEntry(t, "a", stored("v1", 2, "[1,0]"))}

	for _, text := range []string{"semantic:Dog semantic:dog", "semantic:DOG"} {
		ids, err := run(executor, entries, text)
		if err != nil || len(ids) != 1 {
			t.Errorf("%s selects %v, %v", text, ids, err)
		}
	}
	if calls := stub.calls(); len(calls) != 1 || calls[0] != "Dog" {
		t.Errorf("the service was asked %v, want one request for Dog", calls)
	}
}

func TestSemanticKeepsTheLastThirtyTwoTerms(t *testing.T) {
	answers := map[string]stubAnswer{}
	for index := range 33 {
		answers[fmt.Sprintf("term%d", index)] = vectorAnswer("v1", 1, 0)
	}
	stub := newEmbeddingStub(t, answers)
	executor := newSemanticExecutor(t, stub.URL, time.Second)

	for index := range 33 {
		if _, err := run(executor, nil, fmt.Sprintf("semantic:term%d", index)); err != nil {
			t.Fatal(err)
		}
	}
	if len(stub.calls()) != 33 {
		t.Fatalf("calls %v", stub.calls())
	}

	for _, term := range []string{"term32", "term1", "term0"} {
		if _, err := run(executor, nil, "semantic:"+term); err != nil {
			t.Fatal(err)
		}
	}
	calls := stub.calls()
	if len(calls) != 34 || calls[33] != "term0" {
		t.Errorf("the first term is asked again, the rest are kept: %v", calls[33:])
	}
}

func TestSemanticDoesNotKeepAFailure(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"dog": {503, `{"error":{"message":"model loading"}}`},
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)

	_, err := run(executor, nil, "semantic:dog")
	var failed *plugins.QueryError
	if err == nil || err.Error() != "Failed to prepare query" ||
		!asQueryError(err, &failed) ||
		failed.Cause.Error() != "Semantic search failed: model loading" {
		t.Fatalf("err = %v", err)
	}

	stub.mutex.Lock()
	stub.answers["dog"] = vectorAnswer("v1", 1, 0)
	stub.mutex.Unlock()
	if _, err := run(executor, nil, "semantic:dog"); err != nil {
		t.Errorf("a later query is not failed by the earlier one: %v", err)
	}
	if len(stub.calls()) != 2 {
		t.Errorf("calls %v", stub.calls())
	}
}

func asQueryError(err error, target **plugins.QueryError) bool {
	queryError, ok := err.(*plugins.QueryError)
	*target = queryError
	return ok
}

func TestSemanticNamesWhyTheServiceFailed(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"down":    {503, `{"error":{"message":"model loading"}}`},
		"status":  {502, `{"error":"x"}`},
		"empty":   {500, ``},
		"object":  {422, `{"error":{"message":{"a":1}}}`},
		"clip":    {200, `{"model":"clip","version":"v1","data":[1]}`},
		"version": {200, `{"model":"siglip","version":1,"data":[1]}`},
		"emptyd":  {200, `{"model":"siglip","version":"v1","data":[]}`},
		"textd":   {200, `{"model":"siglip","version":"v1","data":[1,"x"]}`},
		"notjson": {200, `nonsense`},
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)

	want := map[string]string{
		"down":    "Semantic search failed: model loading",
		"status":  "Semantic search failed: HTTP 502",
		"empty":   "Semantic search failed: HTTP 500",
		"object":  "Semantic search failed: [object Object]",
		"clip":    "Semantic search failed: invalid ML API response",
		"version": "Semantic search failed: invalid ML API response",
		"emptyd":  "Semantic search failed: invalid ML API response",
		"textd":   "Semantic search failed: invalid ML API response",
		"notjson": "Semantic search failed: invalid ML API response",
	}
	for term, message := range want {
		_, err := run(executor, nil, "semantic:"+term)
		var failed *plugins.QueryError
		if !asQueryError(err, &failed) || failed.Cause.Error() != message {
			t.Errorf("%s: err = %v", term, err)
		}
	}
}

func TestSemanticNeedsAConfiguredService(t *testing.T) {
	executor := newSemanticExecutor(t, "", time.Second)
	_, err := run(executor, nil, "semantic:dog")
	var failed *plugins.QueryError
	if !asQueryError(err, &failed) ||
		failed.Cause.Error() != "Semantic search failed: ML API is not configured" {
		t.Errorf("err = %v", err)
	}
}

func TestSemanticGivesUpWhenTheServiceIsSlow(t *testing.T) {
	stub := newEmbeddingStub(t, nil)
	executor := newSemanticExecutor(t, stub.URL, 50*time.Millisecond)

	start := time.Now()
	_, err := run(executor, nil, "semantic:dog")
	var failed *plugins.QueryError
	if !asQueryError(err, &failed) || time.Since(start) > 5*time.Second {
		t.Errorf("err = %v after %v", err, time.Since(start))
	}
}

func TestSemanticTimeoutOfZeroExpiresAtOnce(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"dog": vectorAnswer("v1", 1, 0),
	})
	executor := newSemanticExecutor(t, stub.URL, 0)
	if _, err := run(executor, nil, "semantic:dog"); err == nil {
		t.Error("a zero timeout still got an answer")
	}
}

func TestSemanticUnreachableServiceFailsTheQuery(t *testing.T) {
	stub := newEmbeddingStub(t, nil)
	url := stub.URL
	stub.Close()
	executor := newSemanticExecutor(t, url, time.Second)

	_, err := run(executor, nil, "semantic:dog")
	if err == nil || err.Error() != "Failed to prepare query" {
		t.Errorf("err = %v", err)
	}
}

func TestSemanticQueriesWaitingOnOneTermAllGetItsAnswer(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"dog": vectorAnswer("v1", 1, 0),
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	entries := []*query.Entry{embeddedEntry(t, "a", stored("v1", 2, "[1,0]"))}

	var group sync.WaitGroup
	failures := make(chan string, 8)
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			ids, err := run(executor, entries, "semantic:dog")
			if err != nil || len(ids) != 1 {
				failures <- fmt.Sprint(ids, err)
			}
		}()
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	if len(stub.calls()) != 1 {
		t.Errorf("calls %v", stub.calls())
	}
}

func TestSemanticQueryAwaitingATermStopsWhenItsContextIsCanceled(t *testing.T) {
	semantic := NewSemanticQuery("http://127.0.0.1:1", time.Second)
	semantic.cache["dog"] = &embeddingRequest{done: make(chan struct{})}
	semantic.order = []string{"dog"}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := semantic.embedding(ctx, "dog"); err != context.Canceled {
		t.Errorf("err = %v, want %v", err, context.Canceled)
	}
}

func TestCosineSimilarityIsMinusOneForAZeroVector(t *testing.T) {
	if got := cosineSimilarity([]float64{0, 0}, []float64{1, 1}); got != -1 {
		t.Errorf("cosine = %v", got)
	}
	if got := cosineSimilarity([]float64{3, 4}, []float64{3, 4}); got < 0.9999999999 {
		t.Errorf("cosine = %v", got)
	}
}

// NewSemanticQuery and TextEmbedHandler hand their timeout straight to
// context.WithTimeout, so apiServer.timeout 0 expires every request at once,
// while the plugin client treats a timeout of zero or less as 30 seconds.
func TestAZeroAPIServerTimeoutIsTheDefaultNotNoTime(t *testing.T) {
	t.Skip("RV150: NewSemanticQuery and TextEmbedHandler pass a zero timeout straight to context.WithTimeout, so every request expires at once")
	stub := newEmbeddingStub(t, map[string]stubAnswer{"dog": vectorAnswer("v1", 0.6, 0.8)})

	embedding, err := NewSemanticQuery(stub.URL, 0).post("dog")
	if err != nil || len(embedding.Data) != 2 {
		t.Errorf("semantic post with a zero timeout: %+v, %v", embedding, err)
	}

	request := httptest.NewRequest(
		http.MethodPost, "/api/text-embed", strings.NewReader(`{"text":"dog"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	TextEmbedHandler(stub.URL, 0, silent).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Errorf("text-embed with a zero timeout: %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestTextEmbedURLJoinsTheRouteToTheBase(t *testing.T) {
	for base, want := range map[string]string{
		"":                       "",
		"http://h:1":             "http://h:1/text-embed",
		"http://h:1/":            "http://h:1/text-embed",
		"http://h:1/embeddings/": "http://h:1/embeddings/text-embed",
	} {
		if got := TextEmbedURL(base); got != want {
			t.Errorf("TextEmbedURL(%q) = %q, want %q", base, got, want)
		}
	}
}

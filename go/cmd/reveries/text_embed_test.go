package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// upstream is an inference service that records what it was sent and answers
// with a fixed status and body.
type upstream struct {
	*httptest.Server
	mutex       sync.Mutex
	bodies      []string
	contentType []string
}

func newUpstream(t *testing.T, status int, body string) *upstream {
	t.Helper()
	service := &upstream{}
	service.Server = httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/text-embed" {
				http.NotFound(writer, request)
				return
			}
			sent, _ := io.ReadAll(request.Body)
			service.mutex.Lock()
			service.bodies = append(service.bodies, string(sent))
			service.contentType = append(
				service.contentType, request.Header.Get("Content-Type"),
			)
			service.mutex.Unlock()
			if request.Method != http.MethodPost {
				http.NotFound(writer, request)
				return
			}
			if status == 0 {
				<-request.Context().Done()
				return
			}
			writer.WriteHeader(status)
			_, _ = writer.Write([]byte(body))
		},
	))
	t.Cleanup(service.Close)
	return service
}

func (service *upstream) received() []string {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return append([]string{}, service.bodies...)
}

func apiServer(url, timeout string) string {
	return fmt.Sprintf("extractor:\n  apiServer: {url: '%s', timeout: %s}\n", url, timeout)
}

func postEmbed(
	routes http.Handler, contentType, body string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "http://localhost/text-embed", strings.NewReader(body))
	request.RemoteAddr = loopback
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	recorder := httptest.NewRecorder()
	routes.ServeHTTP(recorder, request)
	return recorder
}

const embedding = `{"model":"siglip","version":"v1","data":[0.5,-1,2e-3]}`

func TestTextEmbedPassesTheServiceAnswerThrough(t *testing.T) {
	cases := []struct {
		status int
		body   string
	}{
		{200, embedding},
		{422, `{"detail":[{"msg":"field required"}]}`},
		{503, `{"error":{"message":"model loading"}}`},
		{200, `"text"`},
	}
	for _, test := range cases {
		service := newUpstream(t, test.status, " "+test.body+"\n")
		routes := newRoutes(t, apiServer(service.URL+"/", "5"))

		recorder := postEmbed(routes, "application/json", `{ "text": "a dog" }`)
		if recorder.Code != test.status || recorder.Body.String() != test.body {
			t.Errorf("%d %s: answered %d %s", test.status, test.body, recorder.Code, recorder.Body)
		}
		if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("content type %q", got)
		}
		if got := service.received(); len(got) != 1 || got[0] != `{"text":"a dog"}` ||
			service.contentType[0] != "application/json" {
			t.Errorf("the service received %q as %q", got, service.contentType)
		}
	}
}

func TestTextEmbedIsAvailableOnlyThroughPost(t *testing.T) {
	service := newUpstream(t, 200, embedding)
	routes := newRoutes(t, apiServer(service.URL, "5"))

	page := call{path: "/text-embed", peer: loopback}.serve(routes)
	if page.Code != http.StatusMethodNotAllowed ||
		!strings.Contains(page.Body.String(), `"code":405`) {
		t.Errorf("GET answered %d %s", page.Code, page.Body)
	}
	if len(service.received()) != 0 {
		t.Errorf("a GET reached the service")
	}
}

func TestTextEmbedAnswers502WhenTheServiceCannotAnswer(t *testing.T) {
	const unavailable = `{"error":{"code":"ml_api_unavailable","message":"ML API is unavailable"}}`
	closed := newUpstream(t, 200, embedding)
	closedURL := closed.URL
	closed.Close()

	cases := map[string]string{
		"not json":  newUpstream(t, 200, "nonsense").URL,
		"empty":     newUpstream(t, 200, "").URL,
		"no answer": newUpstream(t, 204, "").URL,
		"closed":    closedURL,
		"slow":      newUpstream(t, 0, "").URL,
	}
	for name, url := range cases {
		routes := newRoutes(t, apiServer(url, "0.05"))
		recorder := postEmbed(routes, "application/json", `{"text":"dog"}`)
		if recorder.Code != 502 || recorder.Body.String() != unavailable {
			t.Errorf("%s: answered %d %s", name, recorder.Code, recorder.Body)
		}
	}
}

func TestTextEmbedFailuresLogAsErrors(t *testing.T) {
	closed := newUpstream(t, 200, embedding)
	closed.Close()
	gallery := newGallery(t, apiServer(closed.URL, "5"))
	var info, errors bytes.Buffer
	gallery.logger = log.New(&info, "", 0)
	gallery.errorLogger = log.New(&errors, "", 0)

	recorder := postEmbed(gallery.routes(), "application/json", `{"text":"dog"}`)
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", recorder.Code)
	}
	if got := errors.String(); !strings.Contains(got, "Failed to call ML API: ") {
		t.Errorf("error log = %q, want Failed to call ML API", got)
	}
	if got := info.String(); got != "" {
		t.Errorf("info log = %q, want empty", got)
	}
}

func TestTextEmbedAnswers503WithoutAService(t *testing.T) {
	routes := newRoutes(t, "extractor:\n  apiServer: {url: ''}\n")
	recorder := postEmbed(routes, "application/json", `{"text":"dog"}`)
	want := `{"error":{"code":"ml_api_unconfigured","message":"ML API is not configured"}}`
	if recorder.Code != 503 || recorder.Body.String() != want {
		t.Errorf("answered %d %s", recorder.Code, recorder.Body)
	}
}

func TestTextEmbedReadsOnlyAJSONBody(t *testing.T) {
	service := newUpstream(t, 200, embedding)
	routes := newRoutes(t, apiServer(service.URL, "5"))

	cases := []struct {
		contentType, body string
		status            int
		forwarded         string
	}{
		{"text/plain", `{"text":"dog"}`, 200, ""},
		{"", `{"text":"dog"}`, 200, ""},
		{"application/json; charset=utf-8", `[1, 2]`, 200, `[1,2]`},
		{"Application/JSON", `{"text":"dog"}`, 200, `{"text":"dog"}`},
		{"application/json", ``, 200, ""},
		{"application/json", `{"text":`, 400, ""},
		{"application/json", `"text"`, 400, ""},
		{"application/json", `   `, 400, ""},
		{"application/json", `{"a":1}x`, 400, ""},
		{"application/json", `{"text":"` + strings.Repeat("a", 2<<20) + `"}`, 413, ""},
	}
	for _, test := range cases {
		before := len(service.received())
		recorder := postEmbed(routes, test.contentType, test.body)
		label := fmt.Sprintf("%q %.20q", test.contentType, test.body)
		if recorder.Code != test.status {
			t.Errorf("%s: answered %d %s, want %d", label, recorder.Code, recorder.Body, test.status)
			continue
		}
		got := service.received()[before:]
		if test.status != 200 {
			if len(got) != 0 {
				t.Errorf("%s: a refused body reached the service: %q", label, got)
			}
			var failure struct{ Error struct{ Code int } }
			if json.Unmarshal(recorder.Body.Bytes(), &failure) != nil ||
				failure.Error.Code != test.status {
				t.Errorf("%s: error body %s", label, recorder.Body)
			}
			continue
		}
		if len(got) != 1 || got[0] != test.forwarded {
			t.Errorf("%s: forwarded %q, want %q", label, got, test.forwarded)
		}
	}
}

func TestTextEmbedRefusesABodyItCannotReadAs415(t *testing.T) {
	service := newUpstream(t, 200, embedding)
	routes := newRoutes(t, apiServer(service.URL, "5"))

	cases := []struct {
		contentType, encoding string
	}{
		{"application/json; charset=iso-8859-1", ""},
		{"application/json", "gzip"},
		{"application/json", "br"},
		{"application/json; charset=utf-16", "deflate"},
	}
	for _, test := range cases {
		request := httptest.NewRequest(
			http.MethodPost, "http://localhost/text-embed", strings.NewReader(`{"text":"dog"}`),
		)
		request.RemoteAddr = loopback
		request.Header.Set("Content-Type", test.contentType)
		if test.encoding != "" {
			request.Header.Set("Content-Encoding", test.encoding)
		}
		recorder := httptest.NewRecorder()
		routes.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%v: answered %d %s", test, recorder.Code, recorder.Body)
		}
	}
	if got := service.received(); len(got) != 0 {
		t.Errorf("a refused body reached the service: %q", got)
	}
}

func TestTextEmbedBodyAtTheLimitIsRead(t *testing.T) {
	service := newUpstream(t, 200, embedding)
	routes := newRoutes(t, apiServer(service.URL, "5"))

	padding := 1<<20 - len(`{"text":""}`)
	body := `{"text":"` + strings.Repeat("a", padding) + `"}`
	if len(body) != 1<<20 {
		t.Fatalf("body is %d bytes", len(body))
	}
	if recorder := postEmbed(routes, "application/json", body); recorder.Code != 200 {
		t.Errorf("answered %d", recorder.Code)
	}
}

func TestTextEmbedIsBehindAuthentication(t *testing.T) {
	service := newUpstream(t, 200, embedding)
	routes := newRoutes(t, filteredUsers+apiServer(service.URL, "5"))

	request := httptest.NewRequest(http.MethodPost, "http://localhost/text-embed", strings.NewReader(`{}`))
	request.RemoteAddr = remote
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	routes.ServeHTTP(recorder, request)
	if recorder.Code != 401 || len(service.received()) != 0 {
		t.Errorf("answered %d, service saw %q", recorder.Code, service.received())
	}
}

func TestTextEmbedReadsAnEmptyJSONBodyAsAnObject(t *testing.T) {
	service := newUpstream(t, 200, embedding)
	routes := newRoutes(t, apiServer(service.URL, "5"))

	request := httptest.NewRequest(http.MethodPost, "http://localhost/text-embed", nil)
	request.RemoteAddr = loopback
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Length", "0")
	recorder := httptest.NewRecorder()
	routes.ServeHTTP(recorder, request)
	if got := service.received(); recorder.Code != 200 || len(got) != 1 || got[0] != "{}" {
		t.Errorf("answered %d, service received %q", recorder.Code, got)
	}
}

func retrieverEmbedding(t *testing.T) string {
	t.Helper()
	_, entries, err := readDatabase("../../../tests/fixtures/gallery/database.db")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		files, _ := entry.Fields["files"].([]any)
		file, _ := files[0].(map[string]any)
		if file["filename"] != "golden-retriever.jpg" {
			continue
		}
		stored := entry.Fields["semanticEmbedding"].(map[string]any)
		answer, err := json.Marshal(map[string]any{
			"model": stored["model"], "version": stored["version"], "data": stored["data"],
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(answer)
	}
	t.Fatal("the fixture has no retriever")
	return ""
}

func TestSemanticTermSelectsByTheEmbeddingTheServiceAnswers(t *testing.T) {
	service := newUpstream(t, 200, retrieverEmbedding(t))
	routes := newRoutes(t, apiServer(service.URL, "5"))

	body := readDatabaseBody(t, databaseCall("q=semantic:dog", nil).serve(routes))
	if len(body.Data) == 0 || body.Data[0].Files[0].Filename != "golden-retriever.jpg" {
		t.Errorf("semantic:dog selects %+v, want the retriever first", body.Data)
	}
	if got := service.received(); len(got) != 1 || got[0] != `{"text":"dog"}` {
		t.Errorf("the service received %q", got)
	}

	tagged := readDatabaseBody(t, databaseCall("q="+url.QueryEscape("semantic:dog dog"), nil).serve(routes))
	if len(tagged.Data) != 1 || tagged.Data[0].Files[0].Filename != "golden-retriever.jpg" {
		t.Errorf("semantic:dog dog selects %+v, want the retriever alone", tagged.Data)
	}
}

func TestSemanticTermFailsTheQueryWhenTheServiceIsDown(t *testing.T) {
	routes := newRoutes(t, apiServer("http://127.0.0.1:1", "5"))

	recorder := databaseCall("q=semantic:dog", nil).serve(routes)
	if recorder.Code != 400 {
		t.Fatalf("answered %d: %s", recorder.Code, recorder.Body)
	}
	want := "Failed to filter database with query 'semantic:dog': Error: Failed to prepare query"
	if got := errorMessage(t, recorder); got != want {
		t.Errorf("message %q, want %q", got, want)
	}

	free := readDatabaseBody(t, databaseCall("q=dog", nil).serve(routes))
	if len(free.Data) == 0 {
		t.Error("free text needs no service")
	}
}

package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCORSAnswersPreflightBeforeTheHandler(t *testing.T) {
	called := false
	handler := CORS(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	request := httptest.NewRequest(http.MethodOptions, "/api/database.json", nil)
	request.Header.Set("Origin", "https://example.test")
	request.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent || called {
		t.Fatalf("status = %d, called = %v", response.Code, called)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("allow origin = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Headers"); got != "Authorization, Content-Type" {
		t.Errorf("allow headers = %q", got)
	}
}

func TestCompressionHonorsGzipAndOptOut(t *testing.T) {
	body := strings.Repeat("reveries ", 300)
	handler := Compression(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(body))
	}))

	for _, test := range []struct {
		name       string
		accept     string
		noCompress string
		encoding   string
	}{
		{name: "gzip", accept: "br, gzip", encoding: "gzip"},
		{name: "quality zero", accept: "gzip;q=0"},
		{name: "request opt out", accept: "gzip", noCompress: "true"},
		{name: "no accepted encoding"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/database.json", nil)
			request.Header.Set("Accept-Encoding", test.accept)
			request.Header.Set("X-No-Compression", test.noCompress)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if got := response.Header().Get("Content-Encoding"); got != test.encoding {
				t.Fatalf("content encoding = %q, want %q", got, test.encoding)
			}
			if test.encoding == "gzip" {
				reader, err := gzip.NewReader(response.Body)
				if err != nil {
					t.Fatal(err)
				}
				decoded, err := io.ReadAll(reader)
				if err != nil {
					t.Fatal(err)
				}
				if string(decoded) != body {
					t.Fatal("decoded body differs")
				}
			} else if response.Body.String() != body {
				t.Fatal("plain body differs")
			}
		})
	}
}

func TestCompressionPreservesStreamsRangesAndHead(t *testing.T) {
	body := strings.Repeat("stream ", 300)
	for _, test := range []struct {
		name   string
		method string
		path   string
		serve  func(http.ResponseWriter)
	}{
		{
			name: "event stream", method: http.MethodGet, path: "/api/events/stream",
			serve: func(writer http.ResponseWriter) {
				writer.Header().Set("Content-Type", "text/event-stream")
				writer.Header().Set("Content-Encoding", "none")
				_, _ = writer.Write([]byte(body))
				writer.(http.Flusher).Flush()
			},
		},
		{
			name: "range", method: http.MethodGet, path: "/files/a.jpg",
			serve: func(writer http.ResponseWriter) {
				writer.Header().Set("Content-Type", "text/plain")
				writer.Header().Set("Content-Range", "bytes 0-3/10")
				writer.WriteHeader(http.StatusPartialContent)
				_, _ = writer.Write([]byte(body))
			},
		},
		{
			name: "head", method: http.MethodHead, path: "/api/database.json",
			serve: func(writer http.ResponseWriter) {
				writer.Header().Set("Content-Type", "application/json")
				_, _ = writer.Write([]byte(body))
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := Compression(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				test.serve(writer)
			}))
			request := httptest.NewRequest(test.method, test.path, nil)
			request.Header.Set("Accept-Encoding", "gzip")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if got := response.Header().Get("Content-Encoding"); got == "gzip" {
				t.Fatalf("content encoding = %q", got)
			}
		})
	}
}

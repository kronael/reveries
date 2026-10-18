package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllowedHostsPassesThePublicHostLocalhostAndIPLiterals(t *testing.T) {
	handler := AllowedHosts("https://krons.cx/reveries/", http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusNoContent)
		}))
	for host, want := range map[string]int{
		"krons.cx":                 http.StatusNoContent,
		"KRONS.cx:443":             http.StatusNoContent,
		"localhost":                http.StatusNoContent,
		"localhost:3000":           http.StatusNoContent,
		"127.0.0.1:49179":          http.StatusNoContent,
		"[::1]:3000":               http.StatusNoContent,
		"[::1]":                    http.StatusNoContent,
		"192.168.1.20":             http.StatusNoContent,
		"rebind.evil.example":      http.StatusMisdirectedRequest,
		"rebind.evil.example:3000": http.StatusMisdirectedRequest,
		"krons.cx.evil.example":    http.StatusMisdirectedRequest,
		"":                         http.StatusMisdirectedRequest,
	} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Host = host
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want {
			t.Errorf("Host %q: status %d, want %d", host, response.Code, want)
		}
	}
}

func TestAllowedHostsWithoutAPublicURLStillRefusesNames(t *testing.T) {
	handler := AllowedHosts("", http.NotFoundHandler())
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Host = "krons.cx"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusMisdirectedRequest {
		t.Errorf("status %d, want 421", response.Code)
	}
}

func TestPublicOrigin(t *testing.T) {
	for url, want := range map[string]string{
		"":                           "",
		"https://krons.cx/reveries/": "https://krons.cx",
		"http://localhost:3000":      "http://localhost:3000",
	} {
		got, err := PublicOrigin(url)
		if err != nil || got != want {
			t.Errorf("PublicOrigin(%q) = %q, %v; want %q", url, got, err, want)
		}
	}
	for _, url := range []string{"krons.cx/reveries", "ftp://krons.cx", "https://"} {
		if got, err := PublicOrigin(url); err == nil {
			t.Errorf("PublicOrigin(%q) = %q, want an error", url, got)
		}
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

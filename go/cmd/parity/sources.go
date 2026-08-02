package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type sourcesRequest struct {
	Operation string          `json:"operation"`
	Sources   []sourcesConfig `json:"sources"`
	Method    string          `json:"method"`
	Path      string          `json:"path"`
	Range     string          `json:"range"`

	Requests []sourcesRequest `json:"requests"`
}

type sourcesConfig struct {
	Index        string `json:"index"`
	Dir          string `json:"dir"`
	Offline      bool   `json:"offline"`
	Downloadable bool   `json:"downloadable"`
}

func handleSources(decoder *json.Decoder) (any, error) {
	var request sourcesRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode sources request: %w", err)
	}
	return runSources(request)
}

func runSources(request sourcesRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runSources(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "listSources":
		return map[string]any{
			"data": server.ListSources(toDownloadable(request.Sources)),
		}, nil
	case "resolveFile":
		resolved := server.ResolveSourceFile(
			toDownloadable(request.Sources), request.Method, request.Path,
			func(file string) bool {
				info, err := os.Stat(file)
				return err == nil && info.Mode().IsRegular()
			},
		)
		// A served file goes through a real handler so range requests are
		// answered by the same machinery a server would use.
		if resolved.Status != 200 {
			return map[string]any{
				"status":       resolved.Status,
				"message":      resolved.Message,
				"body":         "",
				"contentRange": nil,
				"acceptRanges": nil,
			}, nil
		}
		return serveSourceFile(resolved.File, request.Range)
	default:
		return nil, fmt.Errorf("unknown sources operation %q", request.Operation)
	}
}

// serveSourceFile answers one request for a resolved file, including a range.
func serveSourceFile(file string, rangeHeader string) (any, error) {
	handler := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, reader *http.Request) {
			server.ServeSourceFile(writer, reader, file)
		},
	))
	defer handler.Close()

	request, err := http.NewRequest(http.MethodGet, handler.URL, nil)
	if err != nil {
		return nil, err
	}
	if rangeHeader != "" {
		request.Header.Set("Range", rangeHeader)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"status":       response.StatusCode,
		"message":      "",
		"body":         string(body),
		"contentRange": optionalHeader(response.Header.Get("Content-Range")),
		"acceptRanges": optionalHeader(response.Header.Get("Accept-Ranges")),
	}, nil
}

func optionalHeader(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func toDownloadable(sources []sourcesConfig) []server.DownloadableSource {
	configured := make([]server.Source, len(sources))
	for index, source := range sources {
		configured[index] = server.Source{
			Index:        source.Index,
			Dir:          source.Dir,
			Offline:      source.Offline,
			Downloadable: source.Downloadable,
		}
	}
	return server.DownloadableSources(configured)
}

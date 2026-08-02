package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type sourcesRequest struct {
	Operation string          `json:"operation"`
	Sources   []sourcesConfig `json:"sources"`
	Method    string          `json:"method"`
	Path      string          `json:"path"`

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
		// A served file is compared by its bytes, which is all the route
		// exposes on success.
		body := ""
		if resolved.Status == 200 {
			content, err := os.ReadFile(resolved.File)
			if err != nil {
				return nil, err
			}
			body = string(content)
		}
		return map[string]any{
			"status":  resolved.Status,
			"message": resolved.Message,
			"body":    body,
		}, nil
	default:
		return nil, fmt.Errorf("unknown sources operation %q", request.Operation)
	}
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

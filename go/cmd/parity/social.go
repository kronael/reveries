package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

const socialPage = "<html><head><title>x</title></head><body></body></html>"

type socialRequest struct {
	Operation string `json:"operation"`

	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Config  socialConfig      `json:"config"`
	Entry   *socialEntry      `json:"entry"`

	Requests []socialRequest `json:"requests"`
}

type socialConfig struct {
	Server struct {
		BasePath  string `json:"basePath"`
		PublicURL string `json:"publicUrl"`
	} `json:"server"`
}

type socialEntry struct {
	ID           string            `json:"id"`
	Files        []socialEntryFile `json:"files"`
	Previews     []string          `json:"previews"`
	Model        string            `json:"model"`
	ISO          string            `json:"iso"`
	ShutterSpeed string            `json:"shutterSpeed"`
	Aperture     string            `json:"aperture"`
	FocalLength  string            `json:"focalLength"`
	Width        string            `json:"width"`
	Height       string            `json:"height"`
}

type socialEntryFile struct {
	Filename string `json:"filename"`
}

func handleSocial(decoder *json.Decoder) (any, error) {
	var request socialRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode social request: %w", err)
	}
	return runSocial(request)
}

func runSocial(request socialRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runSocial(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "socialMetaTags":
		return runSocialRender(request)
	default:
		return nil, fmt.Errorf("unknown social operation %q", request.Operation)
	}
}

// runSocialRender mirrors the middleware: only a share or view path with a
// well formed id and a matching entry injects meta tags.
func runSocialRender(request socialRequest) (any, error) {
	body := socialPage
	if request.Entry != nil && server.IsShareID(pathID(request.Path)) {
		metaRequest := server.MetaRequest{
			Protocol:  "http",
			Host:      request.Headers["host"],
			BasePath:  request.Config.Server.BasePath,
			PublicURL: request.Config.Server.PublicURL,
		}
		tags := server.SocialMetaTags(toMetaEntry(*request.Entry), metaRequest)
		body = server.InjectSocialMetaTags(body, tags)
	}

	head := body[strings.Index(body, "<head>")+len("<head>") : strings.Index(body, "</head>")]
	return map[string]any{"head": head, "injected": body != socialPage}, nil
}

// pathID reports the entry id of a route the middleware is mounted on. The
// router registers /view/:id and /share/:id only.
func pathID(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 || (parts[0] != "view" && parts[0] != "share") {
		return ""
	}
	return parts[1]
}

func toMetaEntry(entry socialEntry) server.MetaEntry {
	files := make([]string, len(entry.Files))
	for index, file := range entry.Files {
		files[index] = file.Filename
	}
	return server.MetaEntry{
		ID:           entry.ID,
		Files:        files,
		Previews:     entry.Previews,
		Model:        entry.Model,
		ISO:          entry.ISO,
		ShutterSpeed: entry.ShutterSpeed,
		Aperture:     entry.Aperture,
		FocalLength:  entry.FocalLength,
		Width:        entry.Width,
		Height:       entry.Height,
	}
}

package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

// webappPage mirrors the index fixture the oracle harness installs.
const webappPage = `<html><head><base href="/">` +
	`<script>window.__homeGallery={}</script>` +
	`</head><body></body></html>`

type webappRequest struct {
	Operation           string          `json:"operation"`
	BasePath            string          `json:"basePath"`
	InjectRemoteConsole bool            `json:"injectRemoteConsole"`
	State               json.RawMessage `json:"state"`
	Page                string          `json:"page"`

	Requests []webappRequest `json:"requests"`
}

func handleWebapp(decoder *json.Decoder) (any, error) {
	var request webappRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode webapp request: %w", err)
	}

	if request.Operation == "batch" {
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			results[index] = renderWebapp(nested)
		}
		return map[string]any{"results": results}, nil
	}
	return renderWebapp(request), nil
}

func renderWebapp(request webappRequest) any {
	state := string(request.State)
	if state == "" {
		state = "undefined"
	}

	page := request.Page
	if page == "" {
		page = webappPage
	}
	body := server.InjectWebapp(page, server.WebappState{
		BasePath:            request.BasePath,
		InjectRemoteConsole: request.InjectRemoteConsole,
		SerializedState:     state,
	})

	headers := map[string]string{}
	for _, header := range server.WebappHeaders() {
		headers[header[0]] = header[1]
	}
	return map[string]any{
		"body":         body,
		"contentType":  headers["Content-Type"],
		"cacheControl": headers["Cache-Control"],
	}
}

package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type apiErrorRequest struct {
	Operation string `json:"operation"`
	Code      int    `json:"code"`
	Message   string `json:"message"`

	Requests []apiErrorRequest `json:"requests"`
}

type serverEventsRequest struct {
	Events []map[string]any `json:"events"`
	Stream bool             `json:"stream"`
}

func handleServerEvents(decoder *json.Decoder) (any, error) {
	var request serverEventsRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode server events request: %w", err)
	}

	if request.Stream {
		headers := map[string]string{}
		for _, header := range server.EventStreamHeaders() {
			headers[header[0]] = header[1]
		}
		return map[string]any{
			"status":          200,
			"contentType":     headers["Content-Type"],
			"connection":      headers["Connection"],
			"cacheControl":    headers["Cache-Control"],
			"contentEncoding": headers["Content-Encoding"],
		}, nil
	}

	results := []map[string]any{}
	for _, event := range request.Events {
		if server.IsValidServerEvent(event) {
			results = append(results, map[string]any{"status": 201, "body": ""})
			continue
		}
		body, err := server.ErrorBody(400, "Invalid event data")
		if err != nil {
			return nil, err
		}
		results = append(results, map[string]any{"status": 400, "body": body})
	}
	return map[string]any{"results": results}, nil
}

func handleAPIError(decoder *json.Decoder) (any, error) {
	var request apiErrorRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode api error request: %w", err)
	}
	return runAPIError(request)
}

func runAPIError(request apiErrorRequest) (any, error) {
	if request.Operation == "batch" {
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runAPIError(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	}

	body, err := server.ErrorBody(request.Code, request.Message)
	if err != nil {
		return nil, err
	}
	return map[string]any{"status": request.Code, "body": body}, nil
}

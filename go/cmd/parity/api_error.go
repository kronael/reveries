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

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type textEmbedRequest struct {
	URL     string          `json:"url"`
	Timeout float64         `json:"timeout"`
	Cases   []textEmbedCase `json:"cases"`
}

// textEmbedCase is one request to the route: its content type, when it has
// one, and the body a client sent with the length it declared.
type textEmbedCase struct {
	ContentType *string `json:"contentType"`
	Body        string  `json:"body"`
}

type textEmbedResult struct {
	Status int `json:"status"`
	Body   any `json:"body"`
}

func handleTextEmbed(decoder *json.Decoder) (any, error) {
	var request textEmbedRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode text embed request: %w", err)
	}

	handler := server.TextEmbedHandler(
		request.URL,
		time.Duration(request.Timeout*float64(time.Second)),
		func(string, ...any) {},
	)
	results := make([]textEmbedResult, len(request.Cases))
	for index, test := range request.Cases {
		call := httptest.NewRequest(
			http.MethodPost, "/text-embed", strings.NewReader(test.Body),
		)
		call.Header.Set("Content-Length", strconv.Itoa(len(test.Body)))
		if test.ContentType != nil {
			call.Header.Set("Content-Type", *test.ContentType)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, call)

		var body any = recorder.Body.String()
		var parsed any
		if json.Unmarshal(recorder.Body.Bytes(), &parsed) == nil {
			body = parsed
		}
		results[index] = textEmbedResult{Status: recorder.Code, Body: body}
	}
	return map[string]any{"results": results}, nil
}

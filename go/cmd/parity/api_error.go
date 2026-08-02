package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/common"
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

type sanitizeRequest struct {
	Cases []sanitizeCase `json:"cases"`
	Pages []pageCase     `json:"pages"`
}

type sanitizeCase struct {
	Value        any     `json:"value"`
	Min          float64 `json:"min"`
	Max          float64 `json:"max"`
	DefaultValue float64 `json:"defaultValue"`
}

type pageCase struct {
	Offset any     `json:"offset"`
	Limit  any     `json:"limit"`
	Length float64 `json:"length"`
}

func handleSanitize(decoder *json.Decoder) (any, error) {
	var request sanitizeRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode sanitize request: %w", err)
	}

	values := []any{}
	for _, testCase := range request.Cases {
		values = append(values, wireNumber(server.SanitizeInt(
			testCase.Value, testCase.Min, testCase.Max, testCase.DefaultValue,
		)))
	}
	pages := []map[string]any{}
	for _, page := range request.Pages {
		derived := server.DatabasePageOf(page.Offset, page.Limit, page.Length)
		pages = append(pages, map[string]any{
			"offset": wireNumber(derived.Offset),
			"limit":  wireNumber(derived.Limit),
		})
	}
	return map[string]any{"values": values, "pages": pages}, nil
}

type cacheRequest struct {
	Duration float64        `json:"duration"`
	Requests []cacheAttempt `json:"requests"`
}

type cacheAttempt struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Status   int    `json:"status"`
	Body     string `json:"body"`
	Clear    bool   `json:"clear"`
}

func handleCache(decoder *json.Decoder) (any, error) {
	var request cacheRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cache request: %w", err)
	}

	cache := server.NewResponseCache(request.Duration, nil)
	bodies := []string{}
	handled := 0

	for _, attempt := range request.Requests {
		if attempt.Clear {
			cache.Clear()
			bodies = append(bodies, "")
			continue
		}

		key := server.ResponseCacheKey(attempt.URL, attempt.Username)
		if cached, ok := cache.Get(key); ok {
			bodies = append(bodies, cached)
			continue
		}

		// A miss reaches the handler, which is what the count reports.
		handled++
		status := attempt.Status
		if status == 0 {
			status = 200
		}
		if server.CacheableStatus(status) {
			cache.Put(key, attempt.Body)
		}
		bodies = append(bodies, attempt.Body)
	}

	return map[string]any{"bodies": bodies, "handled": handled}, nil
}

type queryContextRequest struct {
	Requests []struct {
		Method        string `json:"method"`
		ForwardedFor  string `json:"forwardedFor"`
		RemoteAddress string `json:"remoteAddress"`
		IgnoreAuth    any    `json:"ignoreAuth"`
		Username      string `json:"username"`
	} `json:"requests"`
}

func handleQueryContext(decoder *json.Decoder) (any, error) {
	var request queryContextRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query context request: %w", err)
	}

	results := []any{}
	for _, entry := range request.Requests {
		plugin, ok := server.QueryContextRequest(server.RequestInfo{
			Method:        entry.Method,
			ForwardedFor:  entry.ForwardedFor,
			RemoteAddress: entry.RemoteAddress,
			IgnoreAuth:    entry.IgnoreAuth,
			Username:      entry.Username,
		})
		if !ok {
			results = append(results, false)
			continue
		}
		results = append(results, map[string]any{
			"remoteAddress": plugin.RemoteAddress,
			"ignoreAuth":    plugin.IgnoreAuth,
			"username":      plugin.Username,
		})
	}
	return map[string]any{"requests": results}, nil
}

type databaseRouteRequest struct {
	Database []wireValue `json:"database"`
	Entries  []wireValue `json:"entries"`
	Offset   any         `json:"offset"`
	Limit    any         `json:"limit"`
	Loaded   bool        `json:"loaded"`
}

func handleDatabaseRoute(decoder *json.Decoder) (any, error) {
	var request databaseRouteRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode database route request: %w", err)
	}

	if !request.Loaded {
		body, err := server.ErrorBody(404, server.DatabaseNotLoadedMessage)
		if err != nil {
			return nil, err
		}
		return map[string]any{"status": 404, "body": body}, nil
	}

	database := &common.JSObject{}
	for _, value := range request.Database {
		decoded, err := value.decode()
		if err != nil {
			return nil, err
		}
		object, ok := decoded.(common.JSObject)
		if !ok {
			return nil, fmt.Errorf("database is not an object")
		}
		database = &object
	}

	entries := []any{}
	for _, value := range request.Entries {
		decoded, err := value.decode()
		if err != nil {
			return nil, err
		}
		entries = append(entries, decoded)
	}

	paginated := server.DatabasePaginated(request.Offset, request.Limit)
	page := server.DatabasePageOf(request.Offset, request.Limit, float64(len(entries)))
	shown := entries
	if paginated {
		shown = server.SliceEntries(entries, page)
	}

	body := server.DatabaseResponseBody(database, shown, page, paginated)
	serialised, err := common.Serialize(*body)
	if err != nil {
		return nil, err
	}
	return map[string]any{"status": 200, "body": serialised}, nil
}

type firstEntriesRequest struct {
	Entries  []wireValue `json:"entries"`
	Count    float64     `json:"count"`
	Username string      `json:"username"`
	Fail     bool        `json:"fail"`
}

func handleFirstEntries(decoder *json.Decoder) (any, error) {
	var request firstEntriesRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode first entries request: %w", err)
	}

	entries := []any{}
	for _, value := range request.Entries {
		decoded, err := value.decode()
		if err != nil {
			return nil, err
		}
		entries = append(entries, decoded)
	}

	first := server.FirstEntries(entries, request.Count, func(all []any) ([]any, error) {
		if request.Fail {
			return nil, errors.New("query failed")
		}
		return all, nil
	})

	serialised := make([]string, len(first))
	for index, entry := range first {
		text, err := common.Serialize(entry)
		if err != nil {
			return nil, err
		}
		serialised[index] = text
	}
	return map[string]any{"entries": serialised}, nil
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

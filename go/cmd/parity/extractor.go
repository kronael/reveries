package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/extractor"
)

type extractorRequest struct {
	Operation string `json:"operation"`

	Options  extractorOptionsRequest   `json:"options"`
	Entries  []extractorEntryRequest   `json:"entries"`
	Response []extractorScriptResponse `json:"responses"`

	Data any `json:"data"`

	Requests []extractorRequest `json:"requests"`
}

type extractorOptionsRequest struct {
	Name                 string   `json:"name"`
	APIPath              string   `json:"apiPath"`
	EntrySuffix          string   `json:"entrySuffix"`
	ImagePreviewSuffixes []string `json:"imagePreviewSuffixes"`
	Timeout              float64  `json:"timeout"`
	Validate             string   `json:"validate"`
}

type extractorEntryRequest struct {
	SHA1Sum   string   `json:"sha1sum"`
	IndexName string   `json:"indexName"`
	Filename  string   `json:"filename"`
	Type      string   `json:"type"`
	Files     []string `json:"files"`
	Preview   string   `json:"preview"`
}

func (request extractorEntryRequest) entry() *extractor.Entry {
	return &extractor.Entry{
		SHA1Sum:   request.SHA1Sum,
		IndexName: request.IndexName,
		Filename:  request.Filename,
		Type:      request.Type,
	}
}

type extractorScriptResponse struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}

// scriptStorage answers from the file list of the scenario and records writes.
type scriptStorage struct {
	files   map[string]map[string]bool
	preview map[string]string
	writes  []map[string]any
}

func (storage *scriptStorage) HasFile(entry *extractor.Entry, suffix string) bool {
	return storage.files[entry.String()][suffix]
}

func (storage *scriptStorage) ReadFile(
	entry *extractor.Entry,
	suffix string,
) ([]byte, error) {
	return []byte(storage.preview[entry.String()]), nil
}

func (storage *scriptStorage) WriteFile(
	entry *extractor.Entry,
	suffix string,
	data any,
) error {
	storage.writes = append(storage.writes, map[string]any{
		"entry":  entry.String(),
		"suffix": suffix,
		"data":   data,
	})
	storage.files[entry.String()][suffix] = true
	return nil
}

type extractorLog struct {
	messages []map[string]string
}

func (log *extractorLog) Debug(message string) { log.record("debug", message) }
func (log *extractorLog) Info(message string)  { log.record("info", message) }
func (log *extractorLog) Warn(message string)  { log.record("warn", message) }
func (log *extractorLog) Error(message string) { log.record("error", message) }

func (log *extractorLog) record(level, message string) {
	log.messages = append(log.messages, map[string]string{
		"level": level,
		"msg":   message,
	})
}

func handleExtractor(decoder *json.Decoder) (any, error) {
	var request extractorRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode extractor request: %w", err)
	}
	return runExtractor(request)
}

func runExtractor(request extractorRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runExtractor(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "validateSiglip":
		if err := extractor.ValidateSigLIPEmbedding(request.Data); err != nil {
			return map[string]any{"valid": false, "error": common.JSError(err)}, nil
		}
		return map[string]any{"valid": true, "error": nil}, nil
	case "apiEntry":
		return runExtractorScenario(request)
	default:
		return nil, fmt.Errorf("unknown extractor operation %q", request.Operation)
	}
}

// runExtractorScenario drives entries through the API extractor against a local
// server that replays the scripted responses in order.
func runExtractorScenario(request extractorRequest) (any, error) {
	storage := &scriptStorage{
		files:   map[string]map[string]bool{},
		preview: map[string]string{},
	}
	for _, entry := range request.Entries {
		files := map[string]bool{}
		for _, file := range entry.Files {
			files[file] = true
		}
		storage.files[entry.entry().String()] = files
		storage.preview[entry.entry().String()] = entry.Preview
	}

	var mutex sync.Mutex
	served := 0
	requests := []map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, reader *http.Request) {
			body, _ := io.ReadAll(reader.Body)

			mutex.Lock()
			defer mutex.Unlock()
			requests = append(requests, map[string]any{
				"path":        reader.URL.Path,
				"method":      reader.Method,
				"contentType": reader.Header.Get("Content-Type"),
				"body":        string(body),
			})

			response := extractorScriptResponse{Status: 200, Body: "{}"}
			if served < len(request.Response) {
				response = request.Response[served]
			}
			served++
			writer.WriteHeader(response.Status)
			fmt.Fprint(writer, response.Body)
		},
	))
	defer server.Close()

	log := &extractorLog{}
	options := extractor.APIServerOptions{
		Name:                 request.Options.Name,
		APIServerURL:         server.URL,
		APIPath:              request.Options.APIPath,
		ImagePreviewSuffixes: request.Options.ImagePreviewSuffixes,
		EntrySuffix:          request.Options.EntrySuffix,
		Concurrent:           1,
		Timeout:              request.Options.Timeout,
	}
	if request.Options.Validate == "siglip" {
		options.ValidateResponse = extractor.ValidateSigLIPEmbedding
	}

	api := extractor.NewAPIServerEntry(storage, options, nil, log)
	for _, entry := range request.Entries {
		api.Process(entry.entry())
	}

	writes := storage.writes
	if writes == nil {
		writes = []map[string]any{}
	}
	messages := log.messages
	if messages == nil {
		messages = []map[string]string{}
	}
	// The error budget is not reported: the TypeScript closure does not
	// expose it. Scenarios observe it through the requests that stop once
	// the threshold is passed.
	return map[string]any{
		"requests": requests,
		"writes":   writes,
		"logs":     messages,
	}, nil
}

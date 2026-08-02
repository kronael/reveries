// Package extractor ports the extraction gate: the media API client that talks
// to the Python inference service, its failure accounting, and the response
// contracts the pipeline validates.
package extractor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

// ErrorThreshold is the number of consecutive failures after which an API
// extractor stops processing entries.
const ErrorThreshold = 5

// PublicAPIServer is the hosted inference service the extractor warns about.
const PublicAPIServer = "https://api.home-gallery.org"

// DocumentationURL is quoted in that warning.
const DocumentationURL = "https://home-gallery.org/docs/index.html"

// APILogModule is the @home-gallery/logger module name this client logs under.
const APILogModule = "extractor.apiEntry"

// Entry is the media entry an API extractor processes.
type Entry struct {
	SHA1Sum   string
	IndexName string
	Filename  string
	Type      string
}

// String renders the entry the way a storage entry stringifies inside a log
// message: the first seven checksum characters, the index, and the filename.
func (entry *Entry) String() string {
	checksum := entry.SHA1Sum
	if len(checksum) > 7 {
		checksum = checksum[:7]
	}
	return checksum + ":" + entry.IndexName + ":" + entry.Filename
}

// Storage is the narrow storage contract an API extractor receives.
type Storage interface {
	HasFile(entry *Entry, suffix string) bool
	ReadFile(entry *Entry, suffix string) ([]byte, error)
	WriteFile(entry *Entry, suffix string, data any) error
}

// APIServerOptions configures one API extractor.
type APIServerOptions struct {
	Name                 string
	APIServerURL         string
	APIPath              string
	ImagePreviewSuffixes []string
	EntrySuffix          string
	Concurrent           int
	// Timeout is in seconds, as the gallery configuration states it.
	Timeout          float64
	ValidateResponse func(data any) error
}

// APIServerEntry extracts one API result per entry and keeps the shared error
// budget that disables the extractor after repeated failures.
type APIServerEntry struct {
	storage       Storage
	options       APIServerOptions
	client        *http.Client
	log           LogSink
	currentErrors int
}

// LogSink receives the messages the TypeScript module writes through
// @home-gallery/logger. A nil sink drops them.
type LogSink interface {
	Debug(message string)
	Info(message string)
	Warn(message string)
	Error(message string)
}

// NewAPIServerEntry builds an extractor. A nil client uses one whose timeout
// follows the configured seconds, matching the request options.
func NewAPIServerEntry(
	storage Storage,
	options APIServerOptions,
	client *http.Client,
	log LogSink,
) *APIServerEntry {
	if client == nil {
		client = &http.Client{Timeout: timeoutDuration(options.Timeout)}
	}
	return &APIServerEntry{
		storage: storage,
		options: options,
		client:  client,
		log:     log,
	}
}

// timeoutDuration mirrors `timeout * 1000` milliseconds.
func timeoutDuration(timeout float64) time.Duration {
	milliseconds := timeout * 1000
	if math.IsNaN(milliseconds) || milliseconds <= 0 {
		return 0
	}
	return time.Duration(milliseconds) * time.Millisecond
}

// EntryFileBySuffixes reports the first suffix the storage holds for an entry.
func EntryFileBySuffixes(
	storage Storage,
	entry *Entry,
	suffixes []string,
) (string, bool) {
	for _, suffix := range suffixes {
		if storage.HasFile(entry, suffix) {
			return suffix, true
		}
	}
	return "", false
}

// Test reports whether an entry still needs this API result.
//
// The error budget is checked first, so a disabled extractor skips every
// remaining entry without touching storage.
func (api *APIServerEntry) Test(entry *Entry) bool {
	if api.currentErrors > ErrorThreshold {
		return false
	}
	_, hasPreview := EntryFileBySuffixes(
		api.storage, entry, api.options.ImagePreviewSuffixes,
	)
	if !hasPreview || api.storage.HasFile(entry, api.options.EntrySuffix) {
		return false
	}
	return entry.Type == "image" || entry.Type == "rawImage"
}

// CurrentErrors reports the error budget spent so far.
func (api *APIServerEntry) CurrentErrors() int {
	return api.currentErrors
}

// Process runs one entry when Test accepts it and records the outcome in the
// error budget. A task failure is logged, never returned: the TypeScript facade
// swallows it so the pipeline continues.
func (api *APIServerEntry) Process(entry *Entry) {
	if !api.Test(entry) {
		return
	}

	if err := api.task(entry); err != nil {
		api.logWarn(fmt.Sprintf(
			"Failed to fetch %s for %s: %s",
			api.options.Name, entry, JSError(err),
		))
		api.currentErrors++
		if api.currentErrors > ErrorThreshold {
			api.logWarn(fmt.Sprintf(
				"Too many errors. Skip processing of %s", api.options.Name,
			))
		}
		return
	}

	if api.currentErrors > 0 {
		api.currentErrors--
	}
}

func (api *APIServerEntry) task(entry *Entry) error {
	suffix, _ := EntryFileBySuffixes(
		api.storage, entry, api.options.ImagePreviewSuffixes,
	)
	buffer, err := api.storage.ReadFile(entry, suffix)
	if err != nil {
		return err
	}

	data, err := api.fetch(buffer)
	if err != nil {
		return err
	}
	if api.options.ValidateResponse != nil {
		if err := api.options.ValidateResponse(data); err != nil {
			return err
		}
	}
	if err := api.storage.WriteFile(entry, api.options.EntrySuffix, data); err != nil {
		return err
	}

	api.logDebug(fmt.Sprintf("Fetched %s for %s", api.options.Name, entry))
	return nil
}

// fetch posts the preview and decodes the response.
//
// A transport failure is reported before the status, and the status before the
// body, matching the promise chain of the TypeScript client.
func (api *APIServerEntry) fetch(buffer []byte) (any, error) {
	url := api.options.APIServerURL + api.options.APIPath
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(buffer))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "image/jpeg")

	response, err := api.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, &StatusError{StatusCode: response.StatusCode}
	}

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	return ParseResponseBody(body)
}

// JSError renders an error the way a JavaScript template literal renders an
// Error instance, which is how the failure message embeds it.
func JSError(err error) string {
	return "Error: " + err.Error()
}

// StatusError reports a response outside the 2xx range.
type StatusError struct {
	StatusCode int
}

func (err *StatusError) Error() string {
	return fmt.Sprintf("Request was not successful: %d", err.StatusCode)
}

// ParseError reports a body that is not JSON.
type ParseError struct {
	Cause error
}

func (err *ParseError) Error() string {
	return "Failed to parse response body as json"
}

func (err *ParseError) Unwrap() error {
	return err.Cause
}

// ParseResponseBody decodes a response body the way the client does.
func ParseResponseBody(body []byte) (any, error) {
	var data any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, &ParseError{Cause: err}
	}
	return data, nil
}

func (api *APIServerEntry) logDebug(message string) {
	if api.log != nil {
		api.log.Debug(message)
	}
}

func (api *APIServerEntry) logWarn(message string) {
	if api.log != nil {
		api.log.Warn(message)
	}
}

// ValidateSigLIPEmbedding rejects an embedding response that the browser and
// database cannot use.
func ValidateSigLIPEmbedding(data any) error {
	object, _ := data.(map[string]any)

	model, _ := object["model"].(string)
	if model != "siglip" {
		return errInvalidSigLIP
	}
	if _, ok := object["version"].(string); !ok {
		return errInvalidSigLIP
	}
	values, ok := object["data"].([]any)
	if !ok || len(values) == 0 {
		return errInvalidSigLIP
	}
	for _, value := range values {
		number, ok := value.(float64)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return errInvalidSigLIP
		}
	}
	return nil
}

//lint:ignore ST1005 This error is part of the versioned response contract.
var errInvalidSigLIP = errors.New("Invalid SigLIP embedding response")

// APIServerPreviewSizeFilter reports the preview sizes small enough to post.
func APIServerPreviewSizeFilter(size float64) bool {
	return size <= 800
}

// IsDisabled reports whether a feature is listed in the api server disable
// configuration, which accepts either a list or a single feature name.
func IsDisabled(disable any, feature string) bool {
	if values, ok := disable.([]any); ok {
		for _, value := range values {
			if text, ok := value.(string); ok && text == feature {
				return true
			}
		}
		return false
	}
	if disable == nil {
		return false
	}
	text, ok := disable.(string)
	return ok && text == feature
}

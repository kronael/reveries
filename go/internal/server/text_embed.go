package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/common"
)

// textEmbedBodyLimit is the largest request body the route reads, as the
// limit its JSON body parser is configured with.
const textEmbedBodyLimit = 1 << 20

const defaultAPIServerTimeout = 30 * time.Second

// apiServerTimeout is the time the inference service has to answer one
// request; a timeout of zero or less is the plugin client's 30 seconds.
func apiServerTimeout(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		return defaultAPIServerTimeout
	}
	return timeout
}

// TextEmbedURL names the text-embed route of the inference service at
// apiServerURL, or nothing when no service is configured. One trailing slash
// of the base is dropped.
func TextEmbedURL(apiServerURL string) string {
	if apiServerURL == "" {
		return ""
	}
	return strings.TrimSuffix(apiServerURL, "/") + "/text-embed"
}

// WriteError answers with the json body every failing api route sends.
func WriteError(writer http.ResponseWriter, status int, message string) {
	body, err := ErrorBody(status, message)
	if err != nil {
		http.Error(writer, message, status)
		return
	}
	writeJSONBody(writer, status, []byte(body))
}

func writeJSONBody(writer http.ResponseWriter, status int, body []byte) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_, _ = writer.Write(body)
}

type textEmbed struct {
	url     string
	timeout time.Duration
	logf    func(string, ...any)
	client  *http.Client
}

// TextEmbedHandler answers POST text-embed by forwarding the JSON body to the
// inference service at apiServerURL and sending its status and JSON body back.
//
// The body contract accepts only application/json, at most a megabyte, with an
// empty body standing for {}, and nothing but an object or an array. A utf-*
// charset and an identity content encoding are all it reads; any other is a
// 415. A request without a JSON body forwards no body. The forward ends after
// timeout; an unreachable service, a late one and one that does not answer
// JSON are all a 502.
func TextEmbedHandler(
	apiServerURL string, timeout time.Duration, logf func(string, ...any),
) http.Handler {
	return &textEmbed{
		url:     TextEmbedURL(apiServerURL),
		timeout: apiServerTimeout(timeout),
		logf:    logf,
		client:  common.LocalInferenceClient(0),
	}
}

func (embed *textEmbed) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	body, status, err := readJSONBody(request)
	if err != nil {
		WriteError(writer, status, err.Error())
		return
	}
	if embed.url == "" {
		writeJSONBody(writer, http.StatusServiceUnavailable, []byte(
			`{"error":{"code":"ml_api_unconfigured",`+
				`"message":"ML API is not configured"}}`,
		))
		return
	}

	status, answer, err := embed.forward(request.Context(), body)
	if err != nil {
		embed.logf("Failed to call ML API: %s", err)
		writeJSONBody(writer, http.StatusBadGateway, []byte(
			`{"error":{"code":"ml_api_unavailable",`+
				`"message":"ML API is unavailable"}}`,
		))
		return
	}
	writeJSONBody(writer, status, answer)
}

func (embed *textEmbed) forward(
	parent context.Context, body []byte,
) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(parent, embed.timeout)
	defer cancel()

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, embed.url, reader)
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := embed.client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()

	data, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, nil, err
	}
	if !json.Valid(data) {
		return 0, nil, errors.New("the answer is not JSON")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, data); err != nil {
		return 0, nil, err
	}
	return response.StatusCode, compact.Bytes(), nil
}

// readJSONBody reads a request body the way the JSON body parser does. It
// returns no body for a request that carries none or is not JSON, and the
// status and error to answer with for one it refuses.
func readJSONBody(request *http.Request) ([]byte, int, error) {
	hasBody := request.ContentLength != 0 || request.Header.Get("Content-Length") != ""
	if !hasBody || !isJSONRequest(request) {
		return nil, 0, nil
	}
	if charset := requestCharset(request); charset != "" &&
		!strings.HasPrefix(strings.ToLower(charset), "utf-") {
		return nil, http.StatusUnsupportedMediaType,
			fmt.Errorf("unsupported charset %q", strings.ToUpper(charset))
	}
	encoding := strings.ToLower(request.Header.Get("Content-Encoding"))
	if encoding != "" && encoding != "identity" {
		return nil, http.StatusUnsupportedMediaType,
			fmt.Errorf("unsupported content encoding %q", encoding)
	}

	data, err := io.ReadAll(io.LimitReader(request.Body, textEmbedBodyLimit+1))
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("request aborted")
	}
	if len(data) > textEmbedBodyLimit {
		return nil, http.StatusRequestEntityTooLarge, errors.New("request entity too large")
	}
	if len(data) == 0 {
		return []byte("{}"), 0, nil
	}

	first := bytes.TrimLeft(data, " \t\n\r")
	if len(first) == 0 || (first[0] != '{' && first[0] != '[') {
		return nil, http.StatusBadRequest, errors.New("the body is not a JSON object or array")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, data); err != nil {
		return nil, http.StatusBadRequest, errors.New("the body is not valid JSON")
	}
	return compact.Bytes(), 0, nil
}

func isJSONRequest(request *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

func requestCharset(request *http.Request) string {
	_, params, _ := mime.ParseMediaType(request.Header.Get("Content-Type"))
	return params["charset"]
}

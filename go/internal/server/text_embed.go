package server

import (
	"net/http"
	"strings"
	"time"
)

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

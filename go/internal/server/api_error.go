package server

import (
	"encoding/json"
	"strings"
)

// APIError is the body every failing api route sends. Its field order is part
// of the response contract.
type APIError struct {
	Error APIErrorDetail `json:"error"`
}

// APIErrorDetail carries the status code and its message.
type APIErrorDetail struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ErrorBody renders the json body of an api error response.
//
// HTML escaping is disabled because JSON.stringify emits angle brackets and
// ampersands verbatim, and this body is compared byte for byte.
func ErrorBody(code int, message string) (string, error) {
	buffer := &strings.Builder{}
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(APIError{
		Error: APIErrorDetail{Code: code, Message: message},
	}); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buffer.String(), "\n"), nil
}

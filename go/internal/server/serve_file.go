package server

import (
	"net/http"
	"strings"
)

// ServeSourceFile sends an original file, answering range requests.
//
// The standard library handler covers the range arithmetic, but two details of
// its unsatisfiable response differ from the one the gallery sends: the body
// carries an explanation the gallery leaves empty, and Accept-Ranges is
// omitted. Both are corrected so the response matches byte for byte.
func ServeSourceFile(writer http.ResponseWriter, request *http.Request, file string) {
	// A malformed range header is ignored and the whole file is sent, where
	// the standard library would answer that it cannot be satisfied.
	if header := request.Header.Get("Range"); header != "" && !isByteRangeSpec(header) {
		request = request.Clone(request.Context())
		request.Header.Del("Range")
	}

	recorder := &rangeResponse{ResponseWriter: writer}
	http.ServeFile(recorder, request, file)
}

// isByteRangeSpec reports whether a Range header is well formed. Only the
// bytes unit is understood, and every listed range must name a position.
func isByteRangeSpec(header string) bool {
	const prefix = "bytes="
	if !strings.HasPrefix(header, prefix) {
		return false
	}

	specs := strings.Split(header[len(prefix):], ",")
	for _, spec := range specs {
		spec = strings.TrimSpace(spec)
		start, end, found := strings.Cut(spec, "-")
		if !found {
			return false
		}
		if start == "" && end == "" {
			return false
		}
		if !isDigits(start) || !isDigits(end) {
			return false
		}
	}
	return true
}

// isDigits reports whether a range bound is empty or numeric.
func isDigits(value string) bool {
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

// rangeResponse rewrites the unsatisfiable range response.
type rangeResponse struct {
	http.ResponseWriter
	suppressBody bool
}

func (response *rangeResponse) WriteHeader(status int) {
	if status == http.StatusRequestedRangeNotSatisfiable {
		response.suppressBody = true
		response.Header().Set("Accept-Ranges", "bytes")
		response.Header().Set("Content-Length", "0")
	}
	response.ResponseWriter.WriteHeader(status)
}

func (response *rangeResponse) Write(data []byte) (int, error) {
	if response.suppressBody {
		return len(data), nil
	}
	return response.ResponseWriter.Write(data)
}

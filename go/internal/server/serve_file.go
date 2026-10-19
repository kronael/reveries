package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
)

// ServeSourceFile sends an original file, answering range requests.
func ServeSourceFile(writer http.ResponseWriter, request *http.Request, file string) {
	handle, err := os.Open(file)
	if err != nil {
		WriteError(writer, http.StatusNotFound, "File not found")
		return
	}
	// Response is already complete.
	defer handle.Close() //nolint:errcheck
	info, err := handle.Stat()
	if err != nil || !info.Mode().IsRegular() {
		WriteError(writer, http.StatusNotFound, "File not found")
		return
	}
	ServeOpenFile(writer, request, handle, info)
}

// OpenRegularFileInRoot opens one regular file without permitting the path or
func OpenRegularFileInRoot(root, name string) (*os.File, os.FileInfo, error) {
	if name == "" {
		return nil, nil, errors.New("empty file name")
	}
	handle, err := os.OpenInRoot(root, name)
	if err != nil {
		return nil, nil, err
	}
	info, err := handle.Stat()
	if err != nil || !info.Mode().IsRegular() {
		closeErr := handle.Close()
		if err == nil {
			err = errors.New("not a regular file")
		}
		return nil, nil, errors.Join(err, closeErr)
	}
	return handle, info, nil
}

// ServeOpenFile sends an already opened file with range and HEAD support.
func ServeOpenFile(
	writer http.ResponseWriter,
	request *http.Request,
	handle *os.File,
	info os.FileInfo,
) {
	recorder := &rangeResponse{ResponseWriter: writer}
	if header := request.Header.Get("Range"); header != "" {
		if !isByteRangeSpec(header) {
			request = request.Clone(request.Context())
			request.Header.Del("Range")
		} else if isZeroSuffixRange(header) {
			recorder.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", info.Size()))
			recorder.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
	}

	http.ServeContent(recorder, request, info.Name(), info.ModTime(), handle)
}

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

func isZeroSuffixRange(header string) bool {
	for _, spec := range strings.Split(strings.TrimPrefix(header, "bytes="), ",") {
		start, end, _ := strings.Cut(strings.TrimSpace(spec), "-")
		if start != "" || end == "" || strings.Trim(end, "0") != "" {
			return false
		}
	}
	return true
}

func isDigits(value string) bool {
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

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

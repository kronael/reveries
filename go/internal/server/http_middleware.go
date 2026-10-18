package server

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const compressionThreshold = 1024

// PublicOrigin returns the scheme and host of a public URL, or "" when none is
// set. A URL that is not absolute http or https is an error.
func PublicOrigin(publicURL string) (string, error) {
	if publicURL == "" {
		return "", nil
	}
	parsed, err := url.Parse(publicURL)
	if err != nil {
		return "", err
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("%q is not an absolute http or https URL", publicURL)
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

// AllowedHosts answers 421 to a request whose Host, port stripped, is not the
// host of publicURL, localhost or an IP literal. A DNS-rebinding page can only
// send its own domain name.
func AllowedHosts(publicURL string, next http.Handler) http.Handler {
	publicHost := ""
	if parsed, err := url.Parse(publicURL); err == nil {
		publicHost = strings.ToLower(parsed.Hostname())
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		host := strings.ToLower(requestHostName(request.Host))
		if host == "localhost" || net.ParseIP(host) != nil ||
			(publicHost != "" && host == publicHost) {
			next.ServeHTTP(writer, request)
			return
		}
		WriteError(writer, http.StatusMisdirectedRequest, "Host is not allowed")
	})
}

func requestHostName(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return strings.Trim(host, "[]")
}

// Compression sends compressible responses through gzip when the client
// accepts it. Ranges, HEAD, event streams, small bodies, and explicit opt-outs
// keep their original representation.
func Compression(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		response := &compressionResponse{writer: writer, request: request}
		var wrapped http.ResponseWriter = response
		if flusher, ok := writer.(http.Flusher); ok {
			wrapped = &compressionFlusher{compressionResponse: response, flusher: flusher}
		}
		next.ServeHTTP(wrapped, request)
		_ = response.finish()
	})
}

type compressionResponse struct {
	writer    http.ResponseWriter
	request   *http.Request
	status    int
	buffer    bytes.Buffer
	zip       *gzip.Writer
	committed bool
}

func (response *compressionResponse) Header() http.Header {
	return response.writer.Header()
}

func (response *compressionResponse) WriteHeader(status int) {
	if response.status == 0 {
		response.status = status
	}
}

func (response *compressionResponse) Write(data []byte) (int, error) {
	if response.status == 0 {
		response.status = http.StatusOK
	}
	if response.committed {
		return response.destination().Write(data)
	}
	n, err := response.buffer.Write(data)
	if err != nil || response.buffer.Len() < compressionThreshold {
		return n, err
	}
	if err := response.commit(response.shouldCompress()); err != nil {
		return 0, err
	}
	return n, nil
}

func (response *compressionResponse) Unwrap() http.ResponseWriter {
	return response.writer
}

func (response *compressionResponse) finish() error {
	if !response.committed {
		compress := response.buffer.Len() >= compressionThreshold &&
			response.shouldCompress()
		if err := response.commit(compress); err != nil {
			return err
		}
	}
	if response.zip != nil {
		return response.zip.Close()
	}
	return nil
}

func (response *compressionResponse) flush() error {
	if !response.committed {
		if err := response.commit(response.shouldCompress()); err != nil {
			return err
		}
	}
	if response.zip != nil {
		return response.zip.Flush()
	}
	return nil
}

func (response *compressionResponse) commit(compress bool) error {
	if response.committed {
		return nil
	}
	response.committed = true
	if response.status == 0 {
		response.status = http.StatusOK
	}
	if compress {
		response.Header().Set("Content-Encoding", "gzip")
		response.Header().Del("Content-Length")
		addVary(response.Header(), "Accept-Encoding")
		response.zip = gzip.NewWriter(response.writer)
	}
	response.writer.WriteHeader(response.status)
	if response.buffer.Len() == 0 {
		return nil
	}
	_, err := response.destination().Write(response.buffer.Bytes())
	response.buffer.Reset()
	return err
}

func (response *compressionResponse) destination() interface {
	Write([]byte) (int, error)
} {
	if response.zip != nil {
		return response.zip
	}
	return response.writer
}

func (response *compressionResponse) shouldCompress() bool {
	header := response.Header()
	if response.request.Method == http.MethodHead ||
		response.request.Header.Get("Range") != "" ||
		response.request.Header.Get("X-No-Compression") != "" ||
		header.Get("Content-Range") != "" ||
		header.Get("Content-Encoding") != "" ||
		!bodyAllowed(response.status) ||
		!acceptsGzip(response.request.Header.Get("Accept-Encoding")) {
		return false
	}
	contentType := header.Get("Content-Type")
	if contentType == "" && response.buffer.Len() > 0 {
		contentType = http.DetectContentType(response.buffer.Bytes())
	}
	return compressible(contentType)
}

type compressionFlusher struct {
	*compressionResponse
	flusher http.Flusher
}

func (response *compressionFlusher) Flush() {
	_ = response.flush()
	response.flusher.Flush()
}

func acceptsGzip(header string) bool {
	wildcard := false
	for _, value := range strings.Split(header, ",") {
		parts := strings.Split(strings.TrimSpace(value), ";")
		name := strings.TrimSpace(parts[0])
		quality := 1.0
		for _, parameter := range parts[1:] {
			key, raw, found := strings.Cut(strings.TrimSpace(parameter), "=")
			if found && strings.EqualFold(key, "q") {
				parsed, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					quality = 0
				} else {
					quality = parsed
				}
			}
		}
		if strings.EqualFold(name, "gzip") {
			return quality > 0
		}
		if name == "*" && quality > 0 {
			wildcard = true
		}
	}
	return wildcard
}

func compressible(contentType string) bool {
	mediaType, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	return strings.HasPrefix(mediaType, "text/") ||
		strings.Contains(mediaType, "json") ||
		strings.Contains(mediaType, "javascript") ||
		strings.Contains(mediaType, "xml") ||
		strings.Contains(mediaType, "svg") ||
		strings.Contains(mediaType, "font")
}

func bodyAllowed(status int) bool {
	return status >= 200 && status != http.StatusNoContent &&
		status != http.StatusNotModified
}

func addVary(header http.Header, value string) {
	for _, existing := range header.Values("Vary") {
		for _, item := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(item), value) {
				return
			}
		}
	}
	header.Add("Vary", value)
}

// MethodNotAllowed sends the common JSON response for a known path with the
// wrong HTTP method.
func MethodNotAllowed(writer http.ResponseWriter, allowed []string) {
	writer.Header().Set("Allow", strings.Join(allowed, ", "))
	WriteError(writer, http.StatusMethodNotAllowed, fmt.Sprintf(
		"Method is not allowed; use %s", strings.Join(allowed, " or "),
	))
}

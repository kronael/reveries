package main

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/server/pages"
)

// errorPages answers a browser navigation that would get a JSON error with
// the error page instead, under the same status. Requests that do not accept
// text/html keep the JSON.
func (gallery *Gallery) errorPages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.Contains(request.Header.Get("Accept"), "text/html") {
			next.ServeHTTP(writer, request)
			return
		}
		next.ServeHTTP(&errorPageWriter{ResponseWriter: writer, gallery: gallery}, request)
	})
}

type errorPageWriter struct {
	http.ResponseWriter
	gallery  *Gallery
	replaced bool
}

func (writer *errorPageWriter) WriteHeader(status int) {
	header := writer.Header()
	if status < http.StatusBadRequest || !strings.HasPrefix(header.Get("Content-Type"), "application/json") {
		writer.ResponseWriter.WriteHeader(status)
		return
	}
	writer.replaced = true
	header.Del("Content-Length")
	header.Del("Content-Encoding")
	err := pages.Denied(writer.ResponseWriter, status, writer.gallery.errorPage(status))
	if err != nil {
		writer.replaced = false
		writer.ResponseWriter.WriteHeader(status)
	}
}

func (writer *errorPageWriter) Write(body []byte) (int, error) {
	if writer.replaced {
		return len(body), nil
	}
	return writer.ResponseWriter.Write(body)
}

func (writer *errorPageWriter) Flush() {
	if flusher, ok := writer.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (writer *errorPageWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}

func (gallery *Gallery) errorPage(status int) pages.DeniedData {
	back := gallery.publicBase()
	switch {
	case status == http.StatusServiceUnavailable && gallery.notLoaded():
		hint := "The gallery is building its catalog. Reload in a minute."
		if count := gallery.entryCount(); count > 0 {
			hint = "The gallery is building its catalog and has " +
				strconv.Itoa(count) + " entries so far. Reload in a minute."
		}
		return pages.DeniedData{Title: "Importing photos…", Hint: hint}
	case status == http.StatusNotFound:
		return pages.DeniedData{
			Title: "Not found", Hint: "There is nothing at this address.", Back: back,
		}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return pages.DeniedData{
			Title: "No access", Hint: "This account may not open this page.", Back: back,
		}
	}
	return pages.DeniedData{
		Title: "Something went wrong", Hint: "Try again in a moment.", Back: back,
	}
}

func (gallery *Gallery) notLoaded() bool {
	generation := gallery.snapshot()
	return generation == nil || generation.header == nil
}

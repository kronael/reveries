package main

import (
	"net/http"
	"path"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

func methods(next http.Handler, allowed ...string) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		for _, method := range allowed {
			if request.Method == method {
				next.ServeHTTP(writer, request)
				return
			}
		}
		server.MethodNotAllowed(writer, allowed)
	})
}

func rejectUnsafePath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		cleaned := path.Clean(request.URL.Path)
		if strings.HasSuffix(request.URL.Path, "/") && cleaned != "/" {
			cleaned += "/"
		}
		if cleaned != request.URL.Path {
			writeError(writer, http.StatusNotFound, "File not found")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func mountPrefix(prefix string, next http.Handler) http.Handler {
	if prefix == "/" {
		return next
	}
	stripped := http.StripPrefix(prefix, next)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == prefix {
			cloned := request.Clone(request.Context())
			cloned.URL.Path = "/"
			next.ServeHTTP(writer, cloned)
			return
		}
		if strings.HasPrefix(request.URL.Path, prefix+"/") {
			stripped.ServeHTTP(writer, request)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func reservedHTTPPath(path string) bool {
	for _, prefix := range []string{
		"/mcp", "/api", "/files", "/view/files", "/plugins", "/text-embed", "/health", "/ready",
		"/admin", "/auth",
	} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func handleUnknownAPI(writer http.ResponseWriter, _ *http.Request) {
	writeError(writer, http.StatusNotFound, "Unknown API route")
}

func handleUnknownPluginAsset(writer http.ResponseWriter, _ *http.Request) {
	writeError(writer, http.StatusNotFound, "Plugin asset not found")
}

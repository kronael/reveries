package main

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/kronael/reveries/go/internal/server"
)

func (gallery *Gallery) handleFiles(writer http.ResponseWriter, request *http.Request) {
	name, found := strings.CutPrefix(request.URL.Path, "/files/")
	if !found || name == "" {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}

	if face, isFace := strings.CutPrefix(name, "faces/"); isFace {
		gallery.handleFace(writer, request, face)
		return
	}

	id := storageEntryID(name)
	shown, err := gallery.visibility(request, gallery.withTrash(request, gallery.snapshot(), id), []string{id})
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not check access")
		return
	}
	if !shown(id) {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	gallery.serveStored(writer, request, name, gallery.cacheScope(request)+", "+freshness(name))
}

// freshness says how long a browser keeps a stored file without asking. A
// preview is named after the content of its original, so another photo has
// another address. A result, a JSON file, is rewritten under the same name.
func freshness(name string) string {
	if strings.HasSuffix(name, ".json") {
		return "no-cache"
	}
	return "max-age=86400"
}

func (gallery *Gallery) serveStored(writer http.ResponseWriter, request *http.Request, name, caching string) {
	handle, info, err := server.OpenRegularFileInRoot(gallery.StorageDir, name)
	if err != nil {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	// Response completion makes a close error unactionable.
	defer handle.Close() //nolint:errcheck
	writer.Header().Set("Cache-Control", caching)
	writer.Header().Set("ETag", fmt.Sprintf("\"%x-%x\"", info.Size(), info.ModTime().UnixNano()))
	server.ServeOpenFile(writer, request, handle, info)
}

func storageEntryID(name string) string {
	first, rest, _ := strings.Cut(name, "/")
	second, last, _ := strings.Cut(rest, "/")
	prefix, _, _ := strings.Cut(last, "-")
	if len(first) != 2 || len(second) != 2 || strings.Contains(last, "/") {
		return ""
	}
	return first + second + prefix
}

func (gallery *Gallery) cacheScope(request *http.Request) string {
	if gallery.accessFor(request).auth != nil {
		return "private"
	}
	return "public"
}

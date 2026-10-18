package main

import (
	"net/http"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

func (gallery *Gallery) handleSources(
	writer http.ResponseWriter,
	request *http.Request,
) {
	requested := strings.TrimPrefix(request.URL.Path, "/api/sources")
	if requested == "" || requested == "/" {
		writeJSON(writer, http.StatusOK, map[string]any{
			"data": server.ListSources(gallery.sources),
		})
		return
	}
	indexName, filename, found := strings.Cut(strings.TrimPrefix(requested, "/"), "/")
	if !found || filename == "" {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	var root string
	for _, source := range gallery.sources {
		if source.IndexName == indexName {
			root = source.Dir
			break
		}
	}
	if root == "" {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	handle, info, err := server.OpenRegularFileInRoot(root, filename)
	if err != nil {
		writeError(
			writer,
			http.StatusNotFound,
			"File "+filename+" for index "+indexName+" not found",
		)
		return
	}
	// Response completion makes a close error unactionable.
	defer handle.Close() //nolint:errcheck
	writer.Header().Set("Cache-Control", gallery.cacheScope()+", max-age=7200")
	server.ServeOpenFile(writer, request, handle, info)
}

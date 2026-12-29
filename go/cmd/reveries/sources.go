package main

import (
	"net/http"
	"path"
	"strings"

	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

// isSidecar finds the file that holds the comments and every tag of a photo,
// also the personal ones. A limited user gets the photo without it.
func isSidecar(filename string) bool { return strings.EqualFold(path.Ext(filename), ".xmp") }

func (gallery *Gallery) handleSources(
	writer http.ResponseWriter,
	request *http.Request,
) {
	requested := strings.TrimPrefix(request.URL.Path, "/api/sources/")
	indexName, filename, found := strings.Cut(requested, "/")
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
	generation := gallery.snapshot()
	var entry *query.Entry
	if generation != nil {
		entry = generation.bySource[sourceKey(indexName, filename)]
	}
	if entry == nil {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	id := entryID(entry)
	shown, err := gallery.visibility(request, generation, []string{id})
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not check access")
		return
	}
	user, _ := gallery.requestUser(request)
	if !shown(id) || user.isLimited() && isSidecar(filename) {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	handle, info, err := server.OpenRegularFileInRoot(galleryindex.Folder(root, filename))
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
	writer.Header().Set("Cache-Control", gallery.cacheScope(request)+", max-age=7200")
	writer.Header().Set("Content-Disposition", "attachment")
	server.ServeOpenFile(writer, request, handle, info)
}

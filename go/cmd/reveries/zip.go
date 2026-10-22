package main

import (
	"archive/zip"
	"io"
	"net/http"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type zipMember struct {
	root     string
	filename string
	header   zip.FileHeader
}

func (gallery *Gallery) handleZip(writer http.ResponseWriter, request *http.Request) {
	text, _, err := server.QueryText(request.URL.Query()["q"])
	if err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	generation := gallery.snapshot()
	if generation == nil || generation.header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}
	result, err := gallery.executeQuery(request, generation.entries, text, true)
	if err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	var members []zipMember
	for _, entry := range result.Entries {
		files, _ := entry.Fields["files"].([]any)
		for _, value := range files {
			file, _ := value.(map[string]any)
			for _, source := range gallery.sources {
				if file["index"] != source.IndexName {
					continue
				}
				filename := stringValue(file["filename"], "")
				handle, info, err := server.OpenRegularFileInRoot(source.Dir, filename)
				if err == nil {
					err = handle.Close()
				}
				if err != nil {
					writeError(writer, http.StatusInternalServerError,
						"File "+filename+" of "+entryID(entry)+" is missing")
					return
				}
				members = append(members, zipMember{
					root: source.Dir, filename: filename,
					header: zip.FileHeader{
						Name:   source.IndexName + "/" + filename,
						Method: zip.Store, Modified: info.ModTime(),
					},
				})
			}
		}
	}
	if len(members) == 0 {
		writeError(writer, http.StatusNotFound, "No downloadable photos")
		return
	}
	writer.Header().Set("Content-Type", "application/zip")
	writer.Header().Set("Content-Disposition", `attachment; filename="photos.zip"`)
	writer.Header().Set("Cache-Control", gallery.cacheScope(request)+", no-store")
	archive := zip.NewWriter(writer)
	for _, member := range members {
		if err := writeZipMember(archive, member); err != nil {
			gallery.errorf("zip file %s: %v", member.header.Name, err)
			return
		}
	}
	if err := archive.Close(); err != nil {
		gallery.errorf("zip response: %v", err)
	}
}

func writeZipMember(archive *zip.Writer, member zipMember) error {
	handle, _, err := server.OpenRegularFileInRoot(member.root, member.filename)
	if err != nil {
		return err
	}
	// Response completion makes a close error unactionable.
	defer handle.Close() //nolint:errcheck
	writer, err := archive.CreateHeader(&member.header)
	if err != nil {
		return err
	}
	_, err = io.Copy(writer, handle)
	return err
}

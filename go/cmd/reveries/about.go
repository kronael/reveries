package main

import (
	"net/http"

	"github.com/kronael/reveries/go/internal/server/pages"
)

var buildVersion = "development"

func (gallery *Gallery) handleAbout(writer http.ResponseWriter, _ *http.Request) {
	metadata := currentBuildMetadata()
	if metadata.Created == "unknown" {
		metadata.Created = ""
	}
	data := pages.AboutData{
		AssetBase: gallery.publicBase(), Version: buildVersion, Commit: metadata.Commit, Built: metadata.Created,
	}
	if err := pages.About(writer, data); err != nil {
		gallery.errorf("Failed to serve About page: %v", err)
		writeError(writer, http.StatusInternalServerError, "Failed to serve About page")
	}
}

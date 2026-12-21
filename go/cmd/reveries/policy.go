package main

import (
	"net/http"

	"github.com/kronael/reveries/go/internal/server/pages"
)

func (gallery *Gallery) handlePolicy(writer http.ResponseWriter, request *http.Request) {
	if err := pages.Policy(writer, gallery.publicBase(), request.URL.Path == "/privacy"); err != nil {
		gallery.errorf("Failed to serve policy page: %v", err)
		writeError(writer, http.StatusInternalServerError, "Failed to serve policy page")
	}
}

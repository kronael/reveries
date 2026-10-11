package main

import (
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

func (gallery *Gallery) handleTree(writer http.ResponseWriter, request *http.Request) {
	selected, err := gallery.query(request, gallery.loadedEntries(), "")
	if err != nil {
		writeError(writer, http.StatusBadRequest, "Could not query database tree")
		return
	}
	monthGroupSize, ignoreRecentYears := 3, 4
	if api := gallery.config.Server.API; api != nil && api.Tree != nil {
		if value := api.Tree.MonthGroupSize; value != nil {
			if *value != math.Trunc(*value) || *value < 1 || *value > 12 {
				writeError(writer, http.StatusInternalServerError, "Invalid tree month grouping")
				return
			}
			monthGroupSize = int(*value)
		}
		if value := api.Tree.IgnoreRecentYears; value != nil {
			if *value != math.Trunc(*value) || *value < 0 || *value > 9999 {
				writeError(writer, http.StatusInternalServerError, "Invalid tree recent years")
				return
			}
			ignoreRecentYears = int(*value)
		}
	}
	root, objects, err := server.BuildTree(
		selected, monthGroupSize, ignoreRecentYears, time.Now().Year(),
	)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not build database tree")
		return
	}
	ref := request.PathValue("hash")
	if strings.HasSuffix(strings.ToLower(ref), ".json") {
		ref = ref[:len(ref)-5]
	}
	if ref == "root" {
		ref = root
	}
	object, found := objects[ref]
	if !found {
		writeError(writer, http.StatusNotFound, "Object not found")
		return
	}
	writer.Header().Set("Cache-Control", "no-store, no-cache")
	writeJSON(writer, http.StatusOK, object)
}

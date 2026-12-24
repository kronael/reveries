package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/server"
)

func (gallery *Gallery) staticAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet || request.Method == http.MethodHead {
			if server.IsIndex(request.URL.Path) || reservedHTTPPath(request.URL.Path) {
				next.ServeHTTP(writer, request)
				return
			}
			handle, info, err := gallery.assetFile(request.URL.Path)
			if err == nil {
				// Response completion makes a close error unactionable.
				defer handle.Close() //nolint:errcheck
				writer.Header().Set("Cache-Control", "public, max-age=3600")
				if strings.HasPrefix(request.URL.Path, "/assets/") {
					writer.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				if strings.HasSuffix(request.URL.Path, ".webmanifest") {
					writer.Header().Set("Content-Type", "application/manifest+json")
				}
				server.ServeOpenFile(writer, request, handle, info)
				return
			}
			if filepath.Ext(request.URL.Path) != "" && !strings.HasPrefix(request.URL.Path, "/search/") {
				writeError(writer, http.StatusNotFound, "File not found")
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

func (gallery *Gallery) assetFile(requestPath string) (*os.File, os.FileInfo, error) {
	if server.IsIndex(requestPath) || reservedHTTPPath(requestPath) {
		return nil, nil, os.ErrNotExist
	}
	return server.OpenRegularFileInRoot(
		gallery.WebappDir, strings.TrimPrefix(requestPath, "/"),
	)
}

func (gallery *Gallery) handleWebapp(writer http.ResponseWriter, request *http.Request) {
	handle, _, err := server.OpenRegularFileInRoot(gallery.WebappDir, "index.html")
	if err != nil {
		writeError(writer, http.StatusNotFound,
			"Failed to read index.html. Please see server logs for details")
		return
	}
	// The read result owns the response; a close error cannot change it.
	defer handle.Close() //nolint:errcheck
	html, err := io.ReadAll(handle)
	if err != nil {
		writeError(writer, http.StatusNotFound,
			"Failed to read index.html. Please see server logs for details")
		return
	}

	var share sharedPage
	bootstrap := searchPage{Items: []searchItem{}, Limit: 200}
	bootstrapQuery := ""
	generation := gallery.snapshot()
	if generation == nil || generation.header == nil {
		if strings.Trim(request.URL.Path, "/") != "plugin-status" {
			writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
			return
		}
	} else {
		id := server.ViewID(request.URL.EscapedPath())
		share, err = gallery.sharePage(request, gallery.withTrash(request, generation, id).entries)
		if err != nil {
			gallery.errorf("Failed to query the shared entry: %s", server.ErrorChain(err))
			writeError(writer, http.StatusInternalServerError,
				"Failed to query the shared entry. Please see server logs for details")
			return
		}
		var status int
		bootstrap, bootstrapQuery, status, err = gallery.bootstrapPage(request, generation, share)
		if err != nil {
			writeError(writer, status, server.ErrorChain(err))
			return
		}
	}
	state := &common.JSObject{Properties: append([]common.Property{}, gallery.webapp.Properties...)}
	state.Properties = append(state.Properties,
		common.Property{Name: "searchPage", Value: bootstrap},
		common.Property{Name: "searchQuery", Value: bootstrapQuery})
	user, err := gallery.webappUser(request)
	if err != nil {
		gallery.errorf("Failed to read the user's picture: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError,
			"Failed to read the user's picture. Please see server logs for details")
		return
	}
	if gallery.isShareUser(request) {
		state = server.AppendDisabled(state, "edit")
		state.Properties = append(state.Properties, common.Property{Name: "shareSession", Value: true})
	} else if user != nil {
		state.Properties = append(state.Properties, common.Property{Name: "user", Value: user})
	}
	serialized, err := json.Marshal(state)
	if err != nil {
		writeError(writer, http.StatusInternalServerError,
			"Could not render the page state. Please see server logs for details")
		return
	}

	basePath := gallery.basePath
	if basePath == "/" {
		basePath = server.RelativeBase(request.URL.EscapedPath())
	}
	page := server.InjectWebapp(string(html), server.WebappState{
		BasePath:            basePath,
		InjectRemoteConsole: gallery.injectRemoteConsole,
		SerializedState:     string(serialized),
	})
	if share.metaTags != "" {
		page = server.InjectSocialMetaTags(page, share.metaTags)
	}

	for _, header := range server.WebappHeaders() {
		writer.Header().Set(header[0], header[1])
	}
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = writer.Write([]byte(page))
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/server"
)

// asset is one file of the web app.
type asset struct {
	data     []byte
	modified time.Time
}

// loadAssets reads the web app into memory, so that a stranger's request
// reaches no disk. It is a few MB, and a new build comes with a restart.
func loadAssets(dir string) (map[string]asset, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("webapp index not found in %s: %w", dir, err)
	}
	// Only reads went through it.
	defer root.Close() //nolint:errcheck
	assets := map[string]asset{}
	err = fs.WalkDir(root.FS(), ".", func(name string, row fs.DirEntry, err error) error {
		if err != nil || row.IsDir() {
			return err
		}
		// A link that leads outside is not part of the web app.
		info, err := root.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		data, err := root.ReadFile(name)
		assets[name] = asset{data: data, modified: info.ModTime()}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read the webapp in %s: %w", dir, err)
	}
	if _, found := assets["index.html"]; !found {
		return nil, fmt.Errorf("webapp index not found in %s", dir)
	}
	return assets, nil
}

func (gallery *Gallery) staticAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet || request.Method == http.MethodHead {
			if server.IsIndex(request.URL.Path) || reservedHTTPPath(request.URL.Path) {
				next.ServeHTTP(writer, request)
				return
			}
			name := strings.TrimPrefix(request.URL.Path, "/")
			if file, found := gallery.assets[name]; found {
				writer.Header().Set("Cache-Control", "public, max-age=3600")
				if strings.HasPrefix(request.URL.Path, "/assets/") {
					writer.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				if strings.HasSuffix(request.URL.Path, ".webmanifest") {
					writer.Header().Set("Content-Type", "application/manifest+json")
				}
				server.ServeContent(writer, request, path.Base(name), file.modified,
					int64(len(file.data)), bytes.NewReader(file.data))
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

func (gallery *Gallery) handleWebapp(writer http.ResponseWriter, request *http.Request) {
	html := gallery.assets["index.html"].data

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
		var err error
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
	state.Properties = append(state.Properties,
		common.Property{Name: "generation", Value: gallery.contentNumber()})
	user, err := gallery.webappUser(request)
	if err != nil {
		gallery.errorf("Failed to read the user's picture: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError,
			"Failed to read the user's picture. Please see server logs for details")
		return
	}
	if gallery.isShareUser(request) {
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
		BasePath:        basePath,
		SerializedState: string(serialized),
	})

	for _, header := range server.WebappHeaders() {
		writer.Header().Set(header[0], header[1])
	}
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = writer.Write([]byte(page))
	}
}

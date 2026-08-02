package server

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// SourcesLogModule is the @home-gallery/logger module name the sources route
// logs under.
const SourcesLogModule = "server.api.sources"

var lastExtensionPattern = regexp.MustCompile(`\.[^.]+$`)

// Source is a configured media source.
type Source struct {
	Index        string
	Dir          string
	Offline      bool
	Downloadable bool
}

// DownloadableSource is a source the server serves original files from.
type DownloadableSource struct {
	IndexName string
	Dir       string
}

// DownloadableSources reports the sources whose originals can be downloaded,
// keeping configuration order. The index name is the index file name without
// its last extension.
func DownloadableSources(sources []Source) []DownloadableSource {
	downloadable := []DownloadableSource{}
	for _, source := range sources {
		if !source.Downloadable || source.Offline {
			continue
		}
		basename := path.Base(source.Index)
		downloadable = append(downloadable, DownloadableSource{
			IndexName: lastExtensionPattern.ReplaceAllString(basename, ""),
			Dir:       source.Dir,
		})
	}
	return downloadable
}

// SourceFileRequest is the resolution of one original file request.
type SourceFileRequest struct {
	Status    int
	Message   string
	IndexName string
	Filename  string
	// File is the resolved path the route would send. It is empty unless the
	// request resolves to a file lookup.
	File string
}

// IsRegularFile reports whether a resolved path is a readable regular file.
type IsRegularFile func(file string) bool

// ResolveSourceFile decides what the sources route does with a request.
//
// A resolved path outside the source directory is reported as not found with
// the same message as a missing file, so the response does not reveal that a
// traversal was attempted. See BUGS.md RV14.
//
// isRegularFile performs the stat the route does before sending: a path that
// is missing or is not a file becomes a not found naming the index.
func ResolveSourceFile(
	sources []DownloadableSource,
	method string,
	requestPath string,
	isRegularFile IsRegularFile,
) SourceFileRequest {
	if method != "GET" {
		return SourceFileRequest{Status: 405, Message: "Method is not allowed"}
	}

	parts := strings.Split(strings.TrimPrefix(requestPath, "/"), "/")
	indexName := parts[0]
	parts = parts[1:]

	dir := ""
	for _, source := range sources {
		if source.IndexName == indexName {
			dir = source.Dir
			break
		}
	}
	if dir == "" || len(parts) == 0 {
		return SourceFileRequest{Status: 404, Message: "File not found"}
	}

	filename := strings.Join(parts, "/")
	file := filepath.Join(append([]string{dir}, parts...)...)
	root := filepath.Clean(dir)
	outside := file != root && !strings.HasPrefix(file, root+string(filepath.Separator))
	if outside || isRegularFile == nil || !isRegularFile(file) {
		return SourceFileRequest{
			Status:    404,
			Message:   "File " + filename + " for index " + indexName + " not found",
			IndexName: indexName,
			Filename:  filename,
		}
	}

	return SourceFileRequest{
		Status:    200,
		IndexName: indexName,
		Filename:  filename,
		File:      file,
	}
}

// SourcesListing is the body of the sources index route.
type SourcesListing struct {
	IndexName    string `json:"indexName"`
	Downloadable bool   `json:"downloadable"`
}

// ListSources renders the sources listing body.
func ListSources(sources []DownloadableSource) []SourcesListing {
	listing := []SourcesListing{}
	for _, source := range sources {
		listing = append(listing, SourcesListing{
			IndexName:    source.IndexName,
			Downloadable: true,
		})
	}
	return listing
}

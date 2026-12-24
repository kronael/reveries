package server

import (
	"path"
	"regexp"
)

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

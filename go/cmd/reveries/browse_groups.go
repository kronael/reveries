package main

import (
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/query"
)

const browseCoverCount = 4

type browseCover struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Width    float64  `json:"width"`
	Height   float64  `json:"height"`
	Previews []string `json:"previews"`
}

type browseGroup struct {
	browseRow
	Kind      string        `json:"kind"`
	Covers    []browseCover `json:"covers"`
	Face      *browseFace   `json:"face,omitempty"`
	identity  string
	newest    string
	stills    []*entryMetadata
	last      *entryMetadata
	face      *entryMetadata
	faceIndex int
	faceArea  float64
}

type browseFace struct {
	Size     string `json:"size"`
	Position string `json:"position"`
}

func browseTag(name string) (kind, title string) {
	lower := query.ToLower(name)
	if strings.HasPrefix(lower, "person/") {
		title = strings.TrimSpace(name[len("person/"):])
		if title != "" {
			return "person", title
		}
		return "tag", name
	}
	if strings.HasPrefix(lower, "journey/") {
		parts := strings.SplitN(name, "/", 3)
		if len(parts) == 3 && strings.TrimSpace(parts[1]) != "" && strings.TrimSpace(parts[2]) != "" {
			return "journey", strings.TrimSpace(parts[2])
		}
		return "tag", name
	}
	if strings.HasPrefix(lower, "experience/") &&
		strings.TrimSpace(name[len("experience/"):]) != "" {
		return "", ""
	}
	return "tag", name
}

func browseIdentity(row *suggestion) (kind, identity, title string) {
	if row.Path != "" {
		return "folder", row.Path, row.Path
	}
	if strings.HasPrefix(row.Query, "city:") {
		return "city", query.ToLower(row.Name), row.Name
	}
	kind, title = browseTag(row.Name)
	return kind, query.ToLower(row.Name), title
}

func browseCoverOf(item searchItem) []browseCover {
	previews := []string{}
	for _, preview := range item.Previews {
		if browseStill(preview) {
			previews = append(previews, preview)
		}
	}
	if len(previews) == 0 {
		return []browseCover{}
	}
	return []browseCover{{ID: item.ID, Type: item.Type, Width: item.Width, Height: item.Height, Previews: previews}}
}

func browseNewer(left, right *entryMetadata) bool {
	return left.item.Date > right.item.Date ||
		left.item.Date == right.item.Date && left.item.ID < right.item.ID
}

func browseAddStill(stills []*entryMetadata, metadata *entryMetadata) []*entryMetadata {
	index := len(stills)
	for index > 0 && browseNewer(metadata, stills[index-1]) {
		index--
	}
	return slices.Insert(stills, index, metadata)[:min(len(stills)+1, 2*browseCoverCount)]
}

func browseCoverRank(still *entryMetadata, leads, shown map[string]bool) int {
	if leads[still.item.ID] {
		return 2
	}
	if shown[still.item.ID] {
		return 1
	}
	return 0
}

func browseStill(preview string) bool {
	if !strings.Contains(preview, "-image-preview-") || !strings.HasSuffix(strings.ToLower(preview), ".jpg") {
		return false
	}
	size := previewSize(preview)
	return size > 0 && size < int(^uint(0)>>1)
}

func addBrowseGroup(groups map[string]*browseGroup, template *suggestion,
	metadata *entryMetadata, text string,
) (*browseGroup, error) {
	if template.queryError != nil {
		return nil, template.queryError
	}
	row := groups[template.browseKey]
	if row == nil {
		row = &browseGroup{browseRow: browseRow{
			Key: template.browseKey, Title: template.browseTitle, Query: text,
		}, Kind: template.browseKind, Covers: []browseCover{}, identity: template.name}
		groups[template.browseKey] = row
	}
	if row.last != metadata {
		row.Count++
		row.last = metadata
		if metadata.item.Date > row.newest {
			row.newest = metadata.item.Date
		}
		if metadata.hasStill {
			row.stills = browseAddStill(row.stills, metadata)
		}
	}
	if template.name < row.identity {
		row.identity, row.Title, row.Query = template.name, template.browseTitle, text
	}
	return row, nil
}

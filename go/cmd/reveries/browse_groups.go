package main

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/stories"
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
	Kind          string        `json:"kind"`
	Covers        []browseCover `json:"covers"`
	Face          string        `json:"face,omitempty"` // <photo>.<face>, pictured at files/faces/
	identity      string
	newest        string
	points        float64
	stills        []*entryMetadata
	last          *entryMetadata
	face          *entryMetadata
	faceIndex     int
	faceClearness float64
	faceArea      float64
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
	if trip, found := stories.TripName(name); found {
		return "journey", trip
	}
	if strings.HasPrefix(lower, "experience/") &&
		strings.TrimSpace(name[len("experience/"):]) != "" {
		return "", ""
	}
	return "tag", name
}

func browseIdentity(row *suggestion) (kind, identity, title string) {
	if row.Path != "" {
		return "folder", row.Path, stories.FolderName(row.Path)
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

func browseBetter(left, right *entryMetadata) bool {
	return left.score > right.score ||
		left.score == right.score && browseNewer(left, right)
}

func browseAddStill(stills []*entryMetadata, metadata *entryMetadata) []*entryMetadata {
	index := len(stills)
	for index > 0 && browseBetter(metadata, stills[index-1]) {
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
		row.points += metadata.points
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

func (gallery *Gallery) browseGroups(browse browseRequest, generation *galleryGeneration,
	entries []*query.Entry, user userConfig, merges mergeView, visibleSeeds map[string]bool,
	groups map[string]*browseGroup,
) (int, error) {
	category := browse.category
	allTitle := "All photos"
	if _, err := strconv.Atoi(browse.section); err == nil {
		allTitle = "All of " + browse.section
	}
	all := &suggestion{name: "All photos", browseKind: "all",
		browseKey: "all:" + browse.section, browseTitle: allTitle}
	peoplePhotos := &suggestion{Query: "object:person", browseKey: "object:person",
		browseKind: "object", browseTitle: "Photos with people"}
	sectionQuery := browseSectionQuery(browse.section)
	seenIDs := make(map[string]bool, len(entries))
	var templates []*suggestion
	count := 0
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		id := metadata.item.ID
		if seenIDs[id] {
			continue
		}
		seenIDs[id] = true
		merged := merges.byEntry[id]
		if !browseEligible(metadata, category, user, len(merged) != 0) {
			continue
		}
		if browse.onThisDay {
			if !browseIsOnDay(metadata, browse.day) {
				continue
			}
			year := metadata.browseYear
			template := &suggestion{name: year, browseKind: "day",
				browseKey: "day:" + year, browseTitle: year}
			text := browseQuery(browse.scope, browse.order, dayQuery(metadata.item.Date))
			if _, err := addBrowseGroup(groups, template, metadata, text); err != nil {
				return 0, err
			}
			count++
			continue
		}
		if browse.section != "all" && metadata.browseYear != browse.section {
			continue
		}
		count++
		templates = templates[:0]
		switch category {
		case "people":
			if metadata.personObject {
				templates = append(templates, peoplePhotos)
			}
		case "years":
			templates = append(templates, all)
			templates = append(templates, metadata.directories...)
		case "all":
			templates = append(templates, all)
		case "places":
			templates = append(templates, metadata.place)
		case "albums":
			templates = append(templates, metadata.directories...)
		}
		templates = appendBrowseTags(templates, metadata.tags, category, user)
		if category == "people" {
			templates = append(templates, merged...)
			templates = appendUnnamedPeople(templates, metadata, generation.names)
		}
		for _, template := range templates {
			card := template
			if alias := merges.aliases[template.browseKey]; category == "people" && alias != nil {
				card = alias
			}
			text := browseQuery(browse.scope, browse.order, sectionQuery, card.Query)
			row, err := addBrowseGroup(groups, card, metadata, text)
			if err != nil {
				return 0, err
			}
			if row.Kind == "person" && metadata.hasStill {
				setBestPersonFace(row, template, entry, metadata, generation.names)
			}
		}
	}
	if category == "people" {
		keyOnVisibleFaces(groups, visibleSeeds, browse, sectionQuery)
	}
	return count, nil
}

func appendBrowseTags(templates, tags []*suggestion, category string, user userConfig) []*suggestion {
	var kind string
	switch category {
	case "years", "albums":
		kind = "tag"
	case "people":
		kind = "person"
	case "trips":
		kind = "journey"
	default:
		return templates
	}
	for _, tag := range tags {
		if tag.browseKind == kind && user.canShowTag(tag.Name) {
			templates = append(templates, tag)
		}
	}
	return templates
}

func sortedBrowseGroups(groups map[string]*browseGroup) []browseGroup {
	rows := make([]browseGroup, 0, len(groups))
	for _, row := range groups {
		rows = append(rows, *row)
	}
	// A folder whose photos all lie in one of its folders shows that one.
	every := slices.Clone(rows)
	rows = slices.DeleteFunc(rows, func(row browseGroup) bool {
		return row.Kind == "folder" && slices.ContainsFunc(every, func(below browseGroup) bool {
			return below.Count == row.Count && strings.HasPrefix(below.Key, row.Key+"/")
		})
	})
	// A folder stands right before the folders inside it, so they take its date.
	newest := map[string]string{}
	for _, row := range rows {
		if row.Kind == "folder" {
			newest[row.Key] = row.newest
		}
	}
	for index := range rows {
		row := &rows[index]
		for end := strings.LastIndexByte(row.Key, '/'); row.Kind == "folder" && end >= 0; {
			row.newest = max(row.newest, newest[row.Key[:end]])
			end = strings.LastIndexByte(row.Key[:end], '/')
		}
	}
	slices.SortFunc(rows, func(left, right browseGroup) int {
		if left.Kind == "all" && right.Kind != "all" {
			return -1
		}
		if right.Kind == "all" && left.Kind != "all" {
			return 1
		}
		if left.Kind == "person" && right.Kind == "person" {
			return cmp.Or(cmp.Compare(right.points, left.points),
				cmp.Compare(right.Count, left.Count), strings.Compare(left.Key, right.Key))
		}
		if left.Kind == "person" {
			return 1
		}
		if right.Kind == "person" {
			return -1
		}
		if left.newest != right.newest {
			return strings.Compare(left.newest, right.newest)
		}
		return strings.Compare(left.Key, right.Key)
	})
	if len(rows) == 2 && rows[0].Kind == "all" && rows[0].Count == rows[1].Count {
		return rows[1:]
	}
	return rows
}

func browseRepeatsLast(stills []*entryMetadata) []*entryMetadata {
	var distinct, repeats []*entryMetadata
	for _, still := range stills {
		if slices.ContainsFunc(distinct, func(other *entryMetadata) bool {
			return isDuplicate(still.entry, other.entry)
		}) {
			repeats = append(repeats, still)
		} else {
			distinct = append(distinct, still)
		}
	}
	return append(distinct, repeats...)
}

func chooseBrowseStills(groups []browseGroup) {
	leads := make(map[string]bool, len(groups))
	shown := make(map[string]bool)
	for index := range groups {
		group := &groups[index]
		slices.SortStableFunc(group.stills, func(left, right *entryMetadata) int {
			return browseCoverRank(left, leads, shown) - browseCoverRank(right, leads, shown)
		})
		count := browseCoverCount
		if group.Kind == "person" {
			count = 1
		}
		group.stills = browseRepeatsLast(group.stills)[:min(len(group.stills), count)]
		for _, still := range group.stills {
			shown[still.item.ID] = true
		}
		if len(group.stills) > 0 {
			leads[group.stills[0].item.ID] = true
		}
	}
}

func setBrowseGroupPage(page *browsePage, params url.Values,
	groups map[string]*browseGroup, generation *galleryGeneration,
) error {
	groupRows := sortedBrowseGroups(groups)
	chooseBrowseStills(groupRows)
	rows := make([]browseRow, 0, len(groupRows))
	for _, row := range groupRows {
		rows = append(rows, row.browseRow)
	}
	// People is one grid: every card comes at once, and its pictures load lazily.
	if page.Category == "people" {
		page.Limit = max(1, len(rows))
	}
	start, end, err := browseWindow(page, params, rows)
	if err != nil {
		return err
	}
	page.Groups = groupRows[start:end]
	for index := range page.Groups {
		row := &page.Groups[index]
		if row.face != nil {
			row.Covers = browseCoverOf(row.face.item)
			row.Face = faceName(row.face.item.ID, row.faceIndex)
			continue
		}
		for _, still := range row.stills {
			row.Covers = append(row.Covers, browseCoverOf(still.item)...)
		}
	}
	return nil
}

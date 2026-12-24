package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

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

type browseRow struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Count int    `json:"count"`
	Query string `json:"query"`
	Cover string `json:"cover,omitempty"`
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

type browsePage struct {
	Level      string         `json:"level"`
	Category   string         `json:"category"`
	Scope      string         `json:"scope"`
	Count      int            `json:"count"`
	Offset     int            `json:"offset"`
	Limit      int            `json:"limit"`
	Total      int            `json:"total"`
	Categories []browseRow    `json:"categories"`
	Sections   []browseRow    `json:"sections"`
	Groups     []browseGroup  `json:"groups"`
	Merges     []mergeSummary `json:"merges,omitempty"`
	Note       string         `json:"note,omitempty"`
}

var browseCategories = []browseRow{
	{Key: "years", Title: "Years"},
	{Key: "people", Title: "People"},
	{Key: "trips", Title: "Trips"},
	{Key: "albums", Title: "Albums"},
	{Key: "users", Title: "Users"},
	{Key: "places", Title: "Places"},
	{Key: "all", Title: "All photos"},
}

func (gallery *Gallery) isBrowseDisabled(request *http.Request, category string) bool {
	if category == "users" {
		user, found := gallery.requestUser(request)
		return !found || user.Share != ""
	}
	if gallery.config.Webapp == nil || gallery.config.Webapp.Pages == nil {
		return false
	}
	flags := gallery.config.Webapp.Pages.Disabled
	if category == "years" {
		return slices.Contains(flags, "date")
	}
	if category == "people" {
		return slices.Contains(flags, "tag") || slices.Contains(flags, "people")
	}
	if category == "trips" {
		return slices.Contains(flags, "tag") || slices.Contains(flags, "journey")
	}
	if category == "places" {
		return slices.Contains(flags, "map")
	}
	return false
}

func (gallery *Gallery) browseFlag(flag string) bool {
	return gallery.config.Webapp != nil && gallery.config.Webapp.Pages != nil &&
		slices.Contains(gallery.config.Webapp.Pages.Disabled, flag)
}

func browseSection(metadata *entryMetadata) string {
	year, _ := query.DateField(metadata.item.Date, "year")
	if year >= 1000 && year <= 9999 {
		return strconv.Itoa(int(year))
	}
	return "undated"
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

func browseEligible(metadata *entryMetadata, category string,
	tags bool, user userConfig, mergedPerson bool,
) bool {
	switch category {
	case "years":
		return metadata.browseYear != "undated"
	case "all":
		return true
	case "albums":
		if len(metadata.directories) > 0 {
			return true
		}
		if tags && metadata.hasTagAlbum {
			for _, row := range metadata.tags {
				if row.browseKind == "tag" && user.canShowTag(row.Name) {
					return true
				}
			}
		}
		return false
	case "people":
		return tags && (metadata.hasPerson || metadata.personObject || mergedPerson)
	case "trips":
		return tags && metadata.hasJourney
	case "places":
		return metadata.place != nil
	}
	return false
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

func browseScope(scope string) (string, string, error) {
	scope = strings.TrimSpace(scope)
	parsed, err := query.Parse(scope)
	if err != nil {
		return "", "", err
	}
	if !parsed.HasOrderBy {
		return scope, "", nil
	}
	col := 1
	for index, value := range scope {
		if col == parsed.OrderBy.Col {
			order, err := query.Parse(scope[index:])
			if err == nil && order.HasOrderBy && !order.HasValue {
				return strings.TrimSpace(scope[:index]), strings.TrimSpace(scope[index:]), nil
			}
		}
		if value == '\n' {
			col = 1
		} else {
			col += len(utf16.Encode([]rune{value}))
		}
	}
	return "", "", errors.New("cannot compose browse scope ordering")
}

func browseQuery(scope, order string, filters ...string) string {
	parts := []string{}
	for _, filter := range append([]string{scope}, filters...) {
		if filter != "" {
			parts = append(parts, "("+filter+")")
		}
	}
	if order != "" {
		parts = append(parts, order)
	}
	return strings.Join(parts, " ")
}

func browseSectionQuery(section string) string {
	if section == "all" {
		return ""
	}
	if section == "undated" {
		return "not (year in [1000:9999])"
	}
	return "year:" + section
}

func browseIsOnDay(metadata *entryMetadata, day string) bool {
	date := metadata.item.Date
	return len(date) >= 10 && metadata.browseYear < day[:4] && date[4:10] == day[4:]
}

func browseWindow(page *browsePage, params url.Values, rows []browseRow) (int, int, error) {
	page.Total = len(rows)
	if params.Has("around") {
		index := slices.IndexFunc(rows, func(row browseRow) bool { return row.Key == params.Get("around") })
		if index < 0 {
			return 0, 0, errors.New("browse anchor not found")
		}
		page.Offset = index / page.Limit * page.Limit
	}
	start := min(page.Offset, len(rows))
	return start, start + min(page.Limit, len(rows)-start), nil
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

func (gallery *Gallery) browse(request *http.Request, generation *galleryGeneration,
	entries []*query.Entry, text string, limit int,
) (browsePage, int, error) {
	params := request.URL.Query()
	for _, key := range []string{"browse", "section", "around", "day"} {
		if len(params[key]) > 1 {
			return browsePage{}, 400, fmt.Errorf("%s must appear once", key)
		}
	}
	category := params.Get("browse")
	if seed, found := strings.CutPrefix(category, "similar:"); found {
		return gallery.browseSimilar(request, generation, entries, text, seed, limit)
	}
	isCategory := slices.ContainsFunc(browseCategories, func(row browseRow) bool {
		return row.Key == category
	})
	if category != "home" && !isCategory {
		return browsePage{}, 400, errors.New("invalid browse category")
	}
	if gallery.isBrowseDisabled(request, category) {
		return browsePage{}, 400, errors.New("browse category is disabled")
	}
	offset, err := pageParameter(params, "offset", 0, 0, 0)
	if err != nil {
		return browsePage{}, 400, err
	}
	scope, order, err := browseScope(text)
	if err != nil {
		return browsePage{}, 400, err
	}
	page := browsePage{Level: "sections", Category: category, Scope: strings.TrimSpace(text), Offset: offset, Limit: limit,
		Categories: []browseRow{}, Sections: []browseRow{}, Groups: []browseGroup{}}
	section := params.Get("section")
	day, onThisDay := strings.CutPrefix(section, "day:")
	if !onThisDay {
		day = params.Get("day")
	}
	if onThisDay || params.Has("day") {
		if _, err := time.Parse(time.DateOnly, day); err != nil || category != "years" {
			return browsePage{}, 400, errors.New("invalid browse day")
		}
	}
	if params.Has("section") {
		if category == "users" {
			isUser := slices.ContainsFunc(gallery.listedUsers(request), func(user userConfig) bool {
				return user.Username == section
			})
			if !isUser {
				return browsePage{}, 400, errors.New("invalid browse user")
			}
		} else if !onThisDay && section != "all" && section != "undated" {
			year, err := strconv.Atoi(section)
			if err != nil || year < 1000 || year > 9999 || strconv.Itoa(year) != section {
				return browsePage{}, 400, errors.New("invalid browse section")
			}
		}
		if category != "users" && (gallery.browseFlag("date") != (section == "all") ||
			category == "years" && section == "undated") {
			return browsePage{}, 400, errors.New("invalid browse section for category")
		}
		page.Level = "groups"
	}
	if category == "home" && (params.Has("section") || params.Has("around") || params.Has("offset")) {
		return browsePage{}, 400, errors.New("home browse is not paged")
	}
	categories := []browseRow{}
	if category == "home" {
		for _, row := range browseCategories {
			if !gallery.isBrowseDisabled(request, row.Key) {
				if row.Key == "users" {
					row.Count = len(gallery.listedUsers(request))
				}
				categories = append(categories, row)
			}
		}
	}
	sections := make(map[string]*browseRow)
	groups := make(map[string]*browseGroup)
	if category == "users" {
		err := gallery.browseUsers(request, generation, entries,
			scope, order, &page, groups)
		if err != nil {
			return browsePage{}, 500, err
		}
	}
	seenIDs := make(map[string]bool, len(entries))
	tagsEnabled := !gallery.browseFlag("tag")
	datesEnabled := !gallery.browseFlag("date")
	allTitle := "All photos"
	if _, err := strconv.Atoi(section); err == nil {
		allTitle = "All of " + section
	}
	all := &suggestion{Name: "All photos", name: "All photos", browseKind: "all", browseKey: "all:" + section, browseTitle: allTitle}
	peoplePhotos := &suggestion{Query: "object:person", browseKey: "object:person", browseKind: "object", browseTitle: "Photos with people"}
	templates := []*suggestion{}
	onThisDayCount := 0
	visibleSeeds := map[string]bool{}
	user, _ := gallery.requestUser(request)
	var merges mergeView
	if (category == "people" || category == "home") && generation.peopleMerges != nil {
		view, err := gallery.personMergeView(request, generation)
		if err != nil {
			return browsePage{}, 500, err
		}
		merges = view
		if category == "people" && page.Level == "sections" && user.Username != "" && user.Share == "" {
			page.Merges = view.history
		}
	}
	if category == "people" && len(generation.groups) > 0 {
		seeds := make([]*query.Entry, 0, len(generation.groups))
		for _, group := range generation.groups {
			seeds = append(seeds, generation.byID[entryID(group.seed)])
		}
		visible, err := gallery.query(request, seeds, "")
		if err != nil {
			return browsePage{}, 500, err
		}
		for _, seed := range visible {
			visibleSeeds[entryID(seed)] = true
		}
	}
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		mergedPerson := len(merges.byEntry[metadata.item.ID]) != 0
		if seenIDs[metadata.item.ID] {
			continue
		}
		seenIDs[metadata.item.ID] = true
		if category == "home" {
			page.Count++
			for index := range categories {
				if browseEligible(metadata, categories[index].Key, tagsEnabled, user, mergedPerson) {
					categories[index].Count++
				}
			}
			continue
		}
		if !browseEligible(metadata, category, tagsEnabled, user, mergedPerson) {
			continue
		}
		sectionKey := metadata.browseYear
		if !datesEnabled {
			sectionKey = "all"
		}
		isOnDay := day != "" && browseIsOnDay(metadata, day)
		if page.Level == "groups" && (onThisDay && !isOnDay || !onThisDay && sectionKey != section) {
			continue
		}
		page.Count++
		if page.Level == "sections" {
			if isOnDay {
				onThisDayCount++
			}
			row := sections[sectionKey]
			if row == nil {
				title := sectionKey
				if sectionKey == "undated" {
					title = "Without a date"
				}
				if sectionKey == "all" {
					title = "All dates"
				}
				row = &browseRow{Key: sectionKey, Title: title, Query: browseQuery(scope, order, browseSectionQuery(sectionKey))}
				sections[sectionKey] = row
			}
			row.Count++
			continue
		}
		templates = templates[:0]
		if onThisDay {
			year := metadata.browseYear
			row, err := addBrowseGroup(groups, &suggestion{name: year, browseKind: "day",
				browseKey: "day:" + year, browseTitle: year}, metadata,
				browseQuery(scope, order, dayQuery(metadata.item.Date)))
			if err != nil {
				return browsePage{}, 500, err
			}
			row.Key = "day:" + year
			continue
		}
		if category == "people" && metadata.personObject {
			templates = append(templates, peoplePhotos)
		}
		if category == "years" || category == "all" {
			templates = append(templates, all)
		}
		if category == "places" {
			templates = append(templates, metadata.place)
		}
		if category == "years" || category == "albums" {
			templates = append(templates, metadata.directories...)
		}
		if tagsEnabled {
			for _, row := range metadata.tags {
				if !user.canShowTag(row.Name) {
					continue
				}
				if (category == "years" || category == "albums") && row.browseKind == "tag" ||
					category == "people" && row.browseKind == "person" || category == "trips" && row.browseKind == "journey" {
					templates = append(templates, row)
				}
			}
			if category == "people" {
				templates = append(templates, merges.byEntry[metadata.item.ID]...)
				for _, face := range metadata.faces {
					group := generation.groups[face.group]
					if generation.names[face.group] == "" &&
						visibleSeeds[entryID(group.seed)] {
						templates = append(templates, metadata.people[face.group])
					}
				}
			}
		}
		for _, template := range templates {
			card := template
			if merged := merges.aliases[template.browseKey]; category == "people" && merged != nil {
				card = merged
			}
			row, err := addBrowseGroup(groups, card, metadata,
				browseQuery(scope, order, browseSectionQuery(section), card.Query))
			if err != nil {
				return browsePage{}, 500, err
			}
			if row.Kind == "person" && metadata.hasStill {
				for _, face := range metadata.faces {
					name := generation.names[face.group]
					if template.name == "" && template != metadata.people[face.group] {
						continue
					}
					if template.name != "" &&
						(name == "" || query.ToLower(name) != query.ToLower(template.browseTitle)) {
						continue
					}
					box := entry.Faces()[face.index]
					area := box.Width * box.Height *
						metadata.item.Width * metadata.item.Height
					if area > row.faceArea || area == row.faceArea &&
						row.face != nil && metadata.item.ID < row.face.item.ID {
						row.face, row.faceIndex, row.faceArea = metadata, face.index, area
					}
				}
			}
		}
	}
	if category == "home" {
		page.Level, page.Limit = "home", 0
		page.Categories = []browseRow{}
		for _, row := range categories {
			hasUndo := row.Key == "people" && user.Username != "" && user.Share == "" && len(merges.history) > 0 && !gallery.personMergeEditingDisabled()
			if row.Count == 0 && !hasUndo {
				continue
			}
			if row.Key == "all" {
				row.Query = browseQuery(scope, order)
			}
			page.Categories = append(page.Categories, row)
		}
		return page, 200, nil
	}
	rows := page.Sections
	if page.Level == "sections" {
		for _, row := range sections {
			rows = append(rows, *row)
		}
		if category != "users" {
			slices.SortFunc(rows, func(left, right browseRow) int { return strings.Compare(left.Key, right.Key) })
		}
		if onThisDayCount > 0 {
			rows = slices.Insert(rows, 0, browseRow{Key: "day:" + day, Title: "On this day", Count: onThisDayCount})
		}
	} else {
		groupRows := make([]browseGroup, 0, len(groups))
		for _, row := range groups {
			groupRows = append(groupRows, *row)
		}
		slices.SortFunc(groupRows, func(left, right browseGroup) int {
			if left.Kind == "all" && right.Kind != "all" {
				return -1
			}
			if right.Kind == "all" && left.Kind != "all" {
				return 1
			}
			if left.newest != right.newest {
				return strings.Compare(left.newest, right.newest)
			}
			return strings.Compare(left.Key, right.Key)
		})
		if len(groupRows) == 2 && groupRows[0].Kind == "all" && groupRows[0].Count == groupRows[1].Count {
			groupRows = groupRows[1:]
		}
		leads := make(map[string]bool, len(groupRows))
		shown := make(map[string]bool)
		for index := range groupRows {
			group := &groupRows[index]
			slices.SortStableFunc(group.stills, func(left, right *entryMetadata) int {
				return browseCoverRank(left, leads, shown) - browseCoverRank(right, leads, shown)
			})
			count := browseCoverCount
			if group.Kind == "person" {
				count = 1
			}
			group.stills = group.stills[:min(len(group.stills), count)]
			for _, still := range group.stills {
				shown[still.item.ID] = true
			}
			if len(group.stills) > 0 {
				leads[group.stills[0].item.ID] = true
			}
		}
		for _, row := range groupRows {
			rows = append(rows, row.browseRow)
		}
		page.Groups = groupRows
	}
	start, end, err := browseWindow(&page, params, rows)
	if err != nil {
		return browsePage{}, 404, err
	}
	if page.Level == "sections" {
		page.Sections = rows[start:end]
	} else {
		page.Groups = page.Groups[start:end]
		for index := range page.Groups {
			row := &page.Groups[index]
			if row.face != nil {
				row.Covers = browseCoverOf(row.face.item)
				entry := generation.byID[row.face.item.ID]
				box := entry.Faces()[row.faceIndex]
				size, position := faceCrop(box.X, box.Y, box.Width, box.Height,
					row.face.item.Width, row.face.item.Height)
				row.Face = &browseFace{Size: size, Position: position}
			} else {
				for _, still := range row.stills {
					row.Covers = append(row.Covers, browseCoverOf(still.item)...)
				}
			}
		}
	}
	return page, 200, nil
}

package main

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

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
}

type browseGroup struct {
	browseRow
	Kind     string        `json:"kind"`
	Covers   []browseCover `json:"covers"`
	date     string
	identity string
}

type browsePage struct {
	Level      string        `json:"level"`
	Category   string        `json:"category"`
	Scope      string        `json:"scope"`
	Count      int           `json:"count"`
	Offset     int           `json:"offset"`
	Limit      int           `json:"limit"`
	Total      int           `json:"total"`
	Categories []browseRow   `json:"categories"`
	Sections   []browseRow   `json:"sections"`
	Groups     []browseGroup `json:"groups"`
}

var browseCategories = []browseRow{
	{Key: "years", Title: "Years"},
	{Key: "people", Title: "People"},
	{Key: "trips", Title: "Trips"},
	{Key: "albums", Title: "Albums"},
	{Key: "places", Title: "Places"},
	{Key: "all", Title: "All photos"},
}

func (gallery *Gallery) browseDisabled(category string) bool {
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
	if strings.HasPrefix(lower, "experience/") {
		return "", ""
	}
	return "tag", name
}

func (gallery *Gallery) browseTemplates(metadata *entryMetadata, category string) []*suggestion {
	rows := []*suggestion{}
	if category == "places" {
		if metadata.place != nil {
			rows = append(rows, metadata.place)
		}
		return rows
	}
	if category == "years" || category == "albums" {
		rows = append(rows, metadata.directories...)
	}
	if !gallery.browseFlag("tag") {
		for _, row := range metadata.tags {
			kind, _ := browseTag(row.Name)
			if (category == "years" || category == "albums") && kind == "tag" ||
				category == "people" && kind == "person" || category == "trips" && kind == "journey" {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

func browseIdentity(row *suggestion) (kind, identity, title string) {
	if row.Path != "" {
		return "folder", row.Path, query.Basename(row.Path)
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
		size := previewSize(preview)
		if strings.Contains(preview, "-image-preview-") && size > 0 && size < int(^uint(0)>>1) && strings.HasSuffix(strings.ToLower(preview), ".jpg") {
			previews = append(previews, preview)
		}
	}
	if len(previews) == 0 {
		return []browseCover{}
	}
	return []browseCover{{ID: item.ID, Type: item.Type, Width: item.Width, Height: item.Height, Previews: previews}}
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

func (gallery *Gallery) browse(request *http.Request, generation *galleryGeneration,
	entries []*query.Entry, text string, limit int,
) (browsePage, int, error) {
	params := request.URL.Query()
	for _, key := range []string{"browse", "section", "around"} {
		if len(params[key]) > 1 {
			return browsePage{}, 400, fmt.Errorf("%s must appear once", key)
		}
	}
	category := params.Get("browse")
	if category != "home" && !slices.ContainsFunc(browseCategories, func(row browseRow) bool { return row.Key == category }) {
		return browsePage{}, 400, errors.New("invalid browse category")
	}
	if gallery.browseDisabled(category) {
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
	if params.Has("section") {
		if section != "all" && section != "undated" {
			year, err := strconv.Atoi(section)
			if err != nil || year < 1000 || year > 9999 || strconv.Itoa(year) != section {
				return browsePage{}, 400, errors.New("invalid browse section")
			}
		}
		if gallery.browseFlag("date") != (section == "all") || category == "years" && section == "undated" {
			return browsePage{}, 400, errors.New("invalid browse section for category")
		}
		page.Level = "groups"
	}
	if category == "home" && (params.Has("section") || params.Has("around") || params.Has("offset")) {
		return browsePage{}, 400, errors.New("home browse is not paged")
	}
	categoryCounts := make(map[string]int)
	sections := make(map[string]*browseRow)
	groups := make(map[string]*browseGroup)
	countRows := make(map[*suggestion]*suggestion)
	groupTemplates := make(map[string]*suggestion)
	seenIDs := make(map[string]bool)
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		if seenIDs[metadata.item.ID] {
			continue
		}
		seenIDs[metadata.item.ID] = true
		if category == "home" {
			page.Count++
			for _, row := range browseCategories {
				if gallery.browseDisabled(row.Key) {
					continue
				}
				eligible := row.Key == "all" || len(gallery.browseTemplates(metadata, row.Key)) > 0
				if row.Key == "years" {
					eligible = browseSection(metadata) != "undated"
				}
				if eligible {
					categoryCounts[row.Key]++
				}
			}
			continue
		}
		templates := gallery.browseTemplates(metadata, category)
		sectionKey := browseSection(metadata)
		if category == "years" && sectionKey == "undated" {
			continue
		}
		if category != "years" && category != "all" && len(templates) == 0 {
			continue
		}
		if gallery.browseFlag("date") {
			sectionKey = "all"
		}
		if page.Level == "groups" && sectionKey != section {
			continue
		}
		page.Count++
		if page.Level == "sections" {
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
		if category == "years" || category == "all" {
			templates = append([]*suggestion{{Name: "All photos", name: "All photos"}}, templates...)
		}
		seen := make(map[string]bool)
		for _, template := range templates {
			kind, identity, title := browseIdentity(template)
			if template.Query == "" && template.Name == "All photos" {
				kind, identity, title = "all", section, "All photos"
			}
			key := kind + ":" + identity
			if seen[key] {
				continue
			}
			seen[key] = true
			if template.queryError != nil {
				return browsePage{}, 500, template.queryError
			}
			row := groups[key]
			if row == nil {
				row = &browseGroup{browseRow: browseRow{Key: key, Title: title,
					Query: browseQuery(scope, order, browseSectionQuery(section), template.Query)}, Kind: kind,
					Covers: []browseCover{}, identity: template.name}
				groups[key] = row
				groupTemplates[key] = template
			}
			addSuggestion(countRows, groupTemplates[key], metadata)
			row.Count = countRows[groupTemplates[key]].Count
			if template.name < row.identity {
				row.identity, row.Title = template.name, title
				row.Query = browseQuery(scope, order, browseSectionQuery(section), template.Query)
			}
			covers := browseCoverOf(metadata.item)
			if len(covers) > 0 && (len(row.Covers) == 0 || metadata.item.Date > row.date ||
				metadata.item.Date == row.date && metadata.item.ID < row.Covers[0].ID) {
				row.Covers, row.date = covers, metadata.item.Date
			}
		}
	}
	if category == "home" {
		page.Level, page.Limit = "home", 0
		page.Categories = []browseRow{}
		for _, row := range browseCategories {
			if categoryCounts[row.Key] == 0 {
				continue
			}
			row.Count = categoryCounts[row.Key]
			if row.Key == "all" {
				row.Query = browseQuery(scope, order)
			}
			page.Categories = append(page.Categories, row)
		}
		return page, 200, nil
	}
	rows := []browseRow{}
	if page.Level == "sections" {
		for _, row := range sections {
			rows = append(rows, *row)
		}
		slices.SortFunc(rows, func(left, right browseRow) int { return strings.Compare(right.Key, left.Key) })
		if len(rows) > 0 && rows[0].Key == "undated" {
			rows = append(rows[1:], rows[0])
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
			if left.Count != right.Count {
				return right.Count - left.Count
			}
			return strings.Compare(left.Key, right.Key)
		})
		for _, row := range groupRows {
			rows = append(rows, row.browseRow)
		}
		page.Groups = groupRows
	}
	page.Total = len(rows)
	if params.Has("around") {
		index := slices.IndexFunc(rows, func(row browseRow) bool { return row.Key == params.Get("around") })
		if index < 0 {
			return browsePage{}, 404, errors.New("browse anchor not found")
		}
		page.Offset = index / limit * limit
	}
	start := min(page.Offset, len(rows))
	end := start + min(limit, len(rows)-start)
	if page.Level == "sections" {
		page.Sections = rows[start:end]
	} else {
		page.Groups = page.Groups[start:end]
	}
	return page, 200, nil
}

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

type browseRow struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Count int    `json:"count"`
	Query string `json:"query"`
	Cover string `json:"cover,omitempty"`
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
	Notice     string         `json:"notice,omitempty"`
	Search     string         `json:"search,omitempty"`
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
	if category == "stories" {
		return slices.Contains(flags, "date") || slices.Contains(flags, "tag") || slices.Contains(flags, "journey")
	}
	return false
}

func (gallery *Gallery) browseFlag(flag string) bool {
	return gallery.config.Webapp != nil && gallery.config.Webapp.Pages != nil &&
		slices.Contains(gallery.config.Webapp.Pages.Disabled, flag)
}

func browseEligible(metadata *entryMetadata, category string,
	tags bool, user userConfig, mergedPerson bool,
) bool {
	switch category {
	case "years":
		return metadata.browseYear != "undated"
	case "all", "stories":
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

type browseRequest struct {
	category  string
	section   string
	day       string
	scope     string
	order     string
	offset    int
	limit     int
	onThisDay bool
}

func (gallery *Gallery) parseBrowseRequest(request *http.Request, params url.Values,
	category, text string, limit int,
) (browseRequest, error) {
	isCategory := slices.ContainsFunc(browseCategories, func(row browseRow) bool {
		return row.Key == category
	})
	if category != "home" && !isCategory {
		return browseRequest{}, errors.New("invalid browse category")
	}
	if gallery.isBrowseDisabled(request, category) {
		return browseRequest{}, errors.New("browse category is disabled")
	}
	offset, err := pageParameter(params, "offset", 0, 0, 0)
	if err != nil {
		return browseRequest{}, err
	}
	scope, order, err := browseScope(text)
	if err != nil {
		return browseRequest{}, err
	}

	section := params.Get("section")
	day, onThisDay := strings.CutPrefix(section, "day:")
	if !onThisDay {
		day = params.Get("day")
	}
	if onThisDay || params.Has("day") {
		if _, err := time.Parse(time.DateOnly, day); err != nil || category != "years" {
			return browseRequest{}, errors.New("invalid browse day")
		}
	}
	if params.Has("section") && category != "stories" {
		if err := gallery.validateBrowseSection(request, category, section, onThisDay); err != nil {
			return browseRequest{}, err
		}
	}
	if category == "home" && (params.Has("section") || params.Has("around") || params.Has("offset")) {
		return browseRequest{}, errors.New("home browse is not paged")
	}
	return browseRequest{category: category, section: section, day: day, scope: scope,
		order: order, offset: offset, limit: limit, onThisDay: onThisDay}, nil
}

func (gallery *Gallery) validateBrowseSection(request *http.Request,
	category, section string, onThisDay bool,
) error {
	if category == "users" {
		for _, user := range gallery.listedUsers(request) {
			if user.Username == section {
				return nil
			}
		}
		return errors.New("invalid browse user")
	}
	if !onThisDay && section != "all" && section != "undated" {
		year, err := strconv.Atoi(section)
		if err != nil || year < 1000 || year > 9999 || strconv.Itoa(year) != section {
			return errors.New("invalid browse section")
		}
	}
	if gallery.browseFlag("date") != (section == "all") || category == "years" && section == "undated" {
		return errors.New("invalid browse section for category")
	}
	return nil
}

func singleBrowseParameters(params url.Values) error {
	for _, key := range []string{"browse", "section", "around", "day"} {
		if len(params[key]) > 1 {
			return fmt.Errorf("%s must appear once", key)
		}
	}
	return nil
}

func (gallery *Gallery) browse(request *http.Request, generation *galleryGeneration,
	entries []*query.Entry, text string, limit int,
) (browsePage, int, error) {
	params := request.URL.Query()
	if err := singleBrowseParameters(params); err != nil {
		return browsePage{}, 400, err
	}
	category := params.Get("browse")
	if seed, found := strings.CutPrefix(category, "similar:"); found {
		return gallery.browseSimilar(request, generation, entries, text, seed, limit)
	}
	browse, err := gallery.parseBrowseRequest(request, params, category, text, limit)
	if err != nil {
		return browsePage{}, 400, err
	}
	page := browsePage{
		Level: "sections", Category: category, Scope: strings.TrimSpace(text),
		Offset: browse.offset, Limit: browse.limit,
		Categories: []browseRow{}, Sections: []browseRow{}, Groups: []browseGroup{},
	}
	if params.Has("section") {
		page.Level = "groups"
	}

	user, _ := gallery.requestUser(request)
	var merges mergeView
	if (category == "people" || category == "home") && generation.peopleMerges != nil {
		merges, err = gallery.personMergeView(request, generation)
		if err != nil {
			return browsePage{}, 500, err
		}
	}
	if category == "home" {
		page.Level, page.Limit = "home", 0
		page.Categories, page.Count = gallery.browseHome(request, browse, generation, entries, user, merges)
		return page, 200, nil
	}

	var visibleSeeds map[string]bool
	if category == "people" && len(generation.groups) > 0 {
		visibleSeeds, err = gallery.visiblePersonSeeds(request, generation)
		if err != nil {
			return browsePage{}, 500, err
		}
	}
	if category == "people" && page.Level == "sections" && user.Username != "" && user.Share == "" {
		page.Merges = merges.history
	}

	groups := make(map[string]*browseGroup)
	switch {
	case category == "users":
		err = gallery.browseUsers(request, generation, entries, browse, &page, groups)
	case page.Level == "sections":
		page.Sections, page.Count = gallery.browseSections(browse, generation, entries, user, merges)
	default:
		page.Count, err = gallery.browseGroups(browse, generation, entries, user, merges, visibleSeeds, groups)
	}
	if err != nil {
		return browsePage{}, 500, err
	}
	if page.Level == "sections" {
		start, end, err := browseWindow(&page, params, page.Sections)
		if err != nil {
			return browsePage{}, 404, err
		}
		page.Sections = page.Sections[start:end]
		return page, 200, nil
	}

	if err := setBrowseGroupPage(&page, params, groups, generation); err != nil {
		return browsePage{}, 404, err
	}
	return page, 200, nil
}

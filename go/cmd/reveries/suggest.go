package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

type suggestion struct {
	Name        string `json:"name,omitempty"`
	Path        string `json:"path,omitempty"`
	Year        int    `json:"year,omitempty"`
	Count       int    `json:"count"`
	Cover       string `json:"cover,omitempty"`
	Query       string `json:"query"`
	date        string
	name        string
	lower       string
	basename    string
	queryError  error
	browseKind  string
	browseKey   string
	browseTitle string
}

type suggestions struct {
	Tags        []suggestion `json:"tags"`
	Directories []suggestion `json:"directories"`
	Years       []suggestion `json:"years"`
	Places      []suggestion `json:"places"`
	Videos      suggestion   `json:"videos"`
	Recent      []string     `json:"recent"`
}

func (gallery *Gallery) handleSuggest(writer http.ResponseWriter, request *http.Request) {
	params := request.URL.Query()
	maximum := 1000
	if params.Has("browse") {
		maximum = 48
	}
	limit, err := pageParameter(params, "limit", 12, 1, maximum)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	text, _, err := server.QueryText(params["q"])
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	generation := gallery.snapshot()
	if generation == nil || generation.header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}
	if gallery.writeCachedAnswer(writer, request, generation) {
		return
	}
	if category := params.Get("browse"); category == "stories" || category == "after" {
		page, status, err := gallery.browseStories(request, generation, text, limit)
		if err != nil {
			writeError(writer, status, err.Error())
			return
		}
		if page.Notice != "" {
			writeSearchJSON(writer, request, page)
			return
		}
		gallery.writeAnswer(writer, request, generation, page)
		return
	}
	result, err := gallery.executeQuery(request, generation.entries, text, true)
	if err != nil {
		writeError(writer, http.StatusBadRequest, searchError(err))
		return
	}
	var body any
	if params.Has("browse") {
		page, status, err := gallery.browse(request, generation, result.Entries, text, limit)
		if err != nil {
			writeError(writer, status, err.Error())
			return
		}
		body = page
	} else {
		prefix := query.FoldText(params.Get("text"))
		user, _ := gallery.requestUser(request)
		rows, err := suggest(generation, result.Entries, user, prefix, limit)
		if err != nil {
			writeError(writer, http.StatusInternalServerError, err.Error())
			return
		}
		body = rows
	}
	if result.Notice != "" {
		writeSearchJSON(writer, request, body)
		return
	}
	gallery.writeAnswer(writer, request, generation, body)
}

func suggest(generation *galleryGeneration, entries []*query.Entry,
	user userConfig, prefix string, limit int,
) (suggestions, error) {
	tags := map[*suggestion]*suggestion{}
	directories := map[*suggestion]*suggestion{}
	years := map[*suggestion]*suggestion{}
	places := map[*suggestion]*suggestion{}
	body := suggestions{Videos: suggestion{Query: "type:video"}}
	var visible map[string]bool
	if len(generation.events) > 0 {
		visible = make(map[string]bool, len(entries))
	}
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		if visible != nil {
			visible[metadata.item.ID] = true
		}
		for _, tag := range metadata.tags {
			if user.canShowTag(tag.Name) && tagMatches(tag.lower, prefix) {
				addSuggestion(tags, tag, metadata)
			}
		}
		for _, directory := range metadata.directories {
			if strings.HasPrefix(directory.lower, prefix) ||
				strings.HasPrefix(directory.basename, prefix) {
				addSuggestion(directories, directory, metadata)
			}
		}
		if metadata.year != nil && strings.HasPrefix(metadata.year.lower, prefix) {
			addSuggestion(years, metadata.year, metadata)
		}
		if metadata.place != nil && strings.HasPrefix(metadata.place.lower, prefix) {
			addSuggestion(places, metadata.place, metadata)
		}
		if metadata.item.Type == "video" && strings.HasPrefix("videos", prefix) {
			body.Videos.Count++
		}
	}
	body.Tags = suggestionRows(tags, limit)
	body.Directories = suggestionRows(directories, limit)
	body.Places = suggestionRows(places, limit)
	body.Years = suggestionRows(years, len(years))
	for index := range body.Years {
		body.Years[index].Cover = ""
	}
	slices.SortFunc(body.Years, func(left, right suggestion) int {
		return right.Year - left.Year
	})
	body.Years = body.Years[:min(limit, len(body.Years))]
	body.Recent = recentTags(generation.events, visible, user)
	for _, rows := range [][]suggestion{body.Tags, body.Directories, body.Places} {
		for _, row := range rows {
			if row.queryError != nil {
				return suggestions{}, row.queryError
			}
		}
	}
	return body, nil
}

func recentTags(source []events.Event, visible map[string]bool, user userConfig) []string {
	recent := []string{}
	for index := len(source) - 1; index >= 0; index-- {
		event := source[index]
		allowed := slices.ContainsFunc(event.TargetIDs, func(id string) bool {
			return visible[id]
		})
		if !allowed {
			continue
		}
		for _, action := range event.Actions {
			if action.Action == "addTag" && user.canShowTag(action.Value) &&
				!slices.Contains(recent, action.Value) {
				recent = append(recent, action.Value)
				if len(recent) == 10 {
					return recent
				}
			}
		}
	}
	return recent
}

// tagMatches takes a personal tag, @user/name, and a person/ or journey/ tag on
// the name as well as the stored text, so what a person types finds it.
func tagMatches(lower, prefix string) bool {
	if strings.HasPrefix(lower, prefix) {
		return true
	}
	kind, name, found := strings.Cut(lower, "/")
	return found && (strings.HasPrefix(kind, "@") || kind == "person" || kind == "journey") &&
		strings.HasPrefix(name, prefix)
}

func addSuggestion(rows map[*suggestion]*suggestion, template *suggestion, metadata *entryMetadata) {
	row := rows[template]
	if row == nil {
		copy := *template
		row = &copy
		rows[template] = row
	}
	row.Count++
	if row.Count == 1 || metadata.item.Date > row.date {
		row.date = metadata.item.Date
		row.Cover = metadata.cover
	}
}

func suggestionRows(values map[*suggestion]*suggestion, limit int) []suggestion {
	rows := make([]suggestion, 0, len(values))
	for _, row := range values {
		rows = append(rows, *row)
	}
	slices.SortFunc(rows, func(left, right suggestion) int {
		if left.Count != right.Count {
			return right.Count - left.Count
		}
		return strings.Compare(left.name, right.name)
	})
	return rows[:min(limit, len(rows))]
}

func suggestionQuery(key, name string) (string, error) {
	escaped := strings.ReplaceAll(name, `"`, `\"`)
	for _, value := range []string{`"` + name + `"`, "'" + name + "'", name, `"` + escaped + `"`} {
		text := key + value
		parsed, err := query.Parse(text)
		if err != nil || parsed.HasOrderBy {
			continue
		}
		comparison, _ := parsed.Value.(*query.Node)
		if comparison == nil || comparison.Type != "keyValue" || comparison.Key+":" != key {
			continue
		}
		actual, _ := comparison.Value.(*query.Node)
		if actual != nil && actual.Value == name {
			return text, nil
		}
	}
	return "", fmt.Errorf("cannot represent suggestion %q in the query language", name)
}

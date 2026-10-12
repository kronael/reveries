package main

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/query"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

type suggestion struct {
	Name  string `json:"name,omitempty"`
	Path  string `json:"path,omitempty"`
	Year  int    `json:"year,omitempty"`
	Count int    `json:"count"`
	Cover string `json:"cover,omitempty"`
	Query string `json:"query"`
	date  string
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
	limit, err := pageParameter(params, "limit", 12, 1, 1000)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	text, _, err := server.QueryText(params["q"])
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	header, entries := gallery.snapshot()
	if header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}
	result, err := gallery.executeQuery(request, entries, text, true)
	if err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	entries = result.Entries
	prefix := strings.ToLower(params.Get("text"))
	tags := map[string]*suggestion{}
	directories := map[string]*suggestion{}
	years := map[string]*suggestion{}
	places := map[string]*suggestion{}
	body := suggestions{Videos: suggestion{Query: "type:video"}, Recent: []string{}}
	source, err := readEvents(gallery.EventsFile)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not read recent tags")
		return
	}
	var visible map[string]bool
	if len(source) > 0 {
		visible = make(map[string]bool, len(entries))
	}
	for _, entry := range entries {
		fields := entry.Fields
		if visible != nil {
			visible[stringValue(fields["id"], "")] = true
		}
		date := stringValue(fields["date"], "")
		for _, tag := range stringValues(fields["tags"]) {
			if strings.HasPrefix(strings.ToLower(tag), prefix) {
				addSuggestion(tags, tag, "tag:", entry)
			}
		}
		files, _ := fields["files"].([]any)
		seen := map[string]bool{}
		for _, value := range files {
			file, _ := value.(map[string]any)
			path := query.Dirname(stringValue(file["filename"], ""))
			matches := strings.HasPrefix(strings.ToLower(path), prefix) ||
				strings.HasPrefix(strings.ToLower(query.Basename(path)), prefix)
			if path != "" && !seen[path] && matches {
				addSuggestion(directories, path, "path:", entry)
				seen[path] = true
			}
		}
		if len(date) >= 4 {
			addSuggestion(years, date[:4], "year:", entry)
		}
		place := stringValue(fields["city"], "")
		if place != "" && strings.HasPrefix(strings.ToLower(place), prefix) {
			addSuggestion(places, place, "city:", entry)
		}
		if fields["type"] == "video" {
			body.Videos.Count++
		}
	}
	body.Tags = suggestionRows(tags, limit)
	body.Directories = suggestionRows(directories, limit)
	for index := range body.Directories {
		row := &body.Directories[index]
		row.Path, row.Name = row.Name, ""
	}
	body.Places = suggestionRows(places, limit)
	body.Years = suggestionRows(years, len(years))
	for index := range body.Years {
		row := &body.Years[index]
		row.Year, _ = strconv.Atoi(row.Name)
		row.Query = "year:" + row.Name
		row.Name, row.Cover = "", ""
	}
	slices.SortFunc(body.Years, func(left, right suggestion) int {
		return right.Year - left.Year
	})
	body.Years = body.Years[:min(limit, len(body.Years))]
	for index := len(source) - 1; index >= 0 && len(body.Recent) < 10; index-- {
		event := source[index]
		allowed := slices.ContainsFunc(event.TargetIDs, func(id string) bool {
			return visible[id]
		})
		if !allowed {
			continue
		}
		for _, action := range event.Actions {
			if action.Action == "addTag" && !slices.Contains(body.Recent, action.Value) {
				body.Recent = append(body.Recent, action.Value)
				if len(body.Recent) == 10 {
					break
				}
			}
		}
	}
	for _, rows := range [][]suggestion{body.Tags, body.Directories, body.Places} {
		for index := range rows {
			row := &rows[index]
			name := row.Name
			if row.Path != "" {
				name = row.Path
			}
			row.Query, err = suggestionQuery(row.Query, name)
			if err != nil {
				writeError(writer, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	writeSearchJSON(writer, request, body)
}

func addSuggestion(rows map[string]*suggestion, name, key string, entry *query.Entry) {
	row := rows[name]
	if row == nil {
		row = &suggestion{Name: name, Query: key}
		rows[name] = row
	}
	row.Count++
	date := stringValue(entry.Fields["date"], "")
	if row.Count == 1 || date > row.date {
		row.date = date
		row.Cover = ""
		for _, preview := range stringValues(entry.Fields["previews"]) {
			if row.Cover == "" || previewSize(preview) < previewSize(row.Cover) {
				row.Cover = preview
			}
		}
	}
}

func suggestionRows(values map[string]*suggestion, limit int) []suggestion {
	rows := make([]suggestion, 0, len(values))
	for _, row := range values {
		rows = append(rows, *row)
	}
	slices.SortFunc(rows, func(left, right suggestion) int {
		if left.Count != right.Count {
			return right.Count - left.Count
		}
		return strings.Compare(left.Name, right.Name)
	})
	return rows[:min(limit, len(rows))]
}

func suggestionQuery(key, name string) (string, error) {
	for _, value := range []string{`"` + name + `"`, "'" + name + "'", name} {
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

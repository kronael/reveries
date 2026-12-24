package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/slideshow"
)

type searchItem struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Date       string          `json:"date"`
	Width      float64         `json:"width"`
	Height     float64         `json:"height"`
	Previews   []string        `json:"previews"`
	Color      string          `json:"color,omitempty"`
	Tags       []string        `json:"tags,omitempty"`
	Seconds    *float64        `json:"seconds,omitempty"`
	Play       int             `json:"play"`
	Burst      bool            `json:"burst,omitempty"`
	Lat        float64         `json:"lat,omitempty"`
	Lng        float64         `json:"lng,omitempty"`
	Transition *slideshow.Plan `json:"transition,omitempty"`
}

type searchMonth struct {
	Month  string `json:"month"`
	Offset int    `json:"offset"`
}

type searchOrder struct {
	Start     int    `json:"start"`
	Key       string `json:"key,omitempty"`
	Direction string `json:"direction,omitempty"`
}

type searchPage struct {
	Total     int            `json:"total"`
	Offset    int            `json:"offset"`
	Limit     int            `json:"limit"`
	Months    *[]searchMonth `json:"months,omitempty"`
	Slideshow bool           `json:"slideshow,omitempty"`
	Items     []searchItem   `json:"items"`
	Title     string         `json:"title"`
	Nameable  bool           `json:"nameable"`
	Notice    string         `json:"notice,omitempty"`
	OrderBy   *searchOrder   `json:"orderBy,omitempty"`
}

func pageParameter(params url.Values, key string, fallback, minimum, maximum int) (int, error) {
	values, found := params[key]
	if !found {
		return fallback, nil
	}
	if len(values) != 1 {
		return 0, fmt.Errorf("%s must appear once", key)
	}
	value, err := strconv.Atoi(values[0])
	if err != nil || value < minimum || maximum > 0 && value > maximum {
		return 0, fmt.Errorf("invalid %s", key)
	}
	return value, nil
}

func (gallery *Gallery) searchGenerationPage(request *http.Request, generation *galleryGeneration) (searchPage, int, error) {
	page := searchPage{Items: []searchItem{}}
	params := request.URL.Query()
	var err error
	page.Limit, err = pageParameter(params, "limit", 200, 1, 1000)
	if err != nil {
		return page, http.StatusBadRequest, err
	}
	page.Offset, err = pageParameter(params, "offset", 0, 0, 0)
	if err != nil {
		return page, http.StatusBadRequest, err
	}
	text, _, err := server.QueryText(params["q"])
	if err != nil {
		return page, http.StatusBadRequest, err
	}
	if values, found := params["slideshow"]; found {
		if len(values) != 1 || values[0] != "1" {
			return page, http.StatusBadRequest, errors.New("invalid slideshow")
		}
		page.Slideshow = true
	}
	if generation == nil || generation.header == nil {
		return page, http.StatusServiceUnavailable, errors.New("database is not loaded")
	}
	filter := text
	if gallery.canSeeTrash(request) {
		if scope, order, err := browseScope(text); err == nil && scope == trashQuery {
			generation, filter = generation.trash, order
		}
	}
	result, err := gallery.executeQuery(request, generation.entries, filter, true)
	if err != nil {
		return page, http.StatusBadRequest, err
	}
	var orderOffset *int
	page.Title, page.Nameable, orderOffset = listName(text)
	order := result.QueryAST.OrderBy
	if orderOffset != nil {
		page.OrderBy = &searchOrder{Start: *orderOffset}
		if order != nil {
			key, _ := order.Value.(*query.Node)
			if key != nil && key.Type == "orderKey" {
				switch key.Value {
				case "date", "filename", "mtime", "ctime":
					page.OrderBy.Key = key.Value.(string)
					page.OrderBy.Direction, _ = order.Direction.(string)
					if page.OrderBy.Direction == "" {
						page.OrderBy.Direction, _ = key.Direction.(string)
					}
				}
			}
		}
	}
	page.Notice = result.Notice
	entries := result.Entries
	page.Total = len(entries)
	if values, found := params["around"]; found {
		if len(values) != 1 || !server.IsShareID(values[0]) {
			return page, http.StatusBadRequest, errors.New("invalid around id")
		}
		index := slices.IndexFunc(entries, func(entry *query.Entry) bool {
			return strings.HasPrefix(generation.metadata[entry].item.ID, values[0])
		})
		if index >= 0 {
			page.Offset = index / page.Limit * page.Limit
		}
	}
	isDateOrdered := order == nil
	if order != nil {
		key, _ := order.Value.(*query.Node)
		isDateOrdered = key != nil && key.Type == "orderKey" && key.Value == "date"
		if isDateOrdered {
			months := []searchMonth{}
			for index, entry := range entries {
				month := generation.metadata[entry].month
				if month == "" {
					continue
				}
				if len(months) == 0 || months[len(months)-1].Month != month {
					months = append(months, searchMonth{month, index})
				}
			}
			page.Months = &months
		}
	}
	start := min(page.Offset, len(entries))
	end := start + min(page.Limit, len(entries)-start)
	user, _ := gallery.requestUser(request)
	shouldHideTag := func(name string) bool { return !user.canShowTag(name) }
	for index := start; index < end; index++ {
		var previous *query.Entry
		if index > 0 {
			previous = entries[index-1]
		}
		item := generation.metadata[entries[index]].item
		if slices.ContainsFunc(item.Tags, shouldHideTag) {
			item.Tags = slices.DeleteFunc(slices.Clone(item.Tags), shouldHideTag)
		}
		item.Play = playSeconds(entries[index], previous)
		item.Burst = isDateOrdered && !page.Slideshow && isBurst(entries[index], previous)
		if page.Slideshow && len(entries) > 1 {
			plan := slideshow.Between(entries[(index+len(entries)-1)%len(entries)], entries[index], isDateOrdered && index > 0)
			item.Transition = &plan
		}
		page.Items = append(page.Items, item)
	}
	return page, http.StatusOK, nil
}

func playSeconds(entry, previous *query.Entry) int {
	seconds := 4
	isFavorite := func(tag string) bool { return strings.EqualFold(tag, "favorite") }
	if slices.ContainsFunc(stringValues(entry.Fields["tags"]), isFavorite) {
		seconds += 4
	}
	if len(entry.Faces()) > 0 {
		seconds += 2
	}
	if isDuplicate(entry, previous) {
		seconds -= 3
	}
	return seconds
}

func isDuplicate(entry, previous *query.Entry) bool {
	if previous == nil {
		return false
	}
	current, before := entry.Embedding(), previous.Embedding()
	if current == nil || before == nil || current.Model != before.Model ||
		current.Version != before.Version || current.Revision != before.Revision ||
		len(current.Vector.Data) != len(before.Vector.Data) {
		return false
	}
	return query.CosineSimilarity(current.Vector, before.Vector) >= 0.9
}

const burstGap = 2 * time.Minute

func isBurst(entry, previous *query.Entry) bool {
	if previous == nil || entry.Fields["type"] != "image" || previous.Fields["type"] != "image" {
		return false
	}
	taken, err := time.Parse(time.RFC3339, stringValue(entry.Fields["date"], ""))
	if err != nil {
		return false
	}
	before, err := time.Parse(time.RFC3339, stringValue(previous.Fields["date"], ""))
	return err == nil && taken.Sub(before).Abs() <= burstGap && isDuplicate(entry, previous)
}

func thinItem(entry *query.Entry) searchItem {
	fields := entry.Fields
	item := searchItem{
		ID: stringValue(fields["id"], ""), Type: stringValue(fields["type"], ""),
		Date:     stringValue(fields["date"], ""),
		Previews: stringValues(fields["previews"]), Tags: stringValues(fields["tags"]),
	}
	if item.Previews == nil {
		item.Previews = []string{}
	}
	slices.SortStableFunc(item.Previews, func(left, right string) int {
		return previewSize(left) - previewSize(right)
	})
	item.Width, _ = fields["width"].(float64)
	item.Height, _ = fields["height"].(float64)
	item.Lat, _ = fields["latitude"].(float64)
	item.Lng, _ = fields["longitude"].(float64)
	colors := stringValues(fields["vibrantColors"])
	if len(colors) > 1 {
		item.Color = colors[1]
	}
	if item.Type == "video" {
		seconds, _ := fields["duration"].(float64)
		if duration, ok := fields["duration"].(string); ok {
			duration = strings.TrimSuffix(duration, " s")
			for _, part := range strings.Split(duration, ":") {
				value, err := strconv.ParseFloat(part, 64)
				if err != nil || value < 0 {
					seconds = 0
					break
				}
				seconds = seconds*60 + value
			}
		}
		if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
			seconds = 0
		}
		item.Seconds = &seconds
	}
	return item
}

func previewSize(name string) int {
	_, size, found := strings.Cut(name, "-preview-")
	if !found {
		return int(^uint(0) >> 1)
	}
	size, _, _ = strings.Cut(size, ".")
	value, err := strconv.Atoi(size)
	if err != nil {
		return int(^uint(0) >> 1)
	}
	return value
}

func (gallery *Gallery) handleSearch(writer http.ResponseWriter, request *http.Request) {
	generation := gallery.snapshot()
	if gallery.writeCachedAnswer(writer, request, generation) {
		return
	}
	page, status, err := gallery.searchGenerationPage(request, generation)
	if err != nil {
		writeError(writer, status, searchError(err))
		return
	}
	if page.Notice != "" {
		writeSearchJSON(writer, request, page)
		return
	}
	gallery.writeAnswer(writer, request, generation, page)
}

// searchError says what Search could not read without the parser's own report.
func searchError(err error) string {
	var unread *query.ParseError
	if errors.As(err, &unread) && unread.Kind != query.ParseErrorLimit {
		return "Search could not read this. Check the quotes and operators, or type plain words."
	}
	var unknown *query.UnknownKeyError
	if errors.As(err, &unknown) {
		return "Search does not understand “" + unknown.Key + ":”. " +
			"Type plain words, or a filter such as tag:holiday or year:2024."
	}
	return server.ErrorChain(err)
}

func writeSearchJSON(writer http.ResponseWriter, request *http.Request, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render response")
		return
	}
	writeJSONBody(writer, request, data)
}

func (gallery *Gallery) handleEntry(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	if !server.IsShareID(id) {
		writeError(writer, http.StatusNotFound, "entry not found")
		return
	}
	generation := gallery.snapshot()
	if generation == nil || generation.header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}
	generation = gallery.withTrash(request, generation, id)
	entries, err := gallery.query(request, generation.entries, "id:"+id)
	if err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	if len(entries) != 1 {
		writeError(writer, http.StatusNotFound, "entry not found")
		return
	}
	entry, err := mcpEntry(entries[0].Raw)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render entry")
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(entry, &fields); err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render entry")
		return
	}
	user, _ := gallery.requestUser(request)
	tags := []tagQuery{}
	names := []string{}
	for _, tag := range generation.metadata[entries[0]].tags {
		if !user.canShowTag(tag.Name) {
			continue
		}
		names = append(names, tag.Name)
		row := tagQuery{Name: tag.Name, Query: tag.Query}
		if tag.queryError != nil {
			row.Error = tag.queryError.Error()
		}
		tags = append(tags, row)
	}
	if len(names) != len(generation.metadata[entries[0]].tags) {
		if len(names) == 0 {
			delete(fields, "tags")
		} else {
			fields["tags"], err = json.Marshal(names)
			if err != nil {
				writeError(writer, http.StatusInternalServerError, "Could not render tags")
				return
			}
		}
	}
	fields["tagQueries"], err = json.Marshal(tags)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render tag queries")
		return
	}
	if comments := generation.comments[entryID(entries[0])]; len(comments) > 0 && !gallery.isShareUser(request) {
		fields["comments"], err = json.Marshal(entryComments(comments, gallery.accessFor(request).users, user.Username))
		if err != nil {
			writeError(writer, http.StatusInternalServerError, "Could not render comments")
			return
		}
	}
	if link := gallery.ownPhotoLink(request, entryID(entries[0]), user.Username); link != nil {
		fields["share"], err = json.Marshal(link)
		if err != nil {
			writeError(writer, http.StatusInternalServerError, "Could not render the photo link")
			return
		}
	}
	if day := dayQuery(stringValue(entries[0].Fields["date"], "")); day != "" {
		fields["dayQuery"] = json.RawMessage(strconv.Quote(day))
	}
	writeSearchJSON(writer, request, fields)
}

type tagQuery struct {
	Name  string `json:"name"`
	Query string `json:"query,omitempty"`
	Error string `json:"error,omitempty"`
}

type entryComment struct {
	ID   string `json:"id"`
	User string `json:"user,omitempty"`
	Name string `json:"name,omitempty"`
	Date string `json:"date"`
	Text string `json:"text"`
	Own  bool   `json:"own"`
}

func entryComments(comments []events.Comment, users []userConfig, username string) []entryComment {
	rows := make([]entryComment, len(comments))
	for index, comment := range comments {
		name := comment.User
		if author := userIndex(users, comment.User); author >= 0 && users[author].Name != "" {
			name = users[author].Name
		}
		rows[index] = entryComment{
			ID: comment.ID, User: comment.User, Name: name, Date: comment.Date,
			Text: comment.Text, Own: username != "" && comment.User == username,
		}
	}
	return rows
}

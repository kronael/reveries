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

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/slideshow"
	"github.com/kronael/reveries/go/internal/stories"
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

type storyPlace struct {
	Search string `json:"search"`
	Query  string `json:"query"`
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
	Face      string         `json:"face,omitempty"` // of the one person the list is of
	Name      string         `json:"name,omitempty"` // of that person, once they have one
	Notice    string         `json:"notice,omitempty"`
	OrderBy   *searchOrder   `json:"orderBy,omitempty"`
	Story        *storyPlace    `json:"story,omitempty"`
	InTrash      bool           `json:"inTrash,omitempty"`
	InviteFilter string         `json:"inviteFilter,omitempty"`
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
		if scope, order, err := browseScope(text); err == nil && scope == trashQuery && gallery.config.isGalleryTrash() {
			generation, filter, page.InTrash = generation.trash, order, true
		}
	}
	result, err := gallery.executeQuery(request, generation.entries, filter, true)
	if err != nil {
		return page, http.StatusBadRequest, err
	}
	var orderOffset *int
	page.Title, page.Nameable, orderOffset = listName(text)
	order := result.QueryAST.OrderBy
	page.OrderBy = searchOrderOf(orderOffset, order)
	page.Notice = result.Notice
	if key, search := splitStory(text); key != "" {
		page.Story = &storyPlace{Query: storyQuery(key, "")}
		if search != "" {
			page.Story.Search = searchLabel(search)
			page.Title = stories.Title(key) + " · " + page.Story.Search
		}
	}
	entries := result.Entries
	page.Total = len(entries)
	if !page.InTrash {
		page.InviteFilter = gallery.inviteFilterOf(request, text)
		if err := gallery.setListPerson(request, generation, entries, text, &page); err != nil {
			return page, http.StatusInternalServerError, err
		}
	}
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
			months := searchMonths(entries, generation.metadata)
			page.Months = &months
		}
	}
	user, _ := gallery.requestUser(request)
	page.Items = searchItems(entries, generation.metadata, user,
		page.Offset, page.Limit, isDateOrdered, page.Slideshow)
	return page, http.StatusOK, nil
}

func searchOrderOf(offset *int, order *query.Node) *searchOrder {
	if offset == nil {
		return nil
	}
	result := &searchOrder{Start: *offset}
	if order == nil {
		return result
	}
	key, _ := order.Value.(*query.Node)
	if key == nil || key.Type != "orderKey" {
		return result
	}
	switch key.Value {
	case "date", "filename", "mtime", "ctime":
		result.Key = key.Value.(string)
		result.Direction, _ = order.Direction.(string)
		if result.Direction == "" {
			result.Direction, _ = key.Direction.(string)
		}
	}
	return result
}

func searchMonths(entries []*query.Entry, metadata map[*query.Entry]*entryMetadata) []searchMonth {
	months := []searchMonth{}
	for index, entry := range entries {
		month := metadata[entry].month
		if month == "" {
			continue
		}
		if len(months) == 0 || months[len(months)-1].Month != month {
			months = append(months, searchMonth{month, index})
		}
	}
	return months
}

func searchItems(entries []*query.Entry, metadata map[*query.Entry]*entryMetadata,
	user userConfig, offset, limit int, isDateOrdered, isSlideshow bool,
) []searchItem {
	start := min(offset, len(entries))
	end := start + min(limit, len(entries)-start)
	items := make([]searchItem, 0, end-start)
	shouldHideTag := func(name string) bool { return !user.canShowTag(name) }
	for index := start; index < end; index++ {
		var previous *query.Entry
		if index > 0 {
			previous = entries[index-1]
		}
		item := metadata[entries[index]].item
		if slices.ContainsFunc(item.Tags, shouldHideTag) {
			item.Tags = slices.DeleteFunc(slices.Clone(item.Tags), shouldHideTag)
		}
		item.Play = playSeconds(entries[index], previous)
		item.Burst = isDateOrdered && !isSlideshow && isBurst(entries[index], previous)
		if isSlideshow && len(entries) > 1 {
			plan := slideshow.Between(entries[(index+len(entries)-1)%len(entries)], entries[index], isDateOrdered && index > 0)
			item.Transition = &plan
		}
		items = append(items, item)
	}
	return items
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

// searchError says to the person who typed a search what is wrong with it.
func searchError(err error) string {
	var unread *query.ParseError
	if errors.As(err, &unread) {
		return "Search could not read this: " + unread.Message + "."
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

func (gallery *Gallery) inviteFilterOf(request *http.Request, text string) string {
	if !gallery.isAdmin(request) || !gallery.canJoin() {
		return ""
	}
	scope, _, err := browseScope(text)
	if err != nil || scope == "" {
		return ""
	}
	parsed, err := query.Parse(scope)
	if err != nil {
		return ""
	}
	root, _ := parsed.Value.(*query.Node)
	if !isInvitableNode(root) || checkJoins(scope) != nil {
		return ""
	}
	apiServerURL, apiServerTimeout := gallery.config.apiServer()
	if _, err := server.NewQueryExecutor(server.QuerySettings{
		Users:            serverUsers([]userConfig{{Username: "invite", Filter: &scope}}),
		APIServerURL:     apiServerURL,
		APIServerTimeout: apiServerTimeout,
	}, func(string, ...any) {}); err != nil {
		return ""
	}
	return scope
}

func isInvitableNode(node *query.Node) bool {
	if node == nil {
		return false
	}
	switch node.Type {
	case "paren", "not":
		child, _ := node.Value.(*query.Node)
		return isInvitableNode(child)
	case "terms", "and", "or":
		children, _ := node.Value.([]*query.Node)
		return len(children) > 0 && !slices.ContainsFunc(children, func(child *query.Node) bool {
			return !isInvitableNode(child)
		})
	case "keyValue", "cmp":
		var val string
		if valNode, _ := node.Value.(*query.Node); valNode != nil {
			val, _ = valNode.Value.(string)
		}
		switch strings.ToLower(node.Key) {
		case "similar", "face", "person", "story", "semantic", "words":
			return false
		case "path":
			lower := strings.ToLower(val)
			trash := strings.ToLower(trashFolder)
			if lower == trash || strings.HasPrefix(lower, trash+"/") {
				return false
			}
		case "tag":
			if strings.EqualFold(val, "hidden") {
				return false
			}
		}
		return true
	case "inList", "allIn":
		if strings.EqualFold(node.Key, "tags") {
			children, _ := node.Value.([]*query.Node)
			if slices.ContainsFunc(children, func(child *query.Node) bool {
				val, _ := child.Value.(string)
				return strings.EqualFold(val, "hidden")
			}) {
				return false
			}
		}
		return true
	case "inRange", "cmpFn", "existsFn":
		return true
	default:
		return false
	}
}

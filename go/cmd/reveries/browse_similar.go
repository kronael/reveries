package main

import (
	"errors"
	"iter"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const similarLaneLimit = 24

type similarLane struct {
	browseRow
	first  *entryMetadata
	key    string
	photos []*entryMetadata
}

type similarMoments struct {
	tags         bool
	user         userConfig
	datesEnabled bool
}

type similarAlbum struct {
	size int
	last *entryMetadata
}

func similarDay(metadata *entryMetadata) string {
	if metadata.browseYear == "undated" || len(metadata.item.Date) < 10 {
		return ""
	}
	return metadata.item.Date[:10]
}

func (moments similarMoments) albums(metadata *entryMetadata) iter.Seq[*suggestion] {
	return func(yield func(*suggestion) bool) {
		for _, directory := range metadata.directories {
			if !yield(directory) {
				return
			}
		}
		if !moments.tags {
			return
		}
		for _, tag := range metadata.tags {
			if tag.browseKind == "tag" && moments.user.canShowTag(tag.Name) && !yield(tag) {
				return
			}
		}
	}
}

func (moments similarMoments) lane(metadata *entryMetadata, sizes map[string]*similarAlbum) (*similarLane, error) {
	var album *suggestion
	smallest := 0
	for candidate := range moments.albums(metadata) {
		row := sizes[candidate.browseKey]
		if row == nil || row.size < 2 {
			continue
		}
		if album == nil || row.size < smallest ||
			row.size == smallest && candidate.browseKey < album.browseKey {
			album, smallest = candidate, row.size
		}
	}
	lane := &similarLane{browseRow: browseRow{Key: metadata.item.ID}, first: metadata}
	day := similarDay(metadata)
	if album != nil {
		lane.key, lane.Query, lane.Title = album.browseKey, album.Query, album.browseTitle
		return lane, album.queryError
	}
	date, err := time.Parse(time.DateOnly, day)
	if err != nil {
		lane.key, lane.Query, lane.Title = "id:"+metadata.item.ID, "id:"+metadata.item.ID, "Without a date"
		return lane, nil
	}
	lane.key, lane.Query, lane.Title = day, dayQuery(day), "Same day"
	if moments.datesEnabled {
		lane.Title = date.Format("2 January 2006")
	}
	return lane, nil
}

func (lane *similarLane) add(metadata *entryMetadata) {
	if len(lane.photos) == 0 || lane.photos[len(lane.photos)-1] != metadata {
		lane.photos = append(lane.photos, metadata)
	}
}

func (lane *similarLane) arrange() {
	slices.SortFunc(lane.photos, func(left, right *entryMetadata) int {
		if browseNewer(right, left) {
			return -1
		}
		return 1
	})
	start := slices.Index(lane.photos, lane.first)
	if start < 0 {
		lane.photos, start = slices.Insert(lane.photos, 0, lane.first), 0
	}
	lane.Count = len(lane.photos)
	lane.photos = slices.Concat(lane.photos[start:], lane.photos[:start])[:min(lane.Count, similarLaneLimit)]
}

func (gallery *Gallery) similarLanes(request *http.Request, generation *galleryGeneration,
	entries []*query.Entry, scope, order string, chosen *entryMetadata, ranks bool,
) ([]*similarLane, bool, error) {
	user, _ := gallery.requestUser(request)
	moments := similarMoments{user: user, tags: !gallery.browseFlag("tag"),
		datesEnabled: !gallery.browseFlag("date")}
	sizes := map[string]*similarAlbum{}
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		for album := range moments.albums(metadata) {
			row := sizes[album.browseKey]
			if row == nil {
				row = &similarAlbum{}
				sizes[album.browseKey] = row
			}
			if row.last != metadata {
				row.size, row.last = row.size+1, metadata
			}
		}
	}
	lanes := []*similarLane{}
	taken := map[string]*similarLane{}
	add := func(metadata *entryMetadata) error {
		lane, err := moments.lane(metadata, sizes)
		if err != nil {
			return err
		}
		if taken[lane.key] != nil {
			return nil
		}
		lane.Query = browseQuery(scope, order, lane.Query)
		lanes, taken[lane.key] = append(lanes, lane), lane
		return nil
	}
	if err := add(chosen); err != nil {
		return nil, false, err
	}
	var ranked []*query.Entry
	if ranks {
		var err error
		ranked, err = gallery.query(request, generation.entries,
			browseQuery(scope, "", "similar:"+chosen.item.ID)+" order by similar desc")
		if err != nil {
			return nil, false, err
		}
	}
	matched := false
	for _, entry := range ranked {
		metadata := generation.metadata[entry]
		if len(lanes) == similarLaneLimit {
			break
		}
		if metadata.item.ID == chosen.item.ID {
			continue
		}
		matched = true
		if err := add(metadata); err != nil {
			return nil, false, err
		}
	}
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		for album := range moments.albums(metadata) {
			if lane := taken[album.browseKey]; lane != nil {
				lane.add(metadata)
			}
		}
		if lane := taken[similarDay(metadata)]; lane != nil {
			lane.add(metadata)
		}
	}
	for _, lane := range lanes {
		lane.arrange()
	}
	return lanes, matched, nil
}

func (gallery *Gallery) visiblePhoto(request *http.Request,
	generation *galleryGeneration, id string,
) (*query.Entry, error) {
	if !server.IsShareID(id) {
		return nil, nil
	}
	candidates := generation.entries
	if entry := generation.byID[id]; entry != nil {
		candidates = []*query.Entry{entry}
	}
	found, err := gallery.query(request, candidates, "id:"+id)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return found[0], nil
}

func (gallery *Gallery) browseSimilar(request *http.Request, generation *galleryGeneration,
	entries []*query.Entry, text, id string, limit int,
) (browsePage, int, error) {
	params := request.URL.Query()
	if gallery.browseFlag("similar") {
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
	isLane := params.Has("section")
	first := id
	if isLane {
		first = params.Get("section")
	}
	seed, err := gallery.visiblePhoto(request, generation, id)
	if err != nil {
		return browsePage{}, 500, err
	}
	start := seed
	if isLane && seed != nil {
		start, err = gallery.visiblePhoto(request, generation, first)
		if err != nil {
			return browsePage{}, 500, err
		}
	}
	if start == nil {
		return browsePage{}, 404, errors.New("entry not found")
	}
	lanes, matched, err := gallery.similarLanes(request, generation, entries, scope, order,
		generation.metadata[start], !isLane)
	if err != nil {
		return browsePage{}, 500, err
	}
	page := browsePage{Level: "sections", Category: "similar:" + id, Scope: strings.TrimSpace(text),
		Offset: offset, Limit: limit, Count: len(lanes),
		Categories: []browseRow{}, Sections: []browseRow{}, Groups: []browseGroup{}}
	rows := []browseRow{}
	cards := []browseGroup{}
	if isLane {
		page.Level = "groups"
		for _, photo := range lanes[0].photos {
			row := browseRow{Key: photo.item.ID, Title: lanes[0].Title, Count: 1, Query: lanes[0].Query}
			rows = append(rows, row)
			cards = append(cards, browseGroup{browseRow: row, Kind: "photo", Covers: browseCoverOf(photo.item)})
		}
		page.Count = len(rows)
	} else {
		for _, lane := range lanes {
			rows = append(rows, lane.browseRow)
		}
		if seed.Embedding() == nil && len(seed.SimilarityHash().Data) == 0 {
			page.Note = "This photo has not been analysed yet, so similar photos cannot be found."
		} else if !matched {
			page.Note = "No other photos look similar to this one."
		}
	}
	from, to, err := browseWindow(&page, params, rows)
	if err != nil {
		return browsePage{}, 404, err
	}
	if page.Level == "sections" {
		page.Sections = rows[from:to]
	} else {
		page.Groups = cards[from:to]
	}
	return page, 200, nil
}

package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/stories"
)

type entryMetadata struct {
	entry        *query.Entry
	item         searchItem
	month        string
	cover        string
	tags         []*suggestion
	directories  []*suggestion
	year         *suggestion
	place        *suggestion
	browseYear   string
	hasTagAlbum  bool
	hasPerson    bool
	personObject bool
	hasJourney   bool
	hasStill     bool
	points       float64
	score        float64
	faces        []entryFace
	people       []*suggestion
}

type entryFace struct {
	group int
	index int
}

func newGeneration(
	header *common.JSObject, base, entries []*query.Entry,
	source []events.Event,
	groups []*faceGroup, names []string,
) *galleryGeneration {
	generation := &galleryGeneration{
		header: header, baseEntries: base,
		entries: make([]*query.Entry, len(entries)), events: source,
		metadata: make(map[*query.Entry]*entryMetadata, len(entries)),
		byID:     make(map[string]*query.Entry, len(entries)),
		bySource: make(map[string]*query.Entry, len(entries)),
		groups:   groups, names: names,
		comments: events.Comments(source),
	}
	tags := map[string]*suggestion{}
	directories := map[string]*suggestion{}
	years := map[string]*suggestion{}
	places := map[string]*suggestion{}
	for index, original := range entries {
		entry := query.PrepareEntry(original)
		generation.entries[index] = entry
		generation.byID[entryID(entry)] = entry
		metadata := &entryMetadata{entry: entry, item: thinItem(entry)}
		item := &metadata.item
		metadata.points = 1 / float64(max(1, len(entry.Faces())))
		metadata.score = coverScore(entry.Embedding())
		metadata.browseYear = browseSection(metadata)
		metadata.personObject = query.CompareEntry(entry.Fields, "object", "=", "person")
		metadata.hasStill = slices.ContainsFunc(item.Previews, browseStill)
		if len(item.Date) >= 7 {
			metadata.month = item.Date[:7]
		}
		if len(item.Previews) > 0 {
			metadata.cover = item.Previews[0]
		}
		for _, name := range item.Tags {
			row := prepareSuggestion(tags, name, "tag:")
			metadata.tags = append(metadata.tags, row)
			metadata.hasTagAlbum = metadata.hasTagAlbum || row.browseKind == "tag"
			metadata.hasPerson = metadata.hasPerson || row.browseKind == "person"
			metadata.hasJourney = metadata.hasJourney || row.browseKind == "journey"
		}
		seen := map[string]bool{}
		for index, filename := range entryFiles(entry) {
			generation.bySource[sourceKey(index, filename)] = entry
			for path := query.Dirname(filename); path != "" && !seen[path]; path = query.Dirname(path) {
				metadata.directories = append(metadata.directories,
					prepareSuggestion(directories, path, "path:"))
				seen[path] = true
			}
		}
		if len(item.Date) >= 4 {
			metadata.year = prepareSuggestion(years, item.Date[:4], "year:")
		}
		if place := stringValue(entry.Fields["city"], ""); place != "" {
			metadata.place = prepareSuggestion(places, place, "city:")
		}
		generation.metadata[entry] = metadata
	}
	people := make([]*suggestion, len(groups))
	for index, group := range groups {
		seed := fmt.Sprintf("%s.%d", entryID(group.seed), group.seedIndex)
		if names[index] == "" {
			key := "face:" + seed
			people[index] = &suggestion{
				Name: "Unnamed person", Query: key,
				browseKind: "person", browseKey: key, browseTitle: "Unnamed person",
			}
		}
		for member, faceIndex := range group.members {
			entry := generation.byID[entryID(member)]
			if entry.FaceGroups == nil {
				entry.FaceGroups = map[string]int{}
			}
			entry.FaceGroups[seed] = faceIndex
			metadata := generation.metadata[entry]
			metadata.faces = append(metadata.faces, entryFace{group: index, index: faceIndex})
			metadata.people = people
			metadata.hasPerson = true
		}
	}
	if active := activePersonMerges(source); len(active) > 0 {
		generation.peopleMerges = projectPersonMerges(generation, active)
	}
	return generation
}

func entryID(entry *query.Entry) string {
	return stringValue(entry.Fields["id"], "")
}

func entryFiles(entry *query.Entry) func(func(index, name string) bool) {
	return func(yield func(index, name string) bool) {
		files, _ := entry.Fields["files"].([]any)
		for _, value := range files {
			file, _ := value.(map[string]any)
			if !yield(stringValue(file["index"], ""), stringValue(file["filename"], "")) {
				return
			}
		}
	}
}

func sourceKey(indexName, filename string) string {
	return indexName + "\x00" + filename
}

func prepareSuggestion(rows map[string]*suggestion, name, key string) *suggestion {
	if row := rows[name]; row != nil {
		return row
	}
	row := &suggestion{Name: name, name: name, lower: query.FoldText(name)}
	switch key {
	case "path:":
		row.Path, row.Name = name, stories.FolderName(query.Basename(name))
		row.basename = query.FoldText(row.Name)
	case "year:":
		row.Year, _ = strconv.Atoi(name)
		row.Name = ""
	}
	if key == "year:" {
		row.Query = key + name
	} else {
		row.Query, row.queryError = suggestionQuery(key, name)
	}
	kind, identity, title := browseIdentity(row)
	row.browseKind, row.browseKey, row.browseTitle = kind, kind+":"+identity, title
	rows[name] = row
	return row
}

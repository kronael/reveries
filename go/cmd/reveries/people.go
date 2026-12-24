package main

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

type faceGroup struct {
	seed      *query.Entry
	seedIndex int
	members   map[*query.Entry]int
}

func faceCrop(x, y, w, h, width, height float64) (size, position string) {
	side := min(1.5*max(w*width, h*height), min(width, height))
	left := max(0, min((x+w/2)*width-side/2, width-side))
	top := max(0, min((y+h/2)*height-side/2, height-side))
	positionX, positionY := 0.0, 0.0
	if width > side {
		positionX = left / (width - side) * 100
	}
	if height > side {
		positionY = top / (height - side) * 100
	}
	return fmt.Sprintf("%.1f%% %.1f%%", width/side*100, height/side*100),
		fmt.Sprintf("%.1f%% %.1f%%", positionX, positionY)
}

func personNames(groups []*faceGroup, entries []*query.Entry) []string {
	if len(groups) == 0 {
		return nil
	}
	byID := make(map[string]*query.Entry, len(entries))
	for _, entry := range entries {
		byID[entryID(entry)] = entry
	}
	names := make([]string, len(groups))
	for i, group := range groups {
		counts := map[string]int{}
		spellings := map[string]int{}
		for member := range group.members {
			seenNames := map[string]bool{}
			seenSpellings := map[string]bool{}
			for _, tag := range stringValues(byID[entryID(member)].Fields["tags"]) {
				kind, name := browseTag(tag)
				if kind != "person" {
					continue
				}
				lower := query.ToLower(name)
				if !seenNames[lower] {
					counts[lower]++
					seenNames[lower] = true
				}
				if !seenSpellings[name] {
					spellings[name]++
					seenSpellings[name] = true
				}
			}
		}
		winner, maximum := "", 0
		for name, count := range counts {
			if count > maximum {
				winner, maximum = name, count
			} else if count == maximum {
				winner = ""
			}
		}
		best := 0
		for name, count := range spellings {
			if query.ToLower(name) == winner &&
				(count > best || (count == best && name < names[i])) {
				names[i], best = name, count
			}
		}
	}
	return names
}

func removedTags(source []events.Event) map[string]bool {
	removed := map[string]bool{}
	for _, event := range source {
		if event.Type != "userAction" {
			continue
		}
		for _, action := range event.Actions {
			value := action.Value
			if kind, name := browseTag(value); kind == "person" {
				value = "person/" + name
			}
			for _, id := range event.TargetIDs {
				key := id + "\x00" + query.ToLower(value)
				switch action.Action {
				case "addTag":
					removed[key] = false
				case "removeTag":
					removed[key] = true
				}
			}
		}
	}
	return removed
}

func personEvents(
	groups []*faceGroup, names []string, entries []*query.Entry,
	source []events.Event,
) []events.Event {
	if len(groups) == 0 {
		return nil
	}
	byID := make(map[string]*query.Entry, len(entries))
	for _, entry := range entries {
		byID[entryID(entry)] = entry
	}
	removed := removedTags(source)
	var derived []events.Event
	for i, group := range groups {
		if names[i] == "" {
			continue
		}
		tag := "person/" + names[i]
		lower := query.ToLower(tag)
		var targets []string
		for member := range group.members {
			id := entryID(member)
			found := false
			for _, name := range stringValues(byID[id].Fields["tags"]) {
				if query.ToLower(name) == lower {
					found = true
					break
				}
			}
			if !found && !removed[id+"\x00"+lower] {
				targets = append(targets, id)
			}
		}
		if len(targets) > 0 {
			slices.Sort(targets)
			derived = append(derived, events.Event{
				Type: "userAction",
				ID: fmt.Sprintf("person/%s.%d", entryID(group.seed),
					group.seedIndex),
				TargetIDs: targets,
				Actions:   []events.Action{{Action: "addTag", Value: tag}},
			})
		}
	}
	return derived
}

func groupFaces(entries []*query.Entry) []*faceGroup {
	type candidate struct {
		entry     *query.Entry
		index     int
		face      query.Face
		area      float64
		threshold float64
	}
	var faces []candidate
	for _, entry := range entries {
		width, _ := entry.Fields["width"].(float64)
		height, _ := entry.Fields["height"].(float64)
		for index, face := range entry.Faces() {
			threshold, ok := server.LookupFaceThreshold(face.Model)
			if !ok || len(face.Vector.Data) == 0 {
				continue
			}
			faces = append(faces, candidate{
				entry: entry, index: index, face: face,
				area:      face.Width * face.Height * width * height,
				threshold: threshold,
			})
		}
	}
	slices.SortFunc(faces, func(left, right candidate) int {
		if order := cmp.Compare(right.area, left.area); order != 0 {
			return order
		}
		if order := cmp.Compare(entryID(left.entry), entryID(right.entry)); order != 0 {
			return order
		}
		return cmp.Compare(left.index, right.index)
	})
	var groups []*faceGroup
	var seeds []query.Face
	for _, seed := range faces {
		if seed.face.Width < 0.05 {
			continue
		}
		matched := false
		for _, earlier := range seeds {
			if server.CompareFaces(seed.face, earlier) < seed.threshold {
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		group := &faceGroup{
			seed: seed.entry, seedIndex: seed.index,
			members: map[*query.Entry]int{},
		}
		nearest := map[*query.Entry]float64{}
		for _, face := range faces {
			distance := server.CompareFaces(face.face, seed.face)
			if distance >= seed.threshold {
				continue
			}
			best, found := nearest[face.entry]
			if !found || distance < best ||
				(distance == best && face.index < group.members[face.entry]) {
				nearest[face.entry] = distance
				group.members[face.entry] = face.index
			}
		}
		if len(group.members) >= 3 {
			groups = append(groups, group)
			seeds = append(seeds, seed.face)
		}
	}
	return groups
}

func (gallery *Gallery) visiblePersonSeeds(request *http.Request,
	generation *galleryGeneration,
) (map[string]bool, error) {
	seeds := make([]*query.Entry, 0, len(generation.groups))
	for _, group := range generation.groups {
		seeds = append(seeds, generation.byID[entryID(group.seed)])
	}
	visible, err := gallery.query(request, seeds, "")
	if err != nil {
		return nil, err
	}
	visibleSeeds := make(map[string]bool, len(visible))
	for _, seed := range visible {
		visibleSeeds[entryID(seed)] = true
	}
	return visibleSeeds, nil
}

func appendUnnamedPeople(templates []*suggestion, metadata *entryMetadata,
	generation *galleryGeneration, visibleSeeds map[string]bool,
) []*suggestion {
	for _, face := range metadata.faces {
		group := generation.groups[face.group]
		if generation.names[face.group] == "" && visibleSeeds[entryID(group.seed)] {
			templates = append(templates, metadata.people[face.group])
		}
	}
	return templates
}

func setBestPersonFace(row *browseGroup, template *suggestion, entry *query.Entry,
	metadata *entryMetadata, names []string,
) {
	for _, face := range metadata.faces {
		name := names[face.group]
		if template.name == "" && template != metadata.people[face.group] {
			continue
		}
		if template.name != "" &&
			(name == "" || query.ToLower(name) != query.ToLower(template.browseTitle)) {
			continue
		}
		box := entry.Faces()[face.index]
		area := box.Width * box.Height * metadata.item.Width * metadata.item.Height
		if area > row.faceArea || area == row.faceArea &&
			row.face != nil && metadata.item.ID < row.face.item.ID {
			row.face, row.faceIndex, row.faceArea = metadata, face.index, area
		}
	}
}

func personBrowseFace(row *browseGroup, generation *galleryGeneration) *browseFace {
	item := row.face.item
	entry := generation.byID[item.ID]
	box := entry.Faces()[row.faceIndex]
	size, position := faceCrop(box.X, box.Y, box.Width, box.Height, item.Width, item.Height)
	return &browseFace{Size: size, Position: position}
}

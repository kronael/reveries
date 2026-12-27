package main

import (
	"cmp"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/query"
)

type faceGroup struct {
	seed      *query.Entry
	seedIndex int
	members   map[*query.Entry]int
	isClear   bool
}

func (group *faceGroup) photos() map[*query.Entry]bool {
	photos := make(map[*query.Entry]bool, len(group.members))
	for member := range group.members {
		photos[member] = true
	}
	return photos
}

func cardGroups(groups []*faceGroup, names []string) ([]*faceGroup, []string) {
	var cards []*faceGroup
	var cardNames []string
	for index, group := range groups {
		if group.isClear || names[index] != "" {
			cards, cardNames = append(cards, group), append(cardNames, names[index])
		}
	}
	return cards, cardNames
}

// nameClaim is a name on some of the photos of one group.
type nameClaim struct {
	group, photos int // photos of the group that carry the name
	name          string
}

// nameTags is, for each folded name, how each photo that carries it spells it.
func nameTags(entries []*query.Entry) map[string]map[string]string {
	tagged := map[string]map[string]string{}
	for _, entry := range entries {
		for _, tag := range stringValues(entry.Fields["tags"]) {
			kind, name := browseTag(tag)
			if kind != "person" {
				continue
			}
			lower := query.ToLower(name)
			if tagged[lower] == nil {
				tagged[lower] = map[string]string{}
			}
			// Of two spellings on one photo the first in order counts.
			if old := tagged[lower][entryID(entry)]; old == "" || name < old {
				tagged[lower][entryID(entry)] = name
			}
		}
	}
	return tagged
}

// nameClaims puts the best claim first: the most photos with the name, and of
// two groups with as many the smaller one, which the name covers better.
func nameClaims(groups []*faceGroup, tagged map[string]map[string]string) []nameClaim {
	var claims []nameClaim
	for index, group := range groups {
		for name, photos := range tagged {
			count := 0
			for member := range group.members {
				if photos[entryID(member)] != "" {
					count++
				}
			}
			if count > 0 {
				claims = append(claims, nameClaim{index, count, name})
			}
		}
	}
	slices.SortFunc(claims, func(left, right nameClaim) int {
		return cmp.Or(cmp.Compare(right.photos, left.photos),
			cmp.Compare(len(groups[left.group].members), len(groups[right.group].members)),
			cmp.Compare(left.group, right.group), cmp.Compare(left.name, right.name))
	})
	return claims
}

func sharesPhoto(group *faceGroup, photos map[*query.Entry]bool) bool {
	for member := range group.members {
		if photos[member] {
			return true
		}
	}
	return false
}

// isAmbiguous reports that the tags fit claim no better than another one: a
// second free name on the same group, or the same name on an equal group of
// the same photos.
func isAmbiguous(claim nameClaim, claims []nameClaim, groups []*faceGroup,
	holders map[string]map[*query.Entry]bool,
) bool {
	group := groups[claim.group]
	return slices.ContainsFunc(claims, func(other nameClaim) bool {
		if other.photos != claim.photos || other == claim {
			return false
		}
		if other.group == claim.group {
			return !sharesPhoto(group, holders[other.name])
		}
		twin := groups[other.group]
		return other.name == claim.name && len(twin.members) == len(group.members) &&
			sharesPhoto(twin, group.photos())
	})
}

// isMeant reports that the tags of a name point at the group of claim. Half
// of its photos carrying the name do so. For a name that no group holds yet,
// so does a tagged photo that shows no other face, or more tagged photos, and
// more than one, than any other group has.
func isMeant(claim nameClaim, claims []nameClaim, groups []*faceGroup,
	tagged map[string]map[string]string, isHeld bool,
) bool {
	group := groups[claim.group]
	if 2*claim.photos >= len(group.members) {
		return true
	}
	if isHeld {
		return false
	}
	for member := range group.members {
		if len(member.Faces()) == 1 && tagged[claim.name][entryID(member)] != "" {
			return true
		}
	}
	return claim.photos > 1 && !slices.ContainsFunc(claims, func(other nameClaim) bool {
		return other.name == claim.name && other.group != claim.group && other.photos >= claim.photos
	})
}

// spelling is the most frequent way the photos of group spell name.
func spelling(group *faceGroup, photos map[string]string) string {
	counts := map[string]int{}
	for member := range group.members {
		if name := photos[entryID(member)]; name != "" {
			counts[name]++
		}
	}
	chosen, best := "", 0
	for name, count := range counts {
		if count > best || count == best && name < chosen {
			chosen, best = name, count
		}
	}
	return chosen
}

// personNames names the face groups by the person tags of their photos. A tag
// names a whole photo, so a name goes first to the group whose photos carry it
// most, and never to two groups that share a photo.
func personNames(groups []*faceGroup, entries []*query.Entry) []string {
	if len(groups) == 0 {
		return nil
	}
	tagged := nameTags(entries)
	claims := nameClaims(groups, tagged)
	names := make([]string, len(groups))
	holders := map[string]map[*query.Entry]bool{} // the photos of the groups with each name
	for _, claim := range claims {
		group, held := groups[claim.group], holders[claim.name]
		if names[claim.group] != "" || sharesPhoto(group, held) ||
			isAmbiguous(claim, claims, groups, holders) ||
			!isMeant(claim, claims, groups, tagged, held != nil) {
			continue
		}
		names[claim.group] = spelling(group, tagged[claim.name])
		if held == nil {
			holders[claim.name] = group.photos()
		} else {
			maps.Copy(held, group.photos())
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
	names []string,
) []*suggestion {
	for _, face := range metadata.faces {
		if names[face.group] == "" {
			templates = append(templates, metadata.people[face.group])
		}
	}
	return templates
}

// keyOnVisibleFaces moves an unnamed card whose seed face the viewer may not
// see to the face that the card shows, so that no card names a hidden photo.
func keyOnVisibleFaces(groups map[string]*browseGroup, visibleSeeds map[string]bool,
	browse browseRequest, section string,
) {
	for key, row := range groups {
		seed, found := strings.CutPrefix(row.Key, "face:")
		if id, _, _ := parseFaceName(seed); !found || visibleSeeds[id] {
			continue
		}
		if row.face == nil {
			delete(groups, key)
			continue
		}
		row.Key = "face:" + faceName(row.face.item.ID, row.faceIndex)
		row.Query = browseQuery(browse.scope, browse.order, section, row.Key)
	}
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
		order := cmp.Or(cmp.Compare(box.Clearness, row.faceClearness),
			cmp.Compare(area, row.faceArea))
		if row.face == nil || order > 0 || order == 0 && metadata.item.ID < row.face.item.ID {
			row.face, row.faceIndex = metadata, face.index
			row.faceClearness, row.faceArea = box.Clearness, area
		}
	}
}

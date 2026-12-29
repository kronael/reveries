package main

import (
	"crypto/rand"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/server"
)

type mergeSummary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type personCard struct {
	row     *suggestion
	members map[string]bool
	faces   map[string]bool
	parts   []string
	author  string
}

type faceAnchor struct {
	x, y, width, height float64
}

type personIndex struct {
	cards   map[string]*personCard
	merged  map[string]*personCard
	history []mergeSummary
}

type mergeView struct {
	cards   map[string]*personCard
	byEntry map[string][]*suggestion
	aliases map[string]*suggestion
	history []mergeSummary
}

func isPersonMergeEvent(event events.Event) bool {
	return event.Type == "personMerge" || event.Type == "undoPersonMerge"
}

func activePersonMerges(source []events.Event) []events.Event {
	undone := map[string]bool{}
	for _, e := range source {
		if e.Type == "undoPersonMerge" && len(e.Actions) == 1 {
			undone[e.Actions[0].Value] = true
		}
	}
	var active []events.Event
	for _, e := range source {
		if e.Type == "personMerge" && len(e.Actions) == 2 && !undone[e.ID] {
			active = append(active, e)
		}
	}
	byID := map[string]events.Event{}
	for _, e := range active {
		byID["person:"+e.ID] = e
	}
	ordered := make([]events.Event, 0, len(active))
	seen := map[string]bool{}
	var visit func(events.Event)
	visit = func(e events.Event) {
		if seen[e.ID] {
			return
		}
		seen[e.ID] = true
		for _, action := range e.Actions {
			if child, ok := byID[action.Action]; ok {
				visit(child)
			}
		}
		ordered = append(ordered, e)
	}
	for _, e := range active {
		visit(e)
	}
	return ordered
}

func personCards(g *galleryGeneration) map[string]*personCard {
	cards := map[string]*personCard{}
	add := func(row *suggestion, id string) *personCard {
		card := cards[row.browseKey]
		if card == nil {
			card = &personCard{row: row, members: map[string]bool{}, faces: map[string]bool{}}
			cards[row.browseKey] = card
		}
		if row.name < card.row.name {
			card.row = row
		}
		card.members[id] = true
		return card
	}
	for _, entry := range g.entries {
		m := g.metadata[entry]
		for _, row := range m.tags {
			if row.browseKind == "person" {
				add(row, m.item.ID)
			}
		}
		for _, face := range m.faces {
			row := m.people[face.group]
			if row == nil {
				for _, tag := range m.tags {
					if tag.browseKind == "person" && strings.EqualFold(tag.browseTitle, g.names[face.group]) {
						row = tag
						break
					}
				}
				if row == nil {
					continue
				}
			}
			card := add(row, m.item.ID)
			box := entry.Faces()[face.index]
			card.faces[fmt.Sprintf("%s.%d:%g,%g,%g,%g", m.item.ID, face.index, box.X, box.Y, box.Width, box.Height)] = true
		}
	}
	return cards
}

// A stored anchor reads "<photo>.<face index>:x,y,width,height".
func toFaceAnchors(texts []string) map[string][]faceAnchor {
	anchors := map[string][]faceAnchor{}
	for _, text := range texts {
		name, box, _ := strings.Cut(text, ":")
		photo := name[:max(0, strings.LastIndex(name, "."))]
		var anchor faceAnchor
		if _, err := fmt.Sscanf(box, "%g,%g,%g,%g", &anchor.x, &anchor.y,
			&anchor.width, &anchor.height); err == nil {
			anchors[photo] = append(anchors[photo], anchor)
		}
	}
	return anchors
}

// A new detection moves a box a little and renumbers the faces of a photo.
func (anchor faceAnchor) isSameFace(other faceAnchor) bool {
	return math.Abs(anchor.x+anchor.width/2-other.x-other.width/2) <=
		max(anchor.width, other.width)/2 &&
		math.Abs(anchor.y+anchor.height/2-other.y-other.height/2) <=
			max(anchor.height, other.height)/2
}

// A replacement seed, or a name since changed, is the card with the unique
// largest overlap of individual faces.
func resolvePerson(cards map[string]*personCard, action events.Action) *personCard {
	if card := cards[action.Action]; card != nil && !strings.HasPrefix(action.Action, "face:") {
		return card
	}
	var best *personCard
	maxHits := 0
	anchors := toFaceAnchors(strings.Fields(action.Value))
	for _, card := range cards {
		faces := toFaceAnchors(slices.Collect(maps.Keys(card.faces)))
		hits := 0
		for photo, stored := range anchors {
			for _, anchor := range stored {
				if slices.ContainsFunc(faces[photo], anchor.isSameFace) {
					hits++
				}
			}
		}
		if hits > maxHits {
			best, maxHits = card, hits
		} else if hits == maxHits {
			best = nil
		}
	}
	return best
}

func projectPersonMerges(g *galleryGeneration, active []events.Event) *personIndex {
	index := &personIndex{cards: personCards(g), merged: map[string]*personCard{}}
	absorbed := map[string]bool{}
	for _, event := range active {
		key := "person:" + event.ID
		card := &personCard{
			row:     &suggestion{browseKind: "person", browseKey: key, Query: key},
			members: map[string]bool{}, author: event.User,
		}
		titles := []string{}
		for _, id := range event.TargetIDs {
			card.members[id] = true
		}
		for _, endpoint := range event.Actions {
			part := index.merged[endpoint.Action]
			if part == nil {
				part = resolvePerson(index.cards, endpoint)
			}
			title := "Unnamed person"
			if strings.HasPrefix(endpoint.Action, "person:person/") {
				title = strings.TrimPrefix(endpoint.Action, "person:person/")
			}
			if part != nil {
				title = part.row.browseTitle
				maps.Copy(card.members, part.members)
				child := part.row.browseKey
				if index.merged[child] != nil {
					absorbed[child] = true
					card.parts = append(card.parts, part.parts...)
				} else {
					card.parts = append(card.parts, child)
				}
			}
			titles = append(titles, title)
		}
		card.row.browseTitle = titles[0]
		if titles[0] == "Unnamed person" {
			card.row.browseTitle = titles[1]
		}
		index.history = append(index.history, mergeSummary{ID: event.ID, Title: strings.Join(titles, " + ")})
		index.merged[key] = card
	}
	index.history = slices.DeleteFunc(index.history, func(m mergeSummary) bool { return absorbed["person:"+m.ID] })
	for key := range absorbed {
		delete(index.merged, key)
	}
	for _, summary := range index.history {
		card := index.merged["person:"+summary.ID]
		for id := range card.members {
			if entry := g.byID[id]; entry != nil {
				entry.PersonMerges = append(entry.PersonMerges, summary.ID)
			}
		}
	}
	return index
}

func (gallery *Gallery) personMergeView(r *http.Request, g *galleryGeneration) (mergeView, error) {
	index := g.peopleMerges
	if index == nil {
		index = &personIndex{cards: personCards(g)}
	}
	ids := map[string]bool{}
	for _, card := range index.cards {
		maps.Copy(ids, card.members)
	}
	for _, card := range index.merged {
		maps.Copy(ids, card.members)
	}
	shown, err := gallery.visibility(r, g, slices.Collect(maps.Keys(ids)))
	if err != nil {
		return mergeView{}, err
	}
	user, _ := gallery.requestUser(r)
	visible := func(card *personCard) bool {
		for id := range card.members {
			if g.byID[id] == nil {
				if user.Username != card.author || card.author == "" {
					return false
				}
				continue
			}
			if !shown(id) {
				return false
			}
		}
		return true
	}
	view := mergeView{cards: map[string]*personCard{}, aliases: map[string]*suggestion{}, byEntry: map[string][]*suggestion{}}
	for key, card := range index.cards {
		if visible(card) {
			view.cards[key] = card
		}
	}
	for _, m := range index.history {
		key := "person:" + m.ID
		card := index.merged[key]
		for _, part := range card.parts {
			delete(view.cards, part)
		}
		if !visible(card) {
			continue
		}
		view.cards[key] = card
		view.history = append(view.history, m)
		for _, part := range card.parts {
			view.aliases[part] = card.row
		}
		for id := range card.members {
			view.byEntry[id] = append(view.byEntry[id], card.row)
		}
	}
	return view, nil
}

func (gallery *Gallery) handlePersonMerge(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil {
		writeError(w, 400, "Invalid person merge")
		return
	}
	gallery.refreshMutex.Lock()
	defer gallery.refreshMutex.Unlock()
	g := gallery.snapshot()
	if g == nil {
		writeError(w, 503, server.DatabaseNotLoadedMessage)
		return
	}
	if !gallery.isProjectedFrom(versionOf(gallery.EventsFile)) {
		if err := gallery.reloadEventsLocked(); err != nil {
			writeError(w, 500, "Could not load events")
			return
		}
		g = gallery.snapshot()
	}
	view, err := gallery.personMergeView(r, g)
	if err != nil {
		writeError(w, 500, "Could not check access")
		return
	}
	user, _ := gallery.requestUser(r)
	e := events.Event{ID: rand.Text(), User: user.Username}
	if undo := r.PostForm.Get("undo"); undo != "" {
		if !slices.ContainsFunc(view.history, func(m mergeSummary) bool { return m.ID == undo }) {
			writeError(w, 404, "This merge is undone already. Reload the page.")
			return
		}
		e.Type = "undoPersonMerge"
		e.Actions = []events.Action{{Action: "undo", Value: undo}}
	} else {
		e.Type = "personMerge"
		ids := map[string]bool{}
		left, right := r.PostForm.Get("left"), r.PostForm.Get("right")
		if left == right || left == "" || right == "" {
			writeError(w, 400, "Choose two different people.")
			return
		}
		for _, key := range []string{left, right} {
			card := view.cards[key]
			if card == nil {
				writeError(w, 404, "One of the two people is no longer here. Reload the page.")
				return
			}
			maps.Copy(ids, card.members)
			e.Actions = append(e.Actions, events.Action{Action: key, Value: strings.Join(slices.Sorted(maps.Keys(card.faces)), " ")})
		}
		e.TargetIDs = slices.Sorted(maps.Keys(ids))
	}
	if err := events.AppendOne(gallery.EventsFile, e); err != nil {
		writeError(w, 500, "The merge was not saved. Try again.")
		return
	}
	if err := gallery.reloadEventsLocked(); err != nil {
		writeError(w, 500, "The merge was saved but does not show yet. Reload the page.")
		return
	}
	gallery.publishGeneration()
	w.WriteHeader(http.StatusNoContent)
}

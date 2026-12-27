package main

import (
	"net/http"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

// listPersonTerm is the one term of a list's text, such as face: or tag:.
func listPersonTerm(text string) (key, value string) {
	parsed, err := plugins.ParseSearch(text)
	if err != nil {
		return "", ""
	}
	node, _ := parsed.Value.(*query.Node)
	for node != nil && node.Type == "paren" {
		node, _ = node.Value.(*query.Node)
	}
	if node == nil {
		return "", ""
	}
	return node.Key, termValue(node)
}

// personTemplate is the template setBestPersonFace takes for a face group's
// seed or a person's name.
func personTemplate(generation *galleryGeneration, seed, name string) *suggestion {
	group := slices.IndexFunc(generation.groups, func(group *faceGroup) bool {
		return faceName(entryID(group.seed), group.seedIndex) == seed
	})
	if group >= 0 {
		name = generation.names[group]
	}
	if name != "" {
		return &suggestion{name: name, browseTitle: name}
	}
	if group < 0 {
		return nil
	}
	return generation.metadata[generation.byID[entryID(generation.groups[group].seed)]].people[group]
}

// setListPerson gives a list of one person that person's name and face, and
// lets the name be given or changed there.
func (gallery *Gallery) setListPerson(request *http.Request, generation *galleryGeneration,
	entries []*query.Entry, text string, page *searchPage,
) error {
	var people []*suggestion
	switch key, value := listPersonTerm(text); key {
	case "face":
		id, index, ok := parseFaceName(value)
		entry := generation.byID[id]
		if !ok || entry == nil || len(entries) == 0 {
			return nil
		}
		person := personTemplate(generation, server.FaceGroupOf(entry, index), "")
		if person == nil {
			if index < len(entry.Faces()) {
				page.Face = value
			}
			return nil
		}
		if person.name != "" {
			page.Title, page.Name = person.name, person.name
		}
		people = append(people, person)
	case "tag":
		if kind, name := browseTag(value); kind == "person" {
			page.Name, page.Nameable = name, true
			people = append(people, personTemplate(generation, "", name))
		}
	case "person":
		merges, err := gallery.personMergeView(request, generation)
		if err != nil {
			return err
		}
		for part, row := range merges.aliases {
			if row.browseKey != "person:"+value {
				continue
			}
			page.Nameable = true
			if row.browseTitle != "Unnamed person" {
				page.Title, page.Name = row.browseTitle, row.browseTitle
			}
			seed, _ := strings.CutPrefix(part, "face:")
			name, _ := strings.CutPrefix(part, "person:person/")
			if name == part {
				name = ""
			}
			if person := personTemplate(generation, seed, name); person != nil {
				people = append(people, person)
			}
		}
	}
	best := &browseGroup{}
	for _, entry := range entries {
		for _, person := range people {
			setBestPersonFace(best, person, entry, generation.metadata[entry], generation.names)
		}
	}
	if best.face != nil {
		page.Face = faceName(best.face.item.ID, best.faceIndex)
	}
	return nil
}

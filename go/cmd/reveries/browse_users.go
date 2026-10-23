package main

import (
	"net/http"
	"slices"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

func (gallery *Gallery) listedUsers(request *http.Request) []userConfig {
	users := []userConfig{}
	for _, user := range gallery.accessFor(request).users {
		if user.Share == "" {
			users = append(users, user)
		}
	}
	slices.SortFunc(users, func(left, right userConfig) int {
		return strings.Compare(left.Username, right.Username)
	})
	return users
}

func (gallery *Gallery) browseUsers(request *http.Request,
	generation *galleryGeneration, entries []*query.Entry, scope, order string,
	page *browsePage, groups map[string]*browseGroup,
) error {
	sections := map[string]*browseRow{}
	rows := []browseRow{}
	for _, user := range gallery.listedUsers(request) {
		title := user.Name
		if title == "" {
			title = user.Username
		}
		cover, err := gallery.pictureName(request, user.Picture)
		if err != nil {
			return err
		}
		rows = append(rows, browseRow{
			Key: user.Username, Title: title, Cover: cover,
			Query: browseQuery(scope, order, `tag ~ "@`+user.Username+`/"`),
		})
	}
	for index := range rows {
		row := &rows[index]
		sections[row.Key] = row
	}
	if page.Level == "sections" {
		page.Sections = rows
	}
	section := request.URL.Query().Get("section")
	seenIDs := map[string]bool{}
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		if seenIDs[metadata.item.ID] || gallery.browseFlag("tag") {
			continue
		}
		seenIDs[metadata.item.ID] = true
		owners := map[string]bool{}
		for _, tag := range metadata.tags {
			owner := tagOwner(tag.Name)
			row := sections[owner]
			if row == nil {
				continue
			}
			if !owners[owner] {
				row.Count++
			}
			owners[owner] = true
			if page.Level != "groups" || owner != section {
				continue
			}
			template := *tag
			template.browseTitle = strings.TrimPrefix(tag.Name, "@"+owner+"/")
			_, err := addBrowseGroup(groups, &template, metadata,
				browseQuery(scope, order, tag.Query))
			if err != nil {
				return err
			}
		}
		if page.Level == "groups" && owners[section] ||
			page.Level == "sections" && len(owners) > 0 {
			page.Count++
		}
	}
	return nil
}

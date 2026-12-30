package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/server"
)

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
	live := generation
	generation = gallery.withTrash(request, live, id)
	entries, err := gallery.query(request, generation.entries, "id:"+id)
	if err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	if len(entries) != 1 {
		writeError(writer, http.StatusNotFound, "entry not found")
		return
	}
	entry, err := mcpEntry(entries[0].Raw())
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render entry")
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(entry, &fields); err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render entry")
		return
	}
	if generation != live {
		fields["inTrash"] = json.RawMessage("true")
		if day := gallery.config.deletedAfter(entries[0]); day != "" {
			fields["deletedAfter"] = json.RawMessage(strconv.Quote(day))
		}
	}
	user, _ := gallery.requestUser(request)
	if user.isLimited() {
		delete(fields, "appliedEventIds")
	}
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
	// The faces that belong to a person: the others are only searched for.
	if persons := slices.Sorted(maps.Values(entries[0].FaceGroups)); len(persons) > 0 {
		fields["personFaces"], err = json.Marshal(persons)
		if err != nil {
			writeError(writer, http.StatusInternalServerError, "Could not render faces")
			return
		}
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

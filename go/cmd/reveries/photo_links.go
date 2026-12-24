package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/extractor"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

const photoLinkDays = 3650

var errPhotoLinkMissing = errors.New("no such photo link")

type photoLinkConfig struct {
	Name    string    `json:"name" yaml:"name"`
	Photo   string    `json:"photo" yaml:"photo"`
	User    string    `json:"user" yaml:"user"`
	Expires time.Time `json:"expires" yaml:"expires"`
}

type photoLinkAnswer struct {
	Name    string    `json:"name"`
	URL     string    `json:"url"`
	Expires time.Time `json:"expires"`
}

func validatePhotoLinks(links []photoLinkConfig) error {
	seen := map[string]bool{}
	for index, link := range links {
		if link.Name == "" || seen[link.Name] || link.Photo == "" || link.User == "" || link.Expires.IsZero() {
			return fmt.Errorf("invalid photo link record %d", index+1)
		}
		seen[link.Name] = true
	}
	return nil
}

func photoLinkIndex(links []photoLinkConfig, name string) int {
	return slices.IndexFunc(links, func(link photoLinkConfig) bool { return link.Name == name })
}

func (gallery *Gallery) photoLinkRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"/api/links": methods(
			http.HandlerFunc(gallery.handlePhotoLinks), http.MethodGet, http.MethodHead, http.MethodPost,
		),
		"/api/links/{name}": methods(
			http.HandlerFunc(gallery.handlePhotoLinkStop), http.MethodDelete,
		),
	}
}

func (gallery *Gallery) photoLinkURL(request *http.Request, name string) string {
	return strings.TrimSuffix(server.PublicURL(gallery.metaRequest(request)), "/") + "/s/" + url.PathEscape(name)
}

func (gallery *Gallery) handlePhotoLinks(writer http.ResponseWriter, request *http.Request) {
	username, _ := server.RequestUser(request.Context())
	writer.Header().Set("Cache-Control", "no-store")
	if request.Method == http.MethodPost {
		gallery.createPhotoLink(writer, request, username)
		return
	}
	photo, now := request.URL.Query().Get("photo"), time.Now()
	answers := []photoLinkAnswer{}
	for _, link := range gallery.accessFor(request).links {
		if link.Photo == photo && link.User == username && now.Before(link.Expires) {
			answers = append(answers, photoLinkAnswer{link.Name, gallery.photoLinkURL(request, link.Name), link.Expires})
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"links": answers})
}

func (gallery *Gallery) createPhotoLink(writer http.ResponseWriter, request *http.Request, username string) {
	if err := parseForm(writer, request); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	photo := request.PostFormValue("photo")
	name := strings.TrimSpace(request.PostFormValue("name"))
	days, err := strconv.Atoi(request.PostFormValue("days"))
	if err != nil || days < 1 || days > photoLinkDays {
		writeError(writer, http.StatusBadRequest, fmt.Sprintf("Choose 1 to %d days", photoLinkDays))
		return
	}
	if name == "" {
		name = rand.Text()
	} else if !linkName.MatchString(name) {
		writeError(writer, http.StatusBadRequest, "Use lowercase letters, digits and single hyphens in the link name")
		return
	}
	generation := gallery.snapshot()
	shown, err := gallery.visibility(request, generation, []string{photo})
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not check access")
		return
	}
	if generation == nil || generation.byID[photo] == nil || !shown(photo) {
		writeError(writer, http.StatusNotFound, "Photo not found")
		return
	}
	if video := server.VideoPreview(server.MetaEntryOf(generation.byID[photo].Fields).Previews); video != "" {
		if err := extractor.StripVideoMetadata(request.Context(), filepath.Join(gallery.StorageDir, video)); err != nil {
			gallery.errorf("Failed to prepare a shared video: %s", server.ErrorChain(err))
			writeError(writer, http.StatusInternalServerError, "Failed to prepare the video for sharing")
			return
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	link := photoLinkConfig{Name: name, Photo: photo, User: username, Expires: now.AddDate(0, 0, days)}
	taken := false
	err = gallery.editUsersFile(func(snapshot *usersFile) error {
		index := photoLinkIndex(snapshot.Links, name)
		taken = index >= 0 && now.Before(snapshot.Links[index].Expires)
		if taken {
			return fmt.Errorf("the link name %s is taken", name)
		}
		if index >= 0 {
			snapshot.Links = slices.Delete(snapshot.Links, index, index+1)
		}
		snapshot.Links = append(snapshot.Links, link)
		return nil
	})
	switch {
	case taken, errors.Is(err, errUsersInline):
		writeError(writer, http.StatusConflict, err.Error())
	case err != nil:
		gallery.errorf("Failed to save a photo link: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError, "Failed to save the photo link")
	default:
		writeJSON(writer, http.StatusCreated, photoLinkAnswer{name, gallery.photoLinkURL(request, name), link.Expires})
	}
}

func (gallery *Gallery) stopPhotoLink(name string, allowed func(photoLinkConfig) bool) error {
	return gallery.editUsersFile(func(snapshot *usersFile) error {
		index := photoLinkIndex(snapshot.Links, name)
		if index < 0 || !allowed(snapshot.Links[index]) {
			return errPhotoLinkMissing
		}
		snapshot.Links = slices.Delete(snapshot.Links, index, index+1)
		return nil
	})
}

func (gallery *Gallery) handlePhotoLinkStop(writer http.ResponseWriter, request *http.Request) {
	username, _ := server.RequestUser(request.Context())
	err := gallery.stopPhotoLink(request.PathValue("name"), func(link photoLinkConfig) bool {
		return link.User == username
	})
	switch {
	case errors.Is(err, errPhotoLinkMissing):
		writeError(writer, http.StatusNotFound, "No such photo link")
	case err != nil:
		gallery.errorf("Failed to stop a photo link: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError, "Failed to stop the photo link")
	default:
		writer.WriteHeader(http.StatusNoContent)
	}
}

func (gallery *Gallery) linkedPhoto(request *http.Request) (*query.Entry, error) {
	current, generation := gallery.access(), gallery.snapshot()
	index := photoLinkIndex(current.links, request.PathValue("name"))
	if index < 0 || generation == nil || !time.Now().Before(current.links[index].Expires) {
		return nil, nil
	}
	link := current.links[index]
	entry := generation.byID[link.Photo]
	if entry == nil || userIndex(current.users, link.User) < 0 {
		return nil, nil
	}
	seen, err := gallery.queryAs(request.Context(), current,
		server.RequestInfo{Method: http.MethodGet, Username: link.User}, []*query.Entry{entry}, "", false)
	if err != nil || len(seen.Entries) == 0 {
		return nil, err
	}
	return entry, nil
}

func (gallery *Gallery) handlePhotoLink(writer http.ResponseWriter, request *http.Request) {
	setInviteHeaders(writer)
	writer.Header().Set("X-Robots-Tag", "noindex")
	entry, err := gallery.linkedPhoto(request)
	if err != nil {
		gallery.errorf("Failed to open a photo link: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError, "Failed to open the photo link")
		return
	}
	if entry == nil {
		err = pages.Denied(writer, http.StatusNotFound, pages.DeniedData{
			AssetBase: gallery.publicBase(), Title: "This photo is no longer shared",
			Hint: "The link expired or was stopped. Ask the person who sent it for a new link.",
		})
	} else {
		meta := server.MetaEntryOf(entry.Fields)
		data := pages.PhotoData{
			AssetBase: gallery.publicBase(),
			URL:       gallery.photoLinkURL(request, request.PathValue("name")),
			Path:      gallery.publicBase() + "s/" + url.PathEscape(request.PathValue("name")),
			Width:     meta.Width, Height: meta.Height,
			Video: server.VideoPreview(meta.Previews) != "",
		}
		if taken, err := time.Parse(time.RFC3339, stringValue(entry.Fields["date"], "")); err == nil {
			data.Date = taken.Format("2 January 2006")
		}
		err = pages.Photo(writer, data)
	}
	if err != nil {
		gallery.errorf("Failed to serve a photo link: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError, "Failed to serve the photo link")
	}
}

func (gallery *Gallery) handlePhotoLinkFile(preview func([]string) string) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		entry, err := gallery.linkedPhoto(request)
		if err != nil || entry == nil {
			writeError(writer, http.StatusNotFound, "File not found")
			return
		}
		writer.Header().Set("X-Robots-Tag", "noindex")
		gallery.serveStored(writer, request, preview(server.MetaEntryOf(entry.Fields).Previews), "private")
	})
}

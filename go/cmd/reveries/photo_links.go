package main

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/extractor"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/kronael/reveries/go/internal/server/pages"
)

var (
	errPhotoLinkMissing   = errors.New("this link no longer works")
	errPhotoAlreadyShared = errors.New("photo already shared")
)

type photoLinkConfig struct {
	Name    string    `json:"name" yaml:"name"`
	Photo   string    `json:"photo" yaml:"photo"`
	User    string    `json:"user" yaml:"user"`
	Expires time.Time `json:"expires" yaml:"expires"`
}

// photoLinkAnswer has no expires for a link that works for ever.
type photoLinkAnswer struct {
	Name    string    `json:"name"`
	URL     string    `json:"url"`
	Expires time.Time `json:"expires,omitzero"`
}

func validatePhotoLinks(links []photoLinkConfig) error {
	seen := map[string]bool{}
	for index, link := range links {
		if link.Name == "" || seen[link.Name] || link.Photo == "" || link.User == "" {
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
			http.HandlerFunc(gallery.handlePhotoLinkCreate), http.MethodPost,
		),
		"/api/links/{name}": methods(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method == http.MethodDelete {
				gallery.handlePhotoLinkStop(writer, request)
				return
			}
			gallery.handlePhotoLinkChange(writer, request)
		}), http.MethodPost, http.MethodDelete),
	}
}

func (gallery *Gallery) photoLinkURL(request *http.Request, name string) string {
	return strings.TrimSuffix(server.PublicURL(gallery.metaRequest(request)), "/") + "/s/" + url.PathEscape(name)
}

func (gallery *Gallery) ownPhotoLink(request *http.Request, photo, username string) *photoLinkAnswer {
	if gallery.isShareUser(request) {
		return nil
	}
	links := gallery.accessFor(request).links
	index := slices.IndexFunc(links, func(link photoLinkConfig) bool {
		return username != "" && link.Photo == photo && link.User == username && time.Now().Before(link.Expires)
	})
	if index < 0 {
		return nil
	}
	answer := gallery.photoLinkAnswer(request, links[index])
	return &answer
}

func (gallery *Gallery) photoLinkAnswer(request *http.Request, link photoLinkConfig) photoLinkAnswer {
	answer := photoLinkAnswer{Name: link.Name, URL: gallery.photoLinkURL(request, link.Name)}
	if !isForEver(link.Expires) {
		answer.Expires = link.Expires
	}
	return answer
}

func (gallery *Gallery) handlePhotoLinkCreate(writer http.ResponseWriter, request *http.Request) {
	username := server.RequestUser(request.Context())
	writer.Header().Set("Cache-Control", "no-store")
	if err := parseForm(writer, request); err != nil {
		writeError(writer, http.StatusBadRequest, sentence(err.Error()))
		return
	}
	photo := request.PostFormValue("photo")
	now := time.Now().UTC().Truncate(time.Second)
	expires, ok := linkEnd(cmp.Or(request.PostFormValue("days"), forEver), now)
	if !ok {
		writeError(writer, http.StatusBadRequest, fmt.Sprintf("Choose 1 to %d days.", maxLinkDays))
		return
	}
	name, err := secretName(strings.TrimSpace(request.PostFormValue("name")))
	if err != nil {
		writeError(writer, http.StatusBadRequest, sentence(err.Error()))
		return
	}
	generation := gallery.snapshot()
	shown, err := gallery.visibility(request, generation, []string{photo})
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not check access")
		return
	}
	if generation == nil || generation.byID[photo] == nil || !shown(photo) {
		writeError(writer, http.StatusNotFound, "Photo not found.")
		return
	}
	public, err := gallery.query(request, []*query.Entry{generation.byID[photo]}, server.NotHidden)
	if err != nil || len(public) == 0 {
		writeError(writer, http.StatusConflict, "This photo is hidden. Remove the tag “hidden” to share it.")
		return
	}
	previews := server.MetaEntryOf(generation.byID[photo].Fields).Previews
	if server.LargestImagePreview(previews) == "" {
		writeError(writer, http.StatusConflict, "This photo is not ready yet. Try again in a few minutes.")
		return
	}
	if video := sharedVideo(generation.byID[photo]); video != "" {
		if err := extractor.StripVideoMetadata(request.Context(), filepath.Join(gallery.StorageDir, video)); err != nil {
			gallery.errorf("Failed to prepare a shared video: %s", server.ErrorChain(err))
			writeError(writer, http.StatusInternalServerError, "The video could not be prepared for sharing. Try again.")
			return
		}
	}
	link := photoLinkConfig{Name: name, Photo: photo, User: username, Expires: expires}
	err = gallery.editUsersFile(func(snapshot *usersFile) error {
		if slices.ContainsFunc(snapshot.Links, func(link photoLinkConfig) bool {
			return link.Photo == photo && link.User == username && now.Before(link.Expires)
		}) {
			return errPhotoAlreadyShared
		}
		snapshot.Links = append(snapshot.Links, link)
		return nil
	})
	switch {
	case errors.Is(err, errPhotoAlreadyShared):
		writeError(writer, http.StatusConflict, "This photo has a link already. Reload the page to see it.")
	case err != nil:
		gallery.errorf("Failed to save a photo link: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError, "The link was not saved. Try again.")
	default:
		writeJSON(writer, http.StatusCreated, gallery.photoLinkAnswer(request, link))
	}
}

// editPhotoLink changes a link that still works, when allowed says so.
func (gallery *Gallery) editPhotoLink(name string, allowed func(photoLinkConfig) bool,
	change func(link *photoLinkConfig, now time.Time),
) error {
	return gallery.editUsersFile(func(snapshot *usersFile) error {
		index := photoLinkIndex(snapshot.Links, name)
		now := time.Now().UTC().Truncate(time.Second)
		if index < 0 || !allowed(snapshot.Links[index]) || !now.Before(snapshot.Links[index].Expires) {
			return errPhotoLinkMissing
		}
		change(&snapshot.Links[index], now)
		return nil
	})
}

func (gallery *Gallery) stopPhotoLink(name string, allowed func(photoLinkConfig) bool) error {
	return gallery.editPhotoLink(name, allowed, func(link *photoLinkConfig, now time.Time) {
		link.Expires = now
	})
}

func (gallery *Gallery) writePhotoLinkError(writer http.ResponseWriter, err error, doing string) {
	if errors.Is(err, errPhotoLinkMissing) {
		writeError(writer, http.StatusNotFound, "This link no longer works. Reload the page.")
		return
	}
	gallery.errorf("Failed to %s a photo link: %s", doing, server.ErrorChain(err))
	writeError(writer, http.StatusInternalServerError, "The link was not changed. Try again.")
}

// handlePhotoLinkChange gives a link another end, or another name and with it
// another address. Its owner and an admin may.
func (gallery *Gallery) handlePhotoLinkChange(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	if err := parseForm(writer, request); err != nil {
		writeError(writer, http.StatusBadRequest, sentence(err.Error()))
		return
	}
	days, expires := request.PostFormValue("days"), time.Time{}
	if days != "" {
		var ok bool
		if expires, ok = linkEnd(days, time.Now().UTC().Truncate(time.Second)); !ok {
			writeError(writer, http.StatusBadRequest, fmt.Sprintf("Choose 1 to %d days.", maxLinkDays))
			return
		}
	}
	renamed := ""
	if request.PostForm.Has("name") {
		var err error
		if renamed, err = secretName(strings.TrimSpace(request.PostFormValue("name"))); err != nil {
			writeError(writer, http.StatusBadRequest, sentence(err.Error()))
			return
		}
	}
	username, admin := server.RequestUser(request.Context()), gallery.isAdmin(request)
	var changed photoLinkConfig
	err := gallery.editPhotoLink(request.PathValue("name"),
		func(link photoLinkConfig) bool { return admin || link.User == username },
		func(link *photoLinkConfig, _ time.Time) {
			link.Name = cmp.Or(renamed, link.Name)
			if days != "" {
				link.Expires = expires
			}
			changed = *link
		})
	if err != nil {
		gallery.writePhotoLinkError(writer, err, "change")
		return
	}
	writeJSON(writer, http.StatusOK, gallery.photoLinkAnswer(request, changed))
}

func (gallery *Gallery) handlePhotoLinkStop(writer http.ResponseWriter, request *http.Request) {
	username := server.RequestUser(request.Context())
	err := gallery.stopPhotoLink(request.PathValue("name"), func(link photoLinkConfig) bool {
		return link.User == username
	})
	if err != nil {
		gallery.writePhotoLinkError(writer, err, "stop")
		return
	}
	writer.WriteHeader(http.StatusNoContent)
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
		link.User, []*query.Entry{entry}, server.NotHidden, false)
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
		writeError(writer, http.StatusInternalServerError, "The photo did not open. Try again.")
		return
	}
	if entry == nil {
		err = pages.Denied(writer, http.StatusNotFound, pages.DeniedData{
			AssetBase: gallery.publicBase(), Title: "This photo is no longer shared",
			Hint: "The link ended, was stopped or was changed. Ask the person who sent it for a new link.",
		})
	} else {
		meta := server.MetaEntryOf(entry.Fields)
		data := pages.PhotoData{
			AssetBase: gallery.publicBase(),
			URL:       gallery.photoLinkURL(request, request.PathValue("name")),
			Path:      url.PathEscape(request.PathValue("name")),
			Width:     meta.Width, Height: meta.Height,
			Video: sharedVideo(entry) != "",
		}
		if taken, err := time.Parse(time.RFC3339, stringValue(entry.Fields["date"], "")); err == nil {
			data.Date = taken.Format("2 January 2006")
		}
		err = pages.Photo(writer, data)
	}
	if err != nil {
		gallery.errorf("Failed to serve a photo link: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError, "The photo did not open. Try again.")
	}
}

func sharedVideo(entry *query.Entry) string {
	if stringValue(entry.Fields["type"], "") != "video" {
		return ""
	}
	return server.VideoPreview(server.MetaEntryOf(entry.Fields).Previews)
}

func sharedPhoto(entry *query.Entry) string {
	return server.LargestImagePreview(server.MetaEntryOf(entry.Fields).Previews)
}

func (gallery *Gallery) handlePhotoLinkFile(preview func(*query.Entry) string) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		entry, err := gallery.linkedPhoto(request)
		if err != nil || entry == nil {
			writeError(writer, http.StatusNotFound, "File not found")
			return
		}
		writer.Header().Set("X-Robots-Tag", "noindex")
		gallery.serveStored(writer, request, preview(entry), "private, no-cache")
	})
}

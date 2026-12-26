package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/query"
)

const (
	trashFolder = "Trash"
	trashMarker = trashFolder + "/.reveries-trash"
	trashQuery  = `path:"` + trashFolder + `"`
	trashUntil  = "until "
	trashDays   = 180
	trashNote   = "Reveries deletes each folder here after the day in its name.\n"
)

func prepareTrash(root *os.Root) error {
	err := root.Mkdir(trashFolder, 0o777)
	if errors.Is(err, fs.ErrExist) {
		if !hasTrash(root) {
			return fmt.Errorf("the folder %s is not the gallery's own, rename it first", trashFolder)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if err := root.WriteFile(trashMarker, []byte(trashNote), 0o666); err != nil {
		return errors.Join(err, root.Remove(trashFolder))
	}
	return nil
}

func hasTrash(root *os.Root) bool {
	folder, err := root.Lstat(trashFolder)
	if err != nil || !folder.IsDir() {
		return false
	}
	marker, err := root.Lstat(trashMarker)
	return err == nil && marker.Mode().IsRegular()
}

// emptyTrashLoop empties at start and then once a day while somebody is there.
// inGalleryTrash says whether a folder of a source is the gallery's Trash or
// inside it: the gallery asks for an import itself when it changes one.
func inGalleryTrash(source, relative string) bool {
	folder, _, _ := strings.Cut(relative, "/")
	if folder != trashFolder {
		return false
	}
	_, err := os.Lstat(filepath.Join(source, trashMarker))
	return err == nil
}

// emptyTrashLoop empties at start and then once a day while somebody is there.
func (gallery *Gallery) emptyTrashLoop(ctx context.Context) {
	arrivals := gallery.presence.Arrivals()
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	emptied := time.Now()
	gallery.emptyTrash(emptied)
	for {
		select {
		case <-ctx.Done():
			return
		case <-arrivals:
		case <-ticker.C:
		}
		if gallery.presence.Here() && time.Since(emptied) >= 24*time.Hour {
			emptied = time.Now()
			gallery.emptyTrash(emptied)
		}
	}
}

func (gallery *Gallery) emptyTrash(now time.Time) {
	for _, source := range gallery.config.writableSources() {
		gallery.sourceMutex.Lock()
		deleted, err := deleteOldTrash(source.Dir, now)
		gallery.sourceMutex.Unlock()
		if err != nil {
			gallery.errorf("Failed to empty the Trash of %s: %s", source.name(), err)
		}
		if deleted > 0 {
			gallery.logf("deleted %d old folders from the Trash of %s", deleted, source.name())
			gallery.requestImport()
		}
	}
}

// deleteOldTrash removes the folders whose day is over. Anything else that
// somebody puts into the Trash stays.
func deleteOldTrash(dir string, now time.Time) (int, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	// Only removals went through it.
	defer root.Close() //nolint:errcheck
	if !hasTrash(root) {
		return 0, nil
	}
	rows, err := fs.ReadDir(root.FS(), trashFolder)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, row := range rows {
		until, isDay := trashDay(row.Name())
		if !isDay || !row.IsDir() || now.Format(time.DateOnly) <= until {
			continue
		}
		if err := root.RemoveAll(path.Join(trashFolder, row.Name())); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

func trashDay(folder string) (string, bool) {
	day, found := strings.CutPrefix(folder, trashUntil)
	_, err := time.Parse(time.DateOnly, day)
	return day, found && err == nil
}

// deletedAfter is the last day the gallery keeps a photo in Trash, or empty
// when it keeps one of the files for good.
func (config *galleryConfig) deletedAfter(entry *query.Entry) string {
	last := ""
	for index, name := range entryFiles(entry) {
		folder, _, _ := strings.Cut(strings.TrimPrefix(name, trashFolder+"/"), "/")
		day, isDay := trashDay(folder)
		if !isDay || config.writableSource(index) == nil {
			return ""
		}
		last = max(last, day)
	}
	return last
}

// hiddenTrash names the sources whose Trash the gallery hides. A disk that is
// away cannot show the marker, so only a Trash seen without one is shown.
func (config *galleryConfig) hiddenTrash() map[string]bool {
	hidden := map[string]bool{}
	for _, source := range config.Sources {
		_, folderErr := os.Lstat(filepath.Join(source.Dir, trashFolder))
		_, markerErr := os.Lstat(filepath.Join(source.Dir, trashMarker))
		hidden[source.name()] = folderErr != nil || !errors.Is(markerErr, fs.ErrNotExist)
	}
	return hidden
}

// isGalleryTrash says whether `path:"Trash"` asks for the gallery's Trash: a
// source has a marked one, or none shows a folder of that name as somebody's own.
func (config *galleryConfig) isGalleryTrash() bool {
	for _, source := range config.Sources {
		if _, err := os.Lstat(filepath.Join(source.Dir, trashMarker)); err == nil {
			return true
		}
	}
	return !slices.Contains(slices.Collect(maps.Values(config.hiddenTrash())), false)
}

// splitTrash takes the photos that lie only in a hidden Trash out of entries.
// A photo with another copy stays and loses the trashed one.
func splitTrash(entries []*query.Entry, hidden map[string]bool) (live, trash []*query.Entry, err error) {
	isHidden := func(value any) bool {
		file, _ := value.(map[string]any)
		return hidden[stringValue(file["index"], "")] &&
			strings.HasPrefix(stringValue(file["filename"], ""), trashFolder+"/")
	}
	live = make([]*query.Entry, 0, len(entries))
	for _, entry := range entries {
		files, _ := entry.Fields["files"].([]any)
		if !slices.ContainsFunc(files, isHidden) {
			live = append(live, entry)
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(files), isHidden)
		if len(kept) == 0 {
			trash = append(trash, entry)
			continue
		}
		entry, err := entry.WithFiles(kept)
		if err != nil {
			return nil, nil, err
		}
		live = append(live, entry)
	}
	return live, trash, nil
}

func (generation *galleryGeneration) isTrashed(id string) bool {
	return generation != nil && generation.trash != nil && generation.trash.byID[id] != nil
}

func (gallery *Gallery) withTrash(
	request *http.Request, generation *galleryGeneration, id string,
) *galleryGeneration {
	if generation.isTrashed(id) && gallery.canSeeTrash(request) {
		return generation.trash
	}
	return generation
}

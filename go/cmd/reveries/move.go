package main

import (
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

	"github.com/kronael/reveries/go/internal/common"
	galleryindex "github.com/kronael/reveries/go/internal/index"
)

type sourceFile struct {
	name string
	size int64
}

func (file sourceFile) SidecarFilename() string { return file.name }
func (file sourceFile) SidecarSize() float64    { return float64(file.size) }

type fileMove struct{ from, to string }

func (gallery *Gallery) canSeeTrash(request *http.Request) bool {
	user, found := gallery.requestUser(request)
	return found && user.Admin && user.Share == ""
}

func (gallery *Gallery) canMove(request *http.Request) bool {
	return gallery.canSeeTrash(request) && len(gallery.config.writableSources()) > 0
}

func (gallery *Gallery) handleMove(writer http.ResponseWriter, request *http.Request) {
	if !gallery.canMove(request) {
		writeError(writer, http.StatusForbidden, "Only an admin can move photos, and only in folders the gallery may change.")
		return
	}
	if request.Method == http.MethodGet {
		gallery.handleFolders(writer, request)
		return
	}
	if err := parseForm(writer, request); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	restoring := request.PostFormValue("restore") != ""
	folder := strings.Trim(strings.TrimSpace(request.PostFormValue("folder")), "/")
	if restoring && folder != "" {
		writeError(writer, http.StatusBadRequest, "Choose either Put back or a folder, not both.")
		return
	}
	source, photos, err := gallery.selectedFiles(request, request.PostForm["id"])
	if err == nil {
		// A sidecar moves with its photo, so it is written first.
		gallery.waitSidecars()
		gallery.sourceMutex.Lock()
		if restoring {
			err = restoreFiles(source.Dir, photos)
		} else {
			err = moveFiles(source.Dir, photos, folder)
		}
		gallery.sourceMutex.Unlock()
	}
	if err != nil {
		if restoring {
			gallery.errorf("Failed to put back photos: %s", err)
			writeError(writer, http.StatusConflict, sentence("Could not put back: "+err.Error()+". Use Move to choose a folder"))
		} else {
			gallery.errorf("Failed to move photos: %s", err)
			writeError(writer, http.StatusConflict, sentence("Could not move: "+err.Error()))
		}
		return
	}
	gallery.requestImport()
	writer.WriteHeader(http.StatusNoContent)
}

func (gallery *Gallery) handleFolders(writer http.ResponseWriter, request *http.Request) {
	entries, err := gallery.query(request, gallery.loadedEntries(), "")
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "The folders did not load. Try again.")
		return
	}
	writable := map[string]bool{}
	for _, source := range gallery.config.writableSources() {
		writable[source.name()] = true
	}
	folders := map[string]bool{}
	for _, entry := range entries {
		for index, name := range entryFiles(entry) {
			folder := path.Dir(name)
			if folder != "." && !strings.HasPrefix(name, trashFolder+"/") && writable[index] {
				folders[folder] = true
			}
		}
	}
	names := make([]string, 0, len(folders))
	for folder := range folders {
		names = append(names, folder)
	}
	slices.Sort(names)
	writer.Header().Set("Cache-Control", "no-store")
	writeJSON(writer, http.StatusOK, names)
}

func (gallery *Gallery) selectedFiles(request *http.Request, ids []string) (*sourceConfig, []string, error) {
	var source *sourceConfig
	names := []string{}
	for _, id := range ids {
		generation := gallery.withTrash(request, gallery.snapshot(), id)
		shown, err := gallery.visibility(request, generation, []string{id})
		if err != nil {
			return nil, nil, err
		}
		if !shown(id) {
			return nil, nil, errors.New("a selected photo is no longer in the gallery")
		}
		for index, name := range entryFiles(generation.byID[id]) {
			owner := gallery.config.writableSource(index)
			if owner == nil {
				return nil, nil, fmt.Errorf("%s is in %s, where the gallery may not change files", name, index)
			}
			if source != nil && source != owner {
				return nil, nil, fmt.Errorf("the photos are in %s and in %s, select photos from one of them", source.name(), owner.name())
			}
			source = owner
			names = append(names, name)
		}
	}
	if source == nil {
		return nil, nil, errors.New("no photo is selected")
	}
	return source, names, nil
}

func moveFiles(dir string, photos []string, folder string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	// Only renames went through it.
	defer root.Close() //nolint:errcheck
	for _, photo := range photos {
		if linked, _ := galleryindex.Folder(dir, photo); linked != dir {
			return fmt.Errorf("%s is in a linked folder: move it by hand", photo)
		}
	}
	folders := map[string][]string{folder: photos}
	if folder != trashFolder {
		if err := checkFolder(root, folder); err != nil {
			return err
		}
	} else {
		until := path.Join(trashFolder, trashUntil+time.Now().AddDate(0, 0, trashDays).Format(time.DateOnly))
		folders = map[string][]string{}
		for _, photo := range photos {
			if !strings.HasPrefix(photo, trashFolder+"/") {
				to := path.Join(until, path.Dir(photo))
				folders[to] = append(folders[to], photo)
			}
		}
		if len(folders) == 0 {
			return fmt.Errorf("the photos are in %s already", trashFolder)
		}
	}
	moves, err := planMoves(root, folders)
	if err != nil {
		return err
	}
	// Made after the checks: a disk that is not mounted must get no Trash folder.
	if folder == trashFolder {
		if err := prepareTrash(root); err != nil {
			return err
		}
	}
	return moveTogether(root, moves)
}

// restoreFolder returns the folder a trashed photo came from ("." for the top
// of the source), or false when the photo has no Trash/until <date>/ prefix.
func restoreFolder(photo string) (string, bool) {
	rest, inTrash := strings.CutPrefix(photo, trashFolder+"/")
	if !inTrash {
		return "", false
	}
	dayFolder, tail, hasTail := strings.Cut(rest, "/")
	if !hasTail {
		return "", false
	}
	if _, isDay := trashDay(dayFolder); !isDay {
		return "", false
	}
	return path.Dir(tail), true
}

func restoreFiles(dir string, photos []string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	// Only renames went through it.
	defer root.Close() //nolint:errcheck
	folders := map[string][]string{}
	for _, photo := range photos {
		if linked, _ := galleryindex.Folder(dir, photo); linked != dir {
			return fmt.Errorf("%s is in a linked folder: move it by hand", photo)
		}
		to, ok := restoreFolder(photo)
		if !ok {
			return fmt.Errorf("%s has no original folder", photo)
		}
		if to != "." {
			if err := checkFolder(root, to); err != nil {
				return err
			}
		}
		folders[to] = append(folders[to], photo)
	}
	moves, err := planMoves(root, folders)
	if err != nil {
		return err
	}
	return moveTogether(root, moves)
}

// planMoves checks every folder, so that a refusal changes nothing.
func planMoves(root *os.Root, folders map[string][]string) ([]fileMove, error) {
	moves := []fileMove{}
	for _, folder := range slices.Sorted(maps.Keys(folders)) {
		files, err := withCompanions(root, folders[folder], folder)
		if err != nil {
			return nil, err
		}
		if err := checkNames(root, files, folder); err != nil {
			return nil, err
		}
		for _, file := range files {
			moves = append(moves, fileMove{file.name, path.Join(folder, path.Base(file.name))})
		}
	}
	return moves, nil
}

func moveTogether(root *os.Root, moves []fileMove) error {
	for index, move := range moves {
		var err error
		if dir := path.Dir(move.to); dir != "." {
			err = root.MkdirAll(dir, 0o777)
		}
		if err == nil {
			err = moveFile(root, move.from, move.to)
		}
		if err != nil {
			for _, moved := range moves[:index] {
				err = errors.Join(err, root.Rename(moved.to, moved.from))
			}
			return err
		}
	}
	return nil
}

func moveFile(root *os.Root, from, to string) error {
	_, err := root.Lstat(to)
	if err == nil {
		return fmt.Errorf("%s exists already", to)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return root.Rename(from, to)
}

func checkFolder(root *os.Root, folder string) error {
	if folder == "" {
		return errors.New("type a folder name")
	}
	top, _, _ := strings.Cut(folder, "/")
	if strings.EqualFold(top, trashFolder) {
		return fmt.Errorf("%s has no folders of its own", trashFolder)
	}
	_, err := suggestionQuery("path:", folder)
	if err != nil || !filepath.IsLocal(folder) || path.Clean(folder) != folder ||
		strings.ContainsRune(folder, '\\') || strings.HasPrefix(folder, ".") || strings.Contains(folder, "/.") {
		return fmt.Errorf("%q cannot be a folder name", folder)
	}
	for parent := folder; parent != "."; parent = path.Dir(parent) {
		if info, err := root.Lstat(parent); err == nil && !info.IsDir() {
			return fmt.Errorf("%s is not a folder", parent)
		}
	}
	return nil
}

func withCompanions(root *os.Root, photos []string, folder string) ([]sourceFile, error) {
	files := []sourceFile{}
	groups := map[string]*common.SidecarMap[sourceFile]{}
	for _, photo := range photos {
		from := path.Dir(photo)
		if from == folder {
			continue
		}
		if groups[from] == nil {
			listed, err := listFolder(root, from)
			if err != nil {
				return nil, err
			}
			groups[from], err = common.MapNameToSidecars(listed)
			if err != nil {
				return nil, err
			}
		}
		group, _, err := common.GetSidecarsByFilename(groups[from], photo)
		if err != nil {
			return nil, err
		}
		isPhoto := func(file sourceFile) bool { return file.name == photo }
		if group == nil || !slices.ContainsFunc(*group, isPhoto) {
			return nil, fmt.Errorf("%s is no longer there", photo)
		}
		if !slices.ContainsFunc(files, isPhoto) {
			files = append(files, *group...)
		}
	}
	return files, nil
}

func checkNames(root *os.Root, files []sourceFile, folder string) error {
	listed, err := listFolder(root, folder)
	if err != nil {
		return err
	}
	groups, err := common.MapNameToSidecars(slices.Concat(listed, files))
	if err != nil {
		return err
	}
	for _, group := range groups.Values() {
		first := (*group)[0].name
		for _, file := range *group {
			if path.Dir(file.name) != path.Dir(first) {
				place := folder
				if place == "." {
					place = "the top folder"
				}
				return fmt.Errorf("%s and %s would have the same name in %s", first, file.name, place)
			}
		}
	}
	return nil
}

func listFolder(root *os.Root, folder string) ([]sourceFile, error) {
	rows, err := fs.ReadDir(root.FS(), folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files := []sourceFile{}
	for _, row := range rows {
		info, err := row.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			files = append(files, sourceFile{path.Join(folder, row.Name()), info.Size()})
		}
	}
	return files, nil
}

package index

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Walk is filepath.WalkDir that also enters the folders linked directly in
// root. Such a link reaches visit as a link while its target is away, or empty
// as an unmounted disk is. Every other link is refused.
func Walk(root string, visit fs.WalkDirFunc, refused func(filename string)) error {
	return filepath.WalkDir(root, func(filename string, item fs.DirEntry, walkErr error) error {
		if walkErr != nil || item.Type()&fs.ModeSymlink == 0 {
			return visit(filename, item, walkErr)
		}
		target, err := filepath.EvalSymlinks(filename)
		direct := filepath.Dir(filename) == filepath.Clean(root)
		// A dead disk or a locked folder above the target is no missing file.
		if direct && (err != nil || emptyFolder(target)) {
			return visit(filename, item, nil)
		}
		info, err := os.Stat(filename)
		// A folder that root holds, or that holds root, would be read twice.
		if !direct || err != nil || !info.IsDir() || contains(root, target) || contains(target, root) {
			refused(filename)
			return nil
		}
		// The slash makes WalkDir read the target.
		err = filepath.WalkDir(filename+"/", func(name string, item fs.DirEntry, walkErr error) error {
			if walkErr == nil && item.Type()&fs.ModeSymlink != 0 {
				refused(name)
				return nil
			}
			return visit(filepath.Clean(name), item, walkErr)
		})
		if target, gone := filepath.EvalSymlinks(filename); err == nil && (gone != nil || emptyFolder(target)) {
			return fmt.Errorf("linked folder %s went away while it was read", filename)
		}
		return err
	})
}

// Folder names the folder to open for a photo of a source, and the photo below
// it: the source, or the folder linked directly in it.
func Folder(source, name string) (folder, below string) {
	top, rest, nested := strings.Cut(name, "/")
	if nested && filepath.IsLocal(top) {
		linked := filepath.Join(source, top)
		if info, err := os.Lstat(linked); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return linked, rest
		}
	}
	return source, name
}

func contains(folder, name string) bool {
	return name == folder || strings.HasPrefix(name, strings.TrimSuffix(folder, "/")+"/")
}

func emptyFolder(name string) bool {
	folder, err := os.Open(name)
	if err != nil {
		return false
	}
	// Only read.
	defer folder.Close() //nolint:errcheck
	_, err = folder.Readdirnames(1)
	return errors.Is(err, io.EOF)
}

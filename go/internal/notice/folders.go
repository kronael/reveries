// Package notice asks the kernel for notices about folders (inotify). The
// notices wait in the kernel until Read takes them: nothing runs when one
// arrives, and waiting for them touches no disk.
package notice

import (
	"bytes"
	"encoding/binary"
	"errors"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const (
	changes = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MODIFY | unix.IN_CLOSE_WRITE |
		unix.IN_ATTRIB | unix.IN_MOVED_FROM | unix.IN_MOVED_TO |
		unix.IN_DELETE_SELF | unix.IN_MOVE_SELF
	// Network drives and unmounted disks give no notices, so a look is due on
	// each new day anyway, and more often when a folder could not be watched.
	lookUnwatched = 10 * time.Minute
)

// Folders is a set of watched folders. It is not safe for concurrent use.
type Folders struct {
	logf    func(string, ...any)
	fd      int
	folders map[int32]string
	// lost says that the kernel dropped notices, unwatched that some folder
	// gives none.
	lost      bool
	unwatched bool
	said      bool
}

// NewFolders watches nothing yet.
func NewFolders(logf func(string, ...any)) *Folders {
	folders := &Folders{logf: logf, fd: -1}
	folders.Reset()
	return folders
}

// Reset drops every watch and every waiting notice. The caller then adds each
// folder before reading it, so no change is missed.
func (folders *Folders) Reset() {
	folders.Close()
	folders.folders = map[int32]string{}
	folders.lost, folders.unwatched = false, false
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		folders.miss("any folder", err)
		return
	}
	folders.fd = fd
}

// Add watches one folder, not the folders in it, and says whether it does. A
// folder that is gone or may not be read is left out without a word: the walk
// that reads it reports that.
func (folders *Folders) Add(folder string) bool {
	if folders.fd < 0 {
		folders.unwatched = true
		return false
	}
	watch, err := unix.InotifyAddWatch(folders.fd, folder, changes)
	switch {
	case err == nil:
		folders.folders[int32(watch)] = folder
		return true
	case !errors.Is(err, unix.ENOENT) && !errors.Is(err, unix.EACCES):
		folders.miss(folder, err)
	}
	return false
}

func (folders *Folders) miss(folder string, err error) {
	folders.unwatched = true
	if folders.said || folders.logf == nil {
		return
	}
	folders.said = true
	hint := ""
	switch {
	case errors.Is(err, unix.ENOSPC):
		hint = ", raise fs.inotify.max_user_watches"
	case errors.Is(err, unix.EMFILE):
		hint = ", raise fs.inotify.max_user_instances"
	}
	folders.logf("Cannot watch %s: %v%s. New files show later", folder, err, hint)
}

// Fail says that a folder gives no notices, such as a source that is away.
func (folders *Folders) Fail() { folders.unwatched = true }

// Read takes the waiting notices and says whether one of them matters. A nil
// relevant takes all. Lost notices always matter.
func (folders *Folders) Read(relevant func(path string) bool) bool {
	changed := false
	var buffer [64 * 1024]byte
	for folders.fd >= 0 {
		size, err := unix.Read(folders.fd, buffer[:])
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil || size < unix.SizeofInotifyEvent {
			break
		}
		for offset := 0; offset+unix.SizeofInotifyEvent <= size; {
			// struct inotify_event: wd, mask, cookie, len, name[len]
			event := buffer[offset:]
			watch := int32(binary.NativeEndian.Uint32(event))
			mask := binary.NativeEndian.Uint32(event[4:])
			length := int(binary.NativeEndian.Uint32(event[12:]))
			name := string(bytes.TrimRight(event[unix.SizeofInotifyEvent:unix.SizeofInotifyEvent+length], "\x00"))
			offset += unix.SizeofInotifyEvent + length
			if mask&unix.IN_Q_OVERFLOW != 0 {
				folders.lost = true
				changed = true
				continue
			}
			path := filepath.Join(folders.folders[watch], name)
			changed = changed || relevant == nil || relevant(path)
		}
	}
	return changed
}

// Due says whether to read the folders although no notice asks for it: after
// lost notices, on a day after that of the last look, and where a folder is not watched also when
// somebody arrives and every ten minutes.
func (folders *Folders) Due(looked time.Time, arrived bool) bool {
	return folders.lost || looked.Format(time.DateOnly) != time.Now().Format(time.DateOnly) ||
		folders.unwatched && (arrived || time.Since(looked) >= lookUnwatched)
}

// Close drops every watch.
func (folders *Folders) Close() {
	if folders.fd >= 0 {
		// nothing was written, so there is nothing to lose
		_ = unix.Close(folders.fd)
		folders.fd = -1
	}
}

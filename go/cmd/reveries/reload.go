package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"

	kernelnotice "github.com/kronael/reveries/go/internal/notice"
)

// reloadInterval is how often the waiting notices are read while somebody is
// there, and the pause between two batches of face groups.
const reloadInterval = 100 * time.Millisecond

type fileVersion struct {
	exists   bool
	size     int64
	modified int64
	device   uint64
	inode    uint64
	failure  string
}

// dataWatch follows database.db and events.db, which other commands write too.
type dataWatch struct {
	gallery          *Gallery
	folders          *kernelnotice.Folders
	looked           time.Time
	database, events fileVersion
}

func (gallery *Gallery) watch(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	if ctx.Err() != nil {
		close(done)
		return done
	}
	data := &dataWatch{gallery: gallery, folders: kernelnotice.NewFolders(gallery.errorf)}
	data.database, data.events = data.versions()
	if err := gallery.reload(); err != nil {
		gallery.errorf("Database reload failed: %s", err)
	}
	arrivals := gallery.presence.Arrivals()
	go func() {
		defer close(done)
		defer data.folders.Close()
		data.run(ctx, arrivals)
	}()
	return done
}

func (data *dataWatch) run(ctx context.Context, arrivals <-chan struct{}) {
	ticker := time.NewTicker(reloadInterval)
	defer ticker.Stop()
	for {
		published, arrived := false, false
		select {
		case <-ctx.Done():
			return
		case <-data.gallery.published:
			published = true
		case <-arrivals:
			arrived = true
		case <-ticker.C:
		}
		here := data.gallery.presence.Here()
		// The ticker may run before the arrival is taken.
		select {
		case <-arrivals:
			arrived = true
		default:
		}
		if published || here && (data.folders.Read(data.concerns) || data.folders.Due(data.looked, arrived)) {
			data.look()
		}
		if err := data.gallery.groupWaitingFaces(); err != nil {
			data.gallery.errorf("Face grouping failed: %s", err)
		}
	}
}

func (data *dataWatch) concerns(path string) bool {
	return path == filepath.Clean(data.gallery.DatabaseFile) || path == filepath.Clean(data.gallery.EventsFile)
}

// versions watches the folders of the two files and then reads what is there.
func (data *dataWatch) versions() (database, events fileVersion) {
	data.looked = time.Now()
	data.folders.Reset()
	for _, file := range []string{data.gallery.DatabaseFile, data.gallery.EventsFile} {
		if file != "" && !data.folders.Add(filepath.Dir(file)) {
			data.folders.Fail()
		}
	}
	return versionOf(data.gallery.DatabaseFile), versionOf(data.gallery.EventsFile)
}

// look loads what changed since the last look.
func (data *dataWatch) look() {
	database, events := data.versions()
	databaseChanged := database != data.database
	eventsChanged := events != data.events && !data.gallery.isProjectedFrom(events)
	data.database, data.events = database, events
	failure := "Database reload failed: %s"
	if !databaseChanged {
		if !eventsChanged {
			return
		}
		failure = "Event replay failed: %s"
	}
	if err := data.gallery.reload(); err != nil {
		data.gallery.errorf(failure, err)
	}
}

func versionOf(filename string) fileVersion {
	if filename == "" {
		return fileVersion{}
	}
	info, err := os.Stat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return fileVersion{}
	}
	if err != nil {
		return fileVersion{failure: err.Error()}
	}
	version := fileVersion{
		exists: true, size: info.Size(), modified: info.ModTime().UnixNano(),
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		version.device = uint64(stat.Dev)
		version.inode = stat.Ino
	}
	return version
}

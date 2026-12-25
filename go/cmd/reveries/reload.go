package main

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

const reloadInterval = 100 * time.Millisecond

type fileVersion struct {
	exists   bool
	size     int64
	modified int64
	device   uint64
	inode    uint64
	failure  string
}

func (gallery *Gallery) watch(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	if ctx.Err() != nil {
		close(done)
		return done
	}
	databaseVersion := versionOf(gallery.DatabaseFile)
	eventsVersion := versionOf(gallery.EventsFile)
	if err := gallery.reload(); err != nil {
		gallery.errorf("Database reload failed: %s", err)
	}
	go func() {
		defer close(done)
		gallery.watchFiles(ctx, reloadInterval, databaseVersion, eventsVersion)
	}()
	return done
}

func (gallery *Gallery) watchFiles(
	ctx context.Context,
	interval time.Duration,
	databaseVersion, eventsVersion fileVersion,
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			nextDatabase := versionOf(gallery.DatabaseFile)
			nextEvents := versionOf(gallery.EventsFile)
			databaseChanged := nextDatabase != databaseVersion
			eventsChanged := nextEvents != eventsVersion &&
				!gallery.isProjectedFrom(nextEvents)
			databaseVersion = nextDatabase
			eventsVersion = nextEvents
			if databaseChanged {
				if err := gallery.reload(); err != nil {
					gallery.errorf("Database reload failed: %s", err)
					continue
				}
				continue
			}
			if eventsChanged {
				if err := gallery.reload(); err != nil {
					gallery.errorf("Event replay failed: %s", err)
					continue
				}
			}
			if err := gallery.groupWaitingFaces(); err != nil {
				gallery.errorf("Face grouping failed: %s", err)
			}
		}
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

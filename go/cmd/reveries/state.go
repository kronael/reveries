package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/events"
	galleryexport "github.com/kronael/reveries/go/internal/export"
	"github.com/kronael/reveries/go/internal/query"
)

type galleryGeneration struct {
	header        *common.JSObject
	baseEntries   []*query.Entry
	placedEntries []*query.Entry
	groups        []*faceGroup
	peopleMerges  *personIndex
	journeys      []events.Event
	names         []string
	entries       []*query.Entry
	metadata      map[*query.Entry]*entryMetadata
	events        []events.Event
	comments      map[string][]events.Comment
	eventsVersion fileVersion
	byID          map[string]*query.Entry
	bySource      map[string]*query.Entry
	answers       answerCache
}

func (gallery *Gallery) reload() error {
	gallery.refreshMutex.Lock()
	defer gallery.refreshMutex.Unlock()
	if err := gallery.reloadDatabaseLocked(); err != nil {
		return err
	}
	gallery.streams.publish(databaseReloadMessage)
	return nil
}

func (gallery *Gallery) reloadDatabaseLocked() error {
	header, baseEntries, err := readDatabase(gallery.DatabaseFile)
	if err != nil {
		gallery.setDatabaseError(err)
		return err
	}
	placedEntries, err := query.ProjectEvents(baseEntries,
		placeEvents(gallery.config.Places, baseEntries))
	if err != nil {
		gallery.setDatabaseError(err)
		return err
	}
	groups := groupFaces(baseEntries)
	journeys := journeyEvents(baseEntries, homePoint(gallery.config.Places))
	version := versionOf(gallery.EventsFile)
	source, err := readEvents(gallery.EventsFile)
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	entries, err := query.ProjectEvents(placedEntries, slices.Concat(journeys, source))
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	names := personNames(groups, entries)
	if derived := personEvents(groups, names, entries, source); len(derived) > 0 {
		entries, err = query.ProjectEvents(placedEntries,
			slices.Concat(journeys, derived, source))
		if err != nil {
			gallery.setEventsError(err)
			return err
		}
	}
	generation := newGeneration(header, baseEntries, entries, source,
		groups, names)
	generation.eventsVersion = version
	generation.placedEntries = placedEntries
	generation.journeys = journeys
	gallery.stateMutex.Lock()
	gallery.generation = generation
	gallery.databaseError = nil
	gallery.eventsError = nil
	gallery.stateMutex.Unlock()
	return nil
}

func (gallery *Gallery) reloadEventsLocked() error {
	version := versionOf(gallery.EventsFile)
	source, err := readEvents(gallery.EventsFile)
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	gallery.stateMutex.RLock()
	generation := gallery.generation
	gallery.stateMutex.RUnlock()
	if generation == nil {
		err := errors.New("database generation is not loaded")
		gallery.setDatabaseError(err)
		return err
	}
	entries, err := query.ProjectEvents(generation.placedEntries,
		slices.Concat(generation.journeys, source))
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	names := personNames(generation.groups, entries)
	if derived := personEvents(generation.groups, names, entries, source); len(derived) > 0 {
		entries, err = query.ProjectEvents(generation.placedEntries,
			slices.Concat(generation.journeys, derived, source))
		if err != nil {
			gallery.setEventsError(err)
			return err
		}
	}
	updated := newGeneration(generation.header, generation.baseEntries,
		entries, source, generation.groups, names)
	updated.eventsVersion = version
	updated.placedEntries = generation.placedEntries
	updated.journeys = generation.journeys
	gallery.stateMutex.Lock()
	gallery.generation = updated
	gallery.eventsError = nil
	gallery.stateMutex.Unlock()
	return nil
}

func (gallery *Gallery) acceptEvent(event events.Event) (bool, error) {
	accepted, err := gallery.appendEvent(event)
	if accepted && err == nil {
		gallery.writeSidecars(event.TargetIDs)
	}
	return accepted, err
}

func (gallery *Gallery) appendEvent(event events.Event) (bool, error) {
	message, err := json.Marshal(event)
	if err != nil {
		return false, err
	}
	gallery.refreshMutex.Lock()
	defer gallery.refreshMutex.Unlock()
	eventCount := 0
	if generation := gallery.snapshot(); generation != nil {
		eventCount = len(generation.events)
	}
	accepted, err := events.AcceptOne(gallery.EventsFile, event)
	if err != nil {
		return false, err
	}
	if err := gallery.reloadEventsLocked(); err != nil {
		return accepted, err
	}
	if accepted {
		gallery.streams.publish(message)
		eventCount++
	}
	if len(gallery.snapshot().events) > eventCount {
		gallery.streams.publish(databaseReloadMessage)
	}
	return accepted, nil
}

func (gallery *Gallery) writeSidecars(targets []string) {
	indexFiles := gallery.config.indexFiles()
	if len(indexFiles) == 0 {
		return
	}
	gallery.sidecarMutex.Lock()
	defer gallery.sidecarMutex.Unlock()
	generation := gallery.snapshot()
	wanted := map[string]bool{}
	for _, id := range targets {
		wanted[id] = true
	}
	for _, entry := range generation.baseEntries {
		if !wanted[entryID(entry)] {
			continue
		}
		if err := galleryexport.WriteEntry(indexFiles, entry.Raw, generation.events, ""); err != nil {
			gallery.errorf("write sidecar of %s: %v", entryID(entry), err)
		}
	}
}

func isEmptyFile(filename string) bool {
	info, err := os.Stat(filename)
	return err == nil && info.Size() == 0
}

func readEvents(filename string) ([]events.Event, error) {
	if isEmptyFile(filename) {
		return nil, nil
	}
	database, err := events.Read(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read events %s: %w", filename, err)
	}
	return database.Data, nil
}

func (gallery *Gallery) snapshot() *galleryGeneration {
	gallery.stateMutex.RLock()
	defer gallery.stateMutex.RUnlock()
	return gallery.generation
}

func (gallery *Gallery) isProjectedFrom(version fileVersion) bool {
	generation := gallery.snapshot()
	return generation != nil && generation.eventsVersion == version
}

func (gallery *Gallery) loadedEntries() []*query.Entry {
	if generation := gallery.snapshot(); generation != nil {
		return generation.entries
	}
	return nil
}

func (gallery *Gallery) entryCount() int {
	return len(gallery.loadedEntries())
}

func (gallery *Gallery) readinessError() error {
	gallery.stateMutex.RLock()
	defer gallery.stateMutex.RUnlock()
	if gallery.generation == nil {
		return errors.New("database is not loaded")
	}
	return errors.Join(gallery.databaseError, gallery.eventsError)
}

func (gallery *Gallery) setDatabaseError(err error) {
	gallery.stateMutex.Lock()
	gallery.databaseError = err
	gallery.stateMutex.Unlock()
}

func (gallery *Gallery) setEventsError(err error) {
	gallery.stateMutex.Lock()
	gallery.eventsError = err
	gallery.stateMutex.Unlock()
}

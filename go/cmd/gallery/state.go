package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/events"
	"github.com/reveries-gallery/reveries/go/internal/query"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

type galleryGeneration struct {
	header      *common.JSObject
	baseEntries []*query.Entry
	entries     []*query.Entry
	collections []events.Collection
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
	source, err := readEvents(gallery.EventsFile)
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	entries, err := server.ProjectEvents(baseEntries, source)
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	collections, err := events.ProjectCollections(source)
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	gallery.stateMutex.Lock()
	gallery.generation = &galleryGeneration{
		header: header, baseEntries: baseEntries, entries: entries,
		collections: collections,
	}
	gallery.databaseError = nil
	gallery.eventsError = nil
	gallery.stateMutex.Unlock()
	return nil
}

func (gallery *Gallery) reloadEventsLocked() error {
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
	entries, err := server.ProjectEvents(generation.baseEntries, source)
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	collections, err := events.ProjectCollections(source)
	if err != nil {
		gallery.setEventsError(err)
		return err
	}
	gallery.stateMutex.Lock()
	gallery.generation = &galleryGeneration{
		header: generation.header, baseEntries: generation.baseEntries,
		entries: entries, collections: collections,
	}
	gallery.eventsError = nil
	gallery.stateMutex.Unlock()
	return nil
}

func (gallery *Gallery) acceptEvent(event events.Event) (bool, error) {
	message, err := json.Marshal(event)
	if err != nil {
		return false, err
	}
	gallery.refreshMutex.Lock()
	defer gallery.refreshMutex.Unlock()
	accepted, err := events.AcceptOne(gallery.EventsFile, event)
	if err != nil {
		return false, err
	}
	if err := gallery.reloadEventsLocked(); err != nil {
		return accepted, err
	}
	if accepted {
		gallery.streams.publish(message)
	}
	return accepted, nil
}

func readEvents(filename string) ([]events.Event, error) {
	database, err := events.Read(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read events %s: %w", filename, err)
	}
	return database.Data, nil
}

func (gallery *Gallery) snapshot() (*common.JSObject, []*query.Entry) {
	gallery.stateMutex.RLock()
	defer gallery.stateMutex.RUnlock()
	if gallery.generation == nil {
		return nil, nil
	}
	return gallery.generation.header, gallery.generation.entries
}

func (gallery *Gallery) loadedEntries() []*query.Entry {
	_, entries := gallery.snapshot()
	return entries
}

func (gallery *Gallery) entryCount() int {
	_, entries := gallery.snapshot()
	return len(entries)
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

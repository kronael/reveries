package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/events"
	galleryexport "github.com/kronael/reveries/go/internal/export"
	"github.com/kronael/reveries/go/internal/query"
)

type galleryGeneration struct {
	// number tells an open tab whether its lists are of this generation. It
	// starts from the clock, so a restart does not repeat one.
	number        int64
	header        *common.JSObject
	baseEntries   []*query.Entry
	placedEntries []*query.Entry
	groups        []*faceGroup
	allGroups     []*faceGroup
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
	stories       storyLists
	trash         *galleryGeneration
}

func (gallery *Gallery) reload() error {
	gallery.refreshMutex.Lock()
	defer gallery.refreshMutex.Unlock()
	if err := gallery.reloadDatabaseLocked(); err != nil {
		return err
	}
	gallery.publishGeneration()
	return nil
}

func (gallery *Gallery) reloadDatabaseLocked() error {
	header, entries, sums, err := rereadDatabase(gallery.DatabaseFile, gallery.storedEntries)
	if err != nil {
		gallery.setDatabaseError(err)
		return err
	}
	base, trash, err := splitTrash(entries, gallery.config.hiddenTrash())
	if err != nil {
		gallery.setDatabaseError(err)
		return err
	}
	placed, err := query.ProjectEvents(base, placeEvents(gallery.config.Places, base))
	if err != nil {
		gallery.setDatabaseError(err)
		return err
	}
	if err := gallery.projectFileLocked(header, base, placed, trash, gallery.faces.group(base),
		journeyEvents(base, homePoint(gallery.config.Places))); err != nil {
		// The groups hold photos that the served generation does not have.
		gallery.faces = faceMemory{}
		return err
	}
	gallery.storedEntries = sums
	gallery.setDatabaseError(nil)
	return nil
}

func (gallery *Gallery) reloadEventsLocked() error {
	generation := gallery.snapshot()
	if generation == nil {
		err := errors.New("database generation is not loaded")
		gallery.setDatabaseError(err)
		return err
	}
	return gallery.projectFileLocked(generation.header, generation.baseEntries, generation.placedEntries,
		generation.trash.baseEntries, generation.allGroups, generation.journeys)
}

// groupWaitingFaces groups one batch and says whether faces still wait.
func (gallery *Gallery) groupWaitingFaces() (bool, error) {
	gallery.refreshMutex.Lock()
	defer gallery.refreshMutex.Unlock()
	generation := gallery.snapshot()
	if len(gallery.faces.waiting) == 0 || generation == nil {
		return false, nil
	}
	// The events are the ones in memory: the data watch loads what others write.
	if err := gallery.projectLocked(generation.header, generation.baseEntries,
		generation.placedEntries, generation.trash.baseEntries,
		gallery.faces.groupWaiting(), generation.journeys,
		generation.events, generation.eventsVersion); err != nil {
		return true, err
	}
	if len(gallery.faces.waiting) == 0 {
		gallery.publishGeneration()
	}
	return len(gallery.faces.waiting) > 0, nil
}

// projectFileLocked projects what events.db holds now.
func (gallery *Gallery) projectFileLocked(header *common.JSObject, base, placed, trash []*query.Entry,
	groups []*faceGroup, journeys []events.Event,
) (err error) {
	defer func() { gallery.setEventsError(err) }()
	version := versionOf(gallery.EventsFile)
	source, err := readEvents(gallery.EventsFile)
	if err != nil {
		return err
	}
	return gallery.projectLocked(header, base, placed, trash, groups, journeys, source, version)
}

func (gallery *Gallery) projectLocked(header *common.JSObject, base, placed, trash []*query.Entry,
	groups []*faceGroup, journeys, source []events.Event, version fileVersion,
) error {
	entries, err := query.ProjectEvents(placed, slices.Concat(journeys, source))
	if err != nil {
		return err
	}
	cards, names := cardGroups(groups, personNames(groups, entries))
	if derived := personEvents(cards, names, entries, source); len(derived) > 0 {
		entries, err = query.ProjectEvents(placed, slices.Concat(journeys, derived, source))
		if err != nil {
			return err
		}
	}
	trashed, err := query.ProjectEvents(trash, source)
	if err != nil {
		return err
	}
	generation := newGeneration(header, base, entries, source, cards, names)
	generation.allGroups = groups
	generation.eventsVersion = version
	generation.placedEntries = placed
	generation.journeys = journeys
	generation.trash = newGeneration(header, trash, trashed, source, nil, nil)
	generation.number = time.Now().UnixMilli()
	if previous := gallery.snapshot(); previous != nil {
		generation.number = max(generation.number, previous.number+1)
	}
	gallery.stateMutex.Lock()
	gallery.generation = generation
	gallery.stateMutex.Unlock()
	return nil
}

func (gallery *Gallery) acceptEvent(event events.Event) (bool, error) {
	accepted, err := gallery.appendEvent(event)
	if accepted && err == nil {
		gallery.writeSidecarsLater(event.TargetIDs)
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
		gallery.publishGeneration()
	}
	return accepted, nil
}

// writeSidecarsLater returns at once and writes the sidecars of targets after
// those asked for before. Each write takes the tags of its own time, so none
// puts an older state over a newer one.
func (gallery *Gallery) writeSidecarsLater(targets []string) {
	gallery.stateMutex.Lock()
	defer gallery.stateMutex.Unlock()
	before, done := gallery.sidecars, make(chan struct{})
	gallery.sidecars = done
	go func() {
		defer close(done)
		if before != nil {
			<-before
		}
		gallery.writeSidecars(targets)
	}()
}

// waitSidecars returns when the sidecar writes asked for so far have ended.
func (gallery *Gallery) waitSidecars() {
	gallery.stateMutex.RLock()
	done := gallery.sidecars
	gallery.stateMutex.RUnlock()
	if done != nil {
		<-done
	}
}

func (gallery *Gallery) writeSidecars(targets []string) {
	if len(gallery.config.Sources) == 0 {
		return
	}
	gallery.sourceMutex.Lock()
	defer gallery.sourceMutex.Unlock()
	// An index names the old folder until the first import after a move.
	roots := map[string]string{}
	for index := range gallery.config.Sources {
		source := &gallery.config.Sources[index]
		roots[source.name()] = source.Dir
	}
	generation := gallery.snapshot()
	wanted := map[string]bool{}
	for _, id := range targets {
		wanted[id] = true
	}
	for _, entry := range generation.baseEntries {
		if !wanted[entryID(entry)] {
			continue
		}
		if err := galleryexport.WriteEntry(roots, entry.Raw(), generation.events, ""); err != nil {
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

package events

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

func Merge(filename string, source []Event) ([]Event, error) {
	return MergeAt(filename, source, time.Now())
}

func MergeAt(filename string, source []Event, now time.Time) ([]Event, error) {
	if len(source) == 0 {
		return nil, nil
	}
	var unique []Event
	sortUnique := false
	err := withEventLock(filename, func() error {
		if isMissingOrEmpty(filename) {
			unique = source
			data, err := encodeEvents(source)
			if err != nil {
				return fmt.Errorf("%s: encode events: %w", filename, err)
			}
			return appendUnlocked(filename, data, now)
		}
		database, err := readUnlocked(filename)
		if err != nil {
			return err
		}

		ids := make(map[string]struct{}, len(database.Data))
		for _, event := range database.Data {
			if event.isNull() {
				return errNullEventID
			}
			ids[event.idValue().propertyKey()] = struct{}{}
		}
		unique = make([]Event, 0, len(source))
		sortUnique = true
		for _, event := range source {
			if event.isNull() {
				return errNullEventID
			}
			if _, exists := ids[event.idValue().propertyKey()]; !exists {
				unique = append(unique, event)
			}
		}
		if len(unique) == 0 {
			return nil
		}

		merged := append(append(make([]Event, 0, len(database.Data)+len(unique)),
			database.Data...), unique...)
		sortEvents(merged)
		return writeAtUnlocked(filename, merged, now)
	})
	if err != nil {
		return nil, err
	}
	if unique == nil {
		return nil, nil
	}
	if sortUnique {
		sortEvents(unique)
	}
	return unique, nil
}

//lint:ignore ST1005 This error is part of the versioned Node compatibility contract.
var errNullEventID = errors.New("Cannot read properties of null (reading 'id')")

func sortEvents(source []Event) {
	sort.SliceStable(source, func(left, right int) bool {
		return compareDate(source[left], source[right]) < 0
	})
}

func compareDate(left, right Event) int {
	leftDate := left.dateValue()
	rightDate := right.dateValue()
	if leftDate.truthy() && rightDate.truthy() {
		if leftDate.less(rightDate) {
			return -1
		}
		return 1
	}
	if leftDate.truthy() {
		return 1
	}
	return -1
}

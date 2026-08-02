package events

import (
	"errors"
	"os"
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
	if _, err := os.Stat(filename); err != nil {
		if err := WriteAt(filename, source, now); err != nil {
			return nil, err
		}
		return source, nil
	}

	database, err := Read(filename)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]struct{}, len(database.Data))
	for _, event := range database.Data {
		if event.isNull() {
			return nil, errNullEventID
		}
		ids[event.idValue().propertyKey()] = struct{}{}
	}
	unique := make([]Event, 0, len(source))
	for _, event := range source {
		if event.isNull() {
			return nil, errNullEventID
		}
		if _, exists := ids[event.idValue().propertyKey()]; !exists {
			unique = append(unique, event)
		}
	}
	if len(unique) == 0 {
		return unique, nil
	}

	merged := append(append(make([]Event, 0, len(database.Data)+len(unique)),
		database.Data...), unique...)
	sortEvents(merged)
	if err := WriteAt(filename, merged, now); err != nil {
		return nil, err
	}
	sortEvents(unique)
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

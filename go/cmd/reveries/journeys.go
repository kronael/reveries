package main

import (
	"time"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/journeys"
	"github.com/kronael/reveries/go/internal/query"
)

func journeyEvents(entries []*query.Entry, home *journeys.Point) []events.Event {
	photos := make([]journeys.Photo, len(entries))
	for index, entry := range entries {
		photos[index] = journeyPhoto(entry)
	}
	var derived []events.Event
	for _, journey := range journeys.Derive(photos, home) {
		derived = append(derived, events.Event{
			Type: "userAction", ID: "journey/" + journey.IDs[0],
			TargetIDs: journey.IDs,
			Actions:   []events.Action{{Action: "addTag", Value: journey.Tag}},
		})
	}
	return derived
}

func journeyPhoto(entry *query.Entry) journeys.Photo {
	// An unparsable date leaves the zero time, which Derive skips.
	date, _ := time.Parse(time.RFC3339Nano, stringValue(entry.Fields["date"], ""))
	latitude, hasLatitude := entry.Fields["latitude"].(float64)
	longitude, hasLongitude := entry.Fields["longitude"].(float64)
	return journeys.Photo{
		ID: entryID(entry), Date: date,
		Located: hasLatitude && hasLongitude, Latitude: latitude, Longitude: longitude,
		City:    stringValue(entry.Fields["city"], ""),
		State:   stringValue(entry.Fields["state"], ""),
		Country: stringValue(entry.Fields["country"], ""),
	}
}

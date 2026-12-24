package main

import (
	"cmp"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/journeys"
	"github.com/kronael/reveries/go/internal/query"
)

const placeRadiusMetres = 500

type placeConfig struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Radius    float64 `json:"radius"`
}

func placeEvents(places []placeConfig, entries []*query.Entry) []events.Event {
	derived := make([]events.Event, len(places))
	for index, place := range places {
		radius := cmp.Or(place.Radius, placeRadiusMetres)
		var targets []string
		for _, entry := range entries {
			latitude, hasLatitude := entry.Fields["latitude"].(float64)
			longitude, hasLongitude := entry.Fields["longitude"].(float64)
			if !hasLatitude || !hasLongitude {
				continue
			}
			metres := 1000 * journeys.Kilometres(
				place.Latitude, place.Longitude, latitude, longitude)
			if metres <= radius {
				targets = append(targets, entryID(entry))
			}
		}
		derived[index] = events.Event{
			Type: "userAction", ID: "place/" + place.Name,
			TargetIDs: targets,
			Actions:   []events.Action{{Action: "addTag", Value: place.Name}},
		}
	}
	return derived
}

func homePoint(places []placeConfig) *journeys.Point {
	for _, place := range places {
		if place.Name == "Home" {
			return &journeys.Point{Latitude: place.Latitude, Longitude: place.Longitude}
		}
	}
	return nil
}

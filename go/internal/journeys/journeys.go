// Package journeys finds trips in a photo library from dates and coordinates.
// It reads plain photo facts and returns plain journeys; it reads no files and
// serves no HTTP.
package journeys

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
)

// Photo is what derivation reads from one entry. A zero Date means undated.
type Photo struct {
	ID                   string
	Date                 time.Time
	Located              bool
	Latitude, Longitude  float64
	City, State, Country string
}

// Journey is one trip: its tag and its members in date order.
type Journey struct {
	Tag string
	IDs []string
}

// Point is a position in degrees.
type Point struct{ Latitude, Longitude float64 }

const (
	cellDegrees    = 0.05
	awayKilometres = 30.0
	maxGap         = 72 * time.Hour
	minAway        = 3
)

// Derive takes the home point, or infers it from the photos when home is nil.
func Derive(photos []Photo, home *Point) []Journey {
	var dated []Photo
	for _, photo := range photos {
		if !photo.Date.IsZero() {
			dated = append(dated, photo)
		}
	}
	slices.SortFunc(dated, func(left, right Photo) int {
		return cmp.Or(left.Date.Compare(right.Date), strings.Compare(left.ID, right.ID))
	})
	if home == nil {
		latitude, longitude, found := inferHome(dated)
		if !found {
			return nil
		}
		home = &Point{latitude, longitude}
	}
	var result []Journey
	first, last, away := 0, 0, 0
	for index, photo := range dated {
		if !photo.Located {
			continue
		}
		isHome := Kilometres(home.Latitude, home.Longitude, photo.Latitude, photo.Longitude) <= awayKilometres
		if away > 0 && (isHome || photo.Date.Sub(dated[last].Date) > maxGap) {
			if away >= minAway {
				result = append(result, journeyOf(dated[first:last+1]))
			}
			away = 0
		}
		if isHome {
			continue
		}
		if away == 0 {
			first = index
		}
		last, away = index, away+1
	}
	if away >= minAway {
		result = append(result, journeyOf(dated[first:last+1]))
	}
	return result
}

type cell struct{ latitude, longitude int }

func inferHome(photos []Photo) (latitude, longitude float64, found bool) {
	days := map[cell]map[string]bool{}
	for _, photo := range photos {
		if !photo.Located {
			continue
		}
		key := cell{int(math.Floor(photo.Latitude / cellDegrees)), int(math.Floor(photo.Longitude / cellDegrees))}
		if days[key] == nil {
			days[key] = map[string]bool{}
		}
		days[key][photo.Date.Format(time.DateOnly)] = true
	}
	var best cell
	most := 0
	for key, seen := range days {
		order := cmp.Or(cmp.Compare(key.latitude, best.latitude), cmp.Compare(key.longitude, best.longitude))
		if len(seen) > most || len(seen) == most && order < 0 {
			best, most = key, len(seen)
		}
	}
	if most == 0 {
		return 0, 0, false
	}
	return (float64(best.latitude) + 0.5) * cellDegrees, (float64(best.longitude) + 0.5) * cellDegrees, true
}

func journeyOf(members []Photo) Journey {
	ids := make([]string, len(members))
	for index, member := range members {
		ids[index] = member.ID
	}
	return Journey{Tag: "journey/trip/" + title(members), IDs: ids}
}

func title(members []Photo) string {
	span := months(members[0].Date, members[len(members)-1].Date)
	place := cmp.Or(
		shared(members, func(photo Photo) string { return photo.City }),
		shared(members, func(photo Photo) string { return photo.State }),
		shared(members, func(photo Photo) string { return photo.Country }),
	)
	if place == "" {
		return span
	}
	return place + " " + span
}

func shared(members []Photo, field func(Photo) string) string {
	counts := map[string]int{}
	located := 0
	for _, member := range members {
		if !member.Located {
			continue
		}
		located++
		if name := field(member); name != "" {
			counts[name]++
		}
	}
	best, most := "", 0
	for name, count := range counts {
		if count > most || count == most && name < best {
			best, most = name, count
		}
	}
	if most*2 < located {
		return ""
	}
	return best
}

func months(first, last time.Time) string {
	switch {
	case first.Year() == last.Year() && first.Month() == last.Month():
		return first.Format("January 2006")
	case first.Year() == last.Year():
		return first.Format("January") + " to " + last.Format("January 2006")
	}
	return first.Format("January 2006") + " to " + last.Format("January 2006")
}

// Kilometres is the great-circle distance between two positions in degrees.
func Kilometres(latitude1, longitude1, latitude2, longitude2 float64) float64 {
	const radius = 6371
	lat1, lat2 := latitude1*math.Pi/180, latitude2*math.Pi/180
	dlat := lat2 - lat1
	dlon := (longitude2 - longitude1) * math.Pi / 180
	haversine := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1)*math.Cos(lat2)*math.Sin(dlon/2)*math.Sin(dlon/2)
	return 2 * radius * math.Asin(math.Sqrt(haversine))
}

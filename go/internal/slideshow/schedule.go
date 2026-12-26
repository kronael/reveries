package slideshow

import (
	"math"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/journeys"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/stories"
)

type photo struct {
	id        string
	time      time.Time
	hasTime   bool
	journeys  []string
	latitude  float64
	longitude float64
	hasGPS    bool
	city      string
	country   string
	embedding *query.Embedding
}

func photoOf(entry *query.Entry) photo {
	result := photo{embedding: entry.Embedding()}
	result.id, _ = entry.Fields["id"].(string)
	date, _ := entry.Fields["date"].(string)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05"} {
		if parsed, err := time.Parse(layout, date); err == nil {
			result.time, result.hasTime = parsed.UTC(), true
			break
		}
	}
	tags, _ := entry.Fields["tags"].([]any)
	for _, tag := range tags {
		name, _ := tag.(string)
		if _, trip := stories.TripName(name); trip {
			result.journeys = append(result.journeys, query.ToLower(name))
		}
	}
	result.latitude, _ = entry.Fields["latitude"].(float64)
	result.longitude, _ = entry.Fields["longitude"].(float64)
	result.hasGPS = result.latitude != 0 || result.longitude != 0
	result.city, _ = entry.Fields["city"].(string)
	result.country, _ = entry.Fields["country"].(string)
	return result
}

func isSamePlace(left, right photo) bool {
	if left.hasGPS && right.hasGPS {
		return journeys.Kilometres(left.latitude, left.longitude, right.latitude, right.longitude) <= 2
	}
	return left.city != "" && left.country != "" &&
		strings.EqualFold(left.city, right.city) && strings.EqualFold(left.country, right.country)
}

func isSharingJourney(left, right photo) bool {
	for _, journey := range left.journeys {
		for _, other := range right.journeys {
			if journey == other {
				return true
			}
		}
	}
	return false
}

func similarity(left, right photo) (float64, bool) {
	a, b := left.embedding, right.embedding
	if a == nil || b == nil || a.Model != b.Model || a.Version != b.Version || a.Revision != b.Revision ||
		len(a.Vector.Data) != len(b.Vector.Data) || a.Vector.Norm == 0 || b.Vector.Norm == 0 {
		return 0, false
	}
	return query.CosineSimilarity(a.Vector, b.Vector), true
}

func classify(previous, next photo) change {
	if !previous.hasTime || !next.hasTime {
		return changeNormal
	}
	gap := next.time.Sub(previous.time).Abs()
	days := math.Abs(next.time.Truncate(24*time.Hour).Sub(previous.time.Truncate(24*time.Hour)).Hours() / 24)
	related := days == 0 && gap <= 2*time.Hour ||
		isSharingJourney(previous, next) && gap <= 36*time.Hour ||
		days == 1 && gap <= 18*time.Hour && isSamePlace(previous, next)
	if !related {
		return changeNormal
	}
	score, hasScore := similarity(previous, next)
	if hasScore && score >= 0.9 {
		return changeSimilar
	}
	if days > 0 || previous.hasGPS && next.hasGPS && journeys.Kilometres(previous.latitude, previous.longitude, next.latitude, next.longitude) >= 10 || hasScore && score <= 0.55 {
		return changeStrong
	}
	return changeNormal
}

// Between returns the plan that brings next on screen after previous. Content
// facts count only when related is true: the pair is consecutive in date order
// and is not the loop edge from the last photo to the first.
func Between(previous, next *query.Entry, related bool) Plan {
	from, to := photoOf(previous), photoOf(next)
	kind := changeNormal
	if related {
		kind = classify(from, to)
	}
	return choose(from.id, to.id, kind)
}

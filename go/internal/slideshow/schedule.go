package slideshow

import (
	"math"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/query"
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
		parts := strings.SplitN(query.ToLower(name), "/", 3)
		if len(parts) == 3 && parts[0] == "journey" && strings.TrimSpace(parts[1]) != "" && strings.TrimSpace(parts[2]) != "" {
			result.journeys = append(result.journeys, strings.Join(parts, "/"))
		}
	}
	result.latitude, _ = entry.Fields["latitude"].(float64)
	result.longitude, _ = entry.Fields["longitude"].(float64)
	result.hasGPS = result.latitude != 0 || result.longitude != 0
	result.city, _ = entry.Fields["city"].(string)
	result.country, _ = entry.Fields["country"].(string)
	return result
}

func kilometres(left, right photo) float64 {
	const radius = 6371
	lat1, lat2 := left.latitude*math.Pi/180, right.latitude*math.Pi/180
	dlat := lat2 - lat1
	dlon := (right.longitude - left.longitude) * math.Pi / 180
	haversine := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1)*math.Cos(lat2)*math.Sin(dlon/2)*math.Sin(dlon/2)
	return 2 * radius * math.Asin(math.Sqrt(haversine))
}

func isSamePlace(left, right photo) bool {
	if left.hasGPS && right.hasGPS {
		return kilometres(left, right) <= 2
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
	if days > 0 || previous.hasGPS && next.hasGPS && kilometres(previous, next) >= 10 || hasScore && score <= 0.55 {
		return changeStrong
	}
	return changeNormal
}

// Schedule returns, for each entry, the plan that brings it on screen from the
// entry before it; the first entry's plan starts from the last one. Content
// facts count only when dateOrdered is true. Fewer than two entries get no plans.
func Schedule(entries []*query.Entry, dateOrdered bool) []Plan {
	if len(entries) < 2 {
		return nil
	}
	plans := make([]Plan, len(entries))
	first := photoOf(entries[0])
	previous := first
	for index := 1; index < len(entries); index++ {
		next := photoOf(entries[index])
		kind := changeNormal
		if dateOrdered {
			kind = classify(previous, next)
		}
		plans[index] = choose(previous.id, next.id, kind)
		previous = next
	}
	plans[0] = choose(previous.id, first.id, changeNormal)
	return plans
}

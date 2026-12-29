// Package stories divides photos into episodes and stories and picks the
// photos that show an episode.
package stories

import (
	"maps"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kronael/reveries/go/internal/query"
)

const (
	episodeGap    = 4 * time.Hour
	pictureGap    = 2 * time.Minute
	pictureSlices = 4
	folderPrefix  = "folder/"
	eventSpan     = 31 * 24 * time.Hour
)

// Story is a trip, a folder or a month. Key is the trip tag, folder/ and the
// path, or the month as 2006-01. Pictures show the story in a
// row; Build leaves them empty, see Pictures.
type Story struct {
	Key      string
	Episodes [][]*query.Entry
	Pictures []*query.Entry
}

// Build takes photos in the gallery's ascending date order. Stories are ordered
// by their first photo; those without a dated photo follow, ordered by path.
func Build(photos []*query.Entry, isShown func(tag string) bool) []Story {
	episodes := [][]*query.Entry{}
	folders := map[string][]*query.Entry{}
	var previous time.Time
	for _, photo := range photos {
		taken, dated := TakenAt(photo)
		if !dated {
			folder := folderOf(photo)
			folders[folder] = append(folders[folder], photo)
			continue
		}
		if len(episodes) == 0 || taken.Sub(previous) > episodeGap {
			episodes = append(episodes, nil)
		}
		episodes[len(episodes)-1] = append(episodes[len(episodes)-1], photo)
		previous = taken
	}

	stories := []Story{}
	positions := map[string]int{}
	add := func(key string, episode []*query.Entry) {
		position, found := positions[key]
		if !found {
			position = len(stories)
			positions[key] = position
			stories = append(stories, Story{Key: key})
		}
		stories[position].Episodes = append(stories[position].Episodes, episode)
	}
	isEvent := eventFolders(episodes)
	for _, episode := range episodes {
		add(keyOf(episode, isEvent, isShown), episode)
	}
	for _, folder := range slices.Sorted(maps.Keys(folders)) {
		add(folderPrefix+folder, folders[folder])
	}
	return stories
}

// eventFolders finds the folders of one event: the name has a letter and the
// photos lie within a month.
func eventFolders(episodes [][]*query.Entry) map[string]bool {
	first := map[string]time.Time{}
	isEvent := map[string]bool{}
	for _, episode := range episodes {
		for _, photo := range episode {
			folder := folderOf(photo)
			taken, _ := TakenAt(photo)
			if _, found := first[folder]; !found {
				first[folder] = taken
				isEvent[folder] = strings.ContainsFunc(path.Base(folder), unicode.IsLetter)
			} else if taken.Sub(first[folder]) > eventSpan {
				isEvent[folder] = false
			}
		}
	}
	return isEvent
}

// Pictures picks up to four photos of an episode that has at least one, in the
// order of the episode. score says how good a photo looks, 0 when unknown.
func Pictures(episode []*query.Entry, score func(*query.Entry) float64) []*query.Entry {
	shown := slices.DeleteFunc(slices.Clone(episode), lacksPreview)
	if len(shown) == 0 {
		shown = episode
	}

	first, _ := TakenAt(shown[0])
	last, _ := TakenAt(shown[len(shown)-1])
	span := last.Sub(first)
	var parts [pictureSlices][]*query.Entry
	for _, photo := range shown {
		taken, _ := TakenAt(photo)
		part := 0
		if span > 0 {
			part = int(max(0, min(pictureSlices-1, pictureSlices*taken.Sub(first)/span)))
		}
		parts[part] = append(parts[part], photo)
	}

	pictures := []*query.Entry{}
	var previous time.Time
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		picture := pictureOf(part, score)
		taken, _ := TakenAt(picture)
		if len(pictures) > 0 && taken.Sub(previous) < pictureGap {
			continue
		}
		pictures = append(pictures, picture)
		previous = taken
	}
	return pictures
}

// Title names the story of a key. A key that is no trip, folder or month is its
// own title.
func Title(key string) string {
	if key == folderPrefix {
		return "Without a date"
	}
	if trip, found := TripName(key); found {
		return trip
	}
	if folder, found := strings.CutPrefix(key, folderPrefix); found {
		return FolderName(folder)
	}
	month, err := time.Parse("2006-01", key)
	if err != nil {
		return key
	}
	return month.Format("January 2006")
}

// TripName is the trip that a tag journey/<kind>/<name> names, in any letter
// case.
func TripName(tag string) (string, bool) {
	parts := strings.SplitN(tag, "/", 3)
	if len(parts) != 3 || !strings.EqualFold(parts[0], "journey") || strings.TrimSpace(parts[1]) == "" {
		return "", false
	}
	name := strings.TrimSpace(parts[2])
	return name, name != ""
}

// TakenAt is the date of photo; false without one in the year 1000 or later.
func TakenAt(photo *query.Entry) (time.Time, bool) {
	date, _ := photo.Fields["date"].(string)
	taken, err := time.Parse(time.RFC3339, date)
	if err != nil || taken.Year() < 1000 {
		return time.Time{}, false
	}
	return taken, true
}

func keyOf(episode []*query.Entry, isEvent map[string]bool, isShown func(string) bool) string {
	trips := map[string]int{}
	folders := map[string]int{}
	for _, photo := range episode {
		for _, tag := range tagsOf(photo) {
			if _, isTrip := TripName(tag); !isTrip || !isShown(tag) {
				continue
			}
			trips[tag]++
			if 2*trips[tag] > len(episode) {
				return tag
			}
		}
	}
	for _, photo := range episode {
		folder := folderOf(photo)
		folders[folder]++
		if isEvent[folder] && 2*folders[folder] > len(episode) {
			return folderPrefix + folder
		}
	}
	first, _ := TakenAt(episode[0])
	return first.Format("2006-01")
}

func tagsOf(photo *query.Entry) []string {
	values, _ := photo.Fields["tags"].([]any)
	tags := make([]string, len(values))
	for index, value := range values {
		tags[index], _ = value.(string)
	}
	return tags
}

func folderOf(photo *query.Entry) string {
	files, _ := photo.Fields["files"].([]any)
	if len(files) == 0 {
		return ""
	}
	file, _ := files[0].(map[string]any)
	filename, _ := file["filename"].(string)
	return query.Dirname(filename)
}

// pictureOf picks a favourite, else the best score. Among equals the middle
// photo wins.
func pictureOf(photos []*query.Entry, score func(*query.Entry) float64) *query.Entry {
	for _, photo := range photos {
		isFavorite := func(tag string) bool { return strings.EqualFold(tag, "favorite") }
		if slices.ContainsFunc(tagsOf(photo), isFavorite) {
			return photo
		}
	}
	best := photos[len(photos)/2]
	for _, photo := range photos {
		if score(photo) > score(best) {
			best = photo
		}
	}
	return best
}

func lacksPreview(photo *query.Entry) bool {
	previews, _ := photo.Fields["previews"].([]any)
	return !slices.ContainsFunc(previews, func(preview any) bool {
		name, _ := preview.(string)
		return strings.Contains(name, "-image-preview-")
	})
}

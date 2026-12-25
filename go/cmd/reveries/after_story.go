package main

import (
	"net/http"
	"slices"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/stories"
)

type relatedStory struct {
	Reason string
	Story  stories.Story
}

func (gallery *Gallery) relatedStories(request *http.Request, generation *galleryGeneration,
	list []stories.Story, current int,
) ([]relatedStory, error) {
	related := []relatedStory{}
	offer := func(reason string, index int) {
		if index < 0 {
			return
		}
		story := list[index]
		offered := func(other relatedStory) bool { return other.Story.Key == story.Key }
		if _, err := storyQuery(story.Key, ""); err == nil && !slices.ContainsFunc(related, offered) {
			related = append(related, relatedStory{reason, story})
		}
	}
	offer("Next", nextStory(list, current))
	if !gallery.isBrowseDisabled(request, "people") {
		user, _ := gallery.requestUser(request)
		people := func(photo *query.Entry) []*suggestion {
			return slices.DeleteFunc(slices.Clone(generation.metadata[photo].tags), func(tag *suggestion) bool {
				return tag.browseKind != "person" || !user.canShowTag(tag.Name)
			})
		}
		if person := mostShown(list[current], people); person != nil {
			offer("With "+person.browseTitle, nearestWith(list, current, person, people))
		}
	}
	if !gallery.isBrowseDisabled(request, "places") {
		places := func(photo *query.Entry) []*suggestion {
			if place := generation.metadata[photo].place; place != nil {
				return []*suggestion{place}
			}
			return nil
		}
		if place := mostShown(list[current], places); place != nil {
			offer("In "+place.browseTitle, nearestWith(list, current, place, places))
		}
	}
	offer("Same week, another year", sameWeek(list, current))
	if !gallery.browseFlag("similar") {
		alike, err := gallery.lookingAlike(request, list, current)
		if err != nil {
			return nil, err
		}
		offer("Looks similar", alike)
	}
	return related, nil
}

func nextStory(list []stories.Story, current int) int {
	next := current + 1
	if next == len(list) || isFolderStory(list[next]) && !isFolderStory(list[current]) {
		return -1
	}
	return next
}

func mostShown(story stories.Story, rowsOf func(*query.Entry) []*suggestion) *suggestion {
	counts := map[string]int{}
	var most *suggestion
	for _, episode := range story.Episodes {
		for _, photo := range episode {
			for _, row := range rowsOf(photo) {
				counts[row.browseKey]++
				if most == nil || counts[row.browseKey] > counts[most.browseKey] ||
					counts[row.browseKey] == counts[most.browseKey] && row.browseKey < most.browseKey {
					most = row
				}
			}
		}
	}
	return most
}

func nearestWith(list []stories.Story, current int,
	wanted *suggestion, rowsOf func(*query.Entry) []*suggestion,
) int {
	isWanted := func(row *suggestion) bool { return row.browseKey == wanted.browseKey }
	carries := func(photo *query.Entry) bool { return slices.ContainsFunc(rowsOf(photo), isWanted) }
	has := func(story stories.Story) bool {
		return slices.ContainsFunc(story.Episodes, func(episode []*query.Entry) bool {
			return slices.ContainsFunc(episode, carries)
		})
	}
	for index := current - 1; index >= 0; index-- {
		if has(list[index]) {
			return index
		}
	}
	later := slices.IndexFunc(list[current+1:], has)
	if later < 0 {
		return -1
	}
	return current + 1 + later
}

func sameWeek(list []stories.Story, current int) int {
	if isFolderStory(list[current]) {
		return -1
	}
	years := map[int][]int{}
	for _, episode := range list[current].Episodes {
		year, week := startOf(episode).ISOWeek()
		years[week] = append(years[week], year)
	}
	found, latest := -1, time.Time{}
	for index, story := range list {
		if index == current || isFolderStory(story) {
			continue
		}
		for _, episode := range story.Episodes {
			taken := startOf(episode)
			year, week := taken.ISOWeek()
			isOtherYear := func(own int) bool { return own != year }
			if taken.After(latest) && slices.ContainsFunc(years[week], isOtherYear) {
				found, latest = index, taken
			}
		}
	}
	return found
}

func startOf(episode []*query.Entry) time.Time {
	date, _ := episode[0].Fields["date"].(string)
	taken, _ := time.Parse(time.RFC3339, date)
	return taken
}

func (gallery *Gallery) lookingAlike(request *http.Request,
	list []stories.Story, current int,
) (int, error) {
	seed := list[current].Pictures[0]
	storyOf := map[*query.Entry]int{}
	shown := []*query.Entry{seed}
	for index, story := range list {
		if index == current {
			continue
		}
		shown = append(shown, story.Pictures...)
		for _, photo := range story.Pictures {
			storyOf[photo] = index
		}
	}
	ranked, err := gallery.query(request, shown, "similar:"+entryID(seed)+" order by similar desc")
	if err != nil {
		return 0, err
	}
	for _, photo := range ranked {
		if index, found := storyOf[photo]; found {
			return index, nil
		}
	}
	return -1, nil
}

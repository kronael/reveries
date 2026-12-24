package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/query"
)

func browseSection(metadata *entryMetadata) string {
	year, _ := query.DateField(metadata.item.Date, "year")
	if year >= 1000 && year <= 9999 {
		return strconv.Itoa(int(year))
	}
	return "undated"
}

func browseSectionQuery(section string) string {
	if section == "all" {
		return ""
	}
	if section == "undated" {
		return "not (year in [1000:9999])"
	}
	return "year:" + section
}

func browseIsOnDay(metadata *entryMetadata, day string) bool {
	date := metadata.item.Date
	return len(date) >= 10 && metadata.browseYear < day[:4] && date[4:10] == day[4:]
}

func (gallery *Gallery) browseSections(browse browseRequest, generation *galleryGeneration,
	entries []*query.Entry, user userConfig, merges mergeView,
) ([]browseRow, int) {
	seenIDs := make(map[string]bool, len(entries))
	counts := map[string]int{}
	tagsEnabled := !gallery.browseFlag("tag")
	datesEnabled := !gallery.browseFlag("date")
	count, onThisDay := 0, 0
	for _, entry := range entries {
		metadata := generation.metadata[entry]
		id := metadata.item.ID
		if seenIDs[id] {
			continue
		}
		seenIDs[id] = true
		mergedPerson := len(merges.byEntry[id]) != 0
		if !browseEligible(metadata, browse.category, tagsEnabled, user, mergedPerson) {
			continue
		}
		section := metadata.browseYear
		if !datesEnabled {
			section = "all"
		}
		counts[section]++
		count++
		if browse.day != "" && browseIsOnDay(metadata, browse.day) {
			onThisDay++
		}
	}
	rows := make([]browseRow, 0, len(counts))
	for section, count := range counts {
		title := section
		switch section {
		case "undated":
			title = "Without a date"
		case "all":
			title = "All dates"
		}
		rows = append(rows, browseRow{
			Key: section, Title: title, Count: count,
			Query: browseQuery(browse.scope, browse.order, browseSectionQuery(section)),
		})
	}
	slices.SortFunc(rows, func(left, right browseRow) int {
		return strings.Compare(left.Key, right.Key)
	})
	if onThisDay > 0 {
		rows = slices.Insert(rows, 0, browseRow{
			Key: "day:" + browse.day, Title: "On this day", Count: onThisDay,
		})
	}
	return rows, count
}

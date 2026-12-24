package main

import (
	"strconv"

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

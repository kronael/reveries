package main

import (
	"strconv"
	"time"
)

const (
	// forEver is how a form asks for a link without an end.
	forEver     = "forever"
	maxLinkDays = 3650
)

// linkEnd is the end of a link that works for days, or for ever, and false for
// anything else. For ever is written as a date a hundred years on: the version
// before this one stops at a link without an end.
func linkEnd(days string, now time.Time) (time.Time, bool) {
	if days == forEver {
		return now.AddDate(100, 0, 0), true
	}
	count, err := strconv.Atoi(days)
	if err != nil || count < 1 || count > maxLinkDays {
		return time.Time{}, false
	}
	return now.AddDate(0, 0, count), true
}

// isForEver is true for an end that nobody will see.
func isForEver(end time.Time) bool { return end.After(time.Now().AddDate(50, 0, 0)) }

// shownEnd is an end as the admin pages write it.
func shownEnd(end time.Time) string {
	if isForEver(end) {
		return "For ever"
	}
	return end.UTC().Format(shownTimeLayout)
}

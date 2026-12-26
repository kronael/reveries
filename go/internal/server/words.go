package server

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/query"
)

// wordsKey is what the search route turns bare text into: it matches the names,
// tags, folders, places and dates of an entry as well as what its picture shows.
const wordsKey = "words"

var monthNames = [...][2]string{
	{"january", "leden"}, {"february", "unor"}, {"march", "brezen"}, {"april", "duben"},
	{"may", "kveten"}, {"june", "cerven"}, {"july", "cervenec"}, {"august", "srpen"},
	{"september", "zari"}, {"october", "rijen"}, {"november", "listopad"}, {"december", "prosinec"},
}

// needles is the words of a search as they stand among the spaced words of an
// entry: the start of a word, or all of it when shorter than three letters.
func needles(text string) []string {
	words := query.TextWords(text)
	slices.Sort(words)
	words = slices.Compact(words)
	for index, word := range words {
		words[index] = " " + word
		if len([]rune(word)) < 3 {
			words[index] += " "
		}
	}
	return words
}

// hasWords reports whether each needle is in the spaced words of an entry's
// text, or names the month of its date.
func hasWords(needles []string, have, date string) bool {
	if len(needles) == 0 {
		return false
	}
	month := 0
	if len(date) >= 7 {
		month, _ = strconv.Atoi(date[5:7])
	}
	for _, needle := range needles {
		if !strings.Contains(have, needle) && (month < 1 || month > 12 ||
			!slices.Contains(monthNames[month-1][:], strings.TrimSpace(needle))) {
			return false
		}
	}
	return true
}

func entryDate(entry *query.Entry) string {
	date, _ := entry.Fields["date"].(string)
	return date
}

func sortRelevance(state *semanticState) func([]*query.Entry) ([]*query.Entry, error) {
	return func(entries []*query.Entry) ([]*query.Entry, error) {
		best := func(entry *query.Entry) float64 {
			if similarity, scored := state.best[entry]; scored {
				return max(-1, similarity)
			}
			return -1
		}
		slices.SortStableFunc(entries, func(left, right *query.Entry) int {
			leftNamed, rightNamed := state.named[left], state.named[right]
			if leftNamed != rightNamed {
				if leftNamed {
					return -1
				}
				return 1
			}
			if !leftNamed {
				if order := cmp.Compare(best(right), best(left)); order != 0 {
					return order
				}
			}
			return strings.Compare(entryDate(left), entryDate(right))
		})
		return entries, nil
	}
}

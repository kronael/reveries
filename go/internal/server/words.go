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

// hasWords reports whether each word starts a word of the entry's text, or is
// the whole of it when shorter than three letters, or names its month.
func hasWords(words []string, text, date string) bool {
	if len(words) == 0 {
		return false
	}
	have := query.TextWords(text)
	month := 0
	if len(date) >= 7 {
		month, _ = strconv.Atoi(date[5:7])
	}
	for _, word := range words {
		isMonth := month >= 1 && month <= 12 && slices.Contains(monthNames[month-1][:], word)
		if !isMonth && !slices.ContainsFunc(have, func(one string) bool {
			return one == word || len([]rune(word)) >= 3 && strings.HasPrefix(one, word)
		}) {
			return false
		}
	}
	return true
}

func entryDate(entry *query.Entry) string {
	date, _ := entry.Fields["date"].(string)
	return date
}

// sortRelevance puts the entries whose text matched first, in date order as the
// gallery browses, and then the rest by the similarity of their pictures.
func sortRelevance(state *semanticState) func([]*query.Entry) ([]*query.Entry, error) {
	return func(entries []*query.Entry) ([]*query.Entry, error) {
		for _, entry := range entries {
			for _, matchesText := range state.matchesText {
				if state.named[entry] || len(state.matchesText) == 1 {
					break
				}
				named, err := matchesText(entry)
				if err != nil {
					return nil, err
				}
				state.named[entry] = named
			}
		}
		best := func(entry *query.Entry) float64 {
			similarity := float64(-1)
			if state.named[entry] {
				return similarity
			}
			for _, score := range state.scores {
				if value, scored := score.scores[entry]; scored {
					similarity = max(similarity, value)
				}
			}
			return similarity
		}
		rank := func(entry *query.Entry) int {
			if state.named[entry] {
				return 0
			}
			return 1
		}
		slices.SortStableFunc(entries, func(left, right *query.Entry) int {
			return cmp.Or(
				cmp.Compare(rank(left), rank(right)),
				cmp.Compare(best(right), best(left)),
				strings.Compare(entryDate(left), entryDate(right)),
			)
		})
		return entries, nil
	}
}

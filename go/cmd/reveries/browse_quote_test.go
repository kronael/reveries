package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestBrowseJoinsASearchWithQuotesAsItsTwoSearches(t *testing.T) {
	entries := []json.RawMessage{}
	for index, tags := range []string{`"summer trip","a"`, `"summer trip","b"`, `"summer trip","a\""`,
		`"Anna's","a"`, `"Anna's","b'"`, `"a","b"`, `"summer trip","Anna's","a'b"`, `"x y"`} {
		entries = append(entries, json.RawMessage(fmt.Sprintf(
			`{"id":"%040x","date":"%d-01-01T00:00:00.000Z","tags":[%s]}`, index+1, 2023+index%2, tags)))
	}
	gallery := stateTestGallery(t, entries)
	found := func(text string) []string {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		result, err := gallery.query(request, gallery.snapshot().entries, text)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		ids := []string{}
		for _, entry := range result {
			ids = append(ids, entryID(entry))
		}
		slices.Sort(ids)
		return ids
	}
	pieces := []string{"a", "b", `"`, `'`, `\`, " ", " ", " ", " or ", "not ", "(", ")", "tag:", "x y", "-"}
	filters := []string{`tag:"summer trip"`, `tag:"Anna's"`, "year:2024"}
	random := rand.New(rand.NewPCG(1, 2))
	checked := 0
	for range 20000 {
		text := strings.Builder{}
		for range 1 + random.IntN(7) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		scope, order, err := browseScope(text.String())
		if err != nil || scope == "" || !strings.ContainsAny(scope, `"'`) {
			continue
		}
		// A search for a field that does not exist is refused alone too.
		if _, err := gallery.query(httptest.NewRequest(http.MethodGet, "/", nil), gallery.snapshot().entries, scope); err != nil {
			continue
		}
		checked++
		for _, filter := range filters {
			other := found(filter)
			want := slices.DeleteFunc(found(scope), func(id string) bool { return !slices.Contains(other, id) })
			joined := browseQuery(scope, order, filter)
			if got := found(joined); !slices.Equal(got, want) {
				t.Fatalf("%q joined as %q finds %v, want %v", scope, joined, got, want)
			}
			// A card's search is the scope of the page it opens.
			if got := found(browseQuery(joined, order, "year:2024")); !slices.Equal(got,
				slices.DeleteFunc(want, func(id string) bool { return !slices.Contains(found("year:2024"), id) })) {
				t.Fatalf("%q joined twice finds %v", joined, got)
			}
		}
	}
	if checked < 300 {
		t.Fatalf("only %d searches with quotes", checked)
	}
	t.Logf("%d searches with quotes", checked)
}

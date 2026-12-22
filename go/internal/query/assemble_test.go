package query

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func entryOf(t *testing.T, text string) *Entry {
	t.Helper()
	entry, err := DecodeEntry(json.RawMessage(text))
	if err != nil {
		t.Fatalf("DecodeEntry(%s): %v", text, err)
	}
	return entry
}

var libraryEntries = []string{
	`{"id":"aaaaaaaaaa1","type":"image","date":"2026-01-03T00:00:00.000Z","width":1600,"tags":["Holiday","beach"],"objects":[{"class":"Dog"}],"files":[{"filename":"dog.jpg","size":3000}]}`,
	`{"id":"bbbbbbbbbb2","type":"image","date":"2026-01-02T00:00:00.000Z","width":1600,"updated":"2026-09-01T00:00:00.000Z","tags":["a","A"],"objects":[{"class":"boat"},{"class":"boat"}],"files":[{"filename":"boat.jpg","size":1000}]}`,
	`{"id":"cccccccccc3","type":"video","date":"2026-01-01T00:00:00.000Z","width":800,"updated":"2026-10-01T00:00:00.000Z","files":[{"filename":"clip.mp4","size":2000}]}`,
	`{"id":"dddddddddd4","type":"image","date":"2026-01-04T00:00:00.000Z","tags":["beach"],"files":[{"filename":"d.jpg"}]}`,
}

type queryRun struct {
	ids     []string
	reasons []string
	err     error
}

func run(t *testing.T, text string, fail func(*Node) error) queryRun {
	t.Helper()
	return runWithEntries(t, text, fail, libraryEntries)
}

func runWithEntries(t *testing.T, text string, fail func(*Node) error, rows []string) queryRun {
	t.Helper()
	outcome := queryRun{ids: []string{}}
	context := &Context{
		Text: func(entry *Entry) (string, error) { return StringifyEntry(entry.Fields) },
		HandleError: func(node *Node, _ *Context, reason string) (bool, error) {
			outcome.reasons = append(outcome.reasons, node.Type+": "+reason)
			if fail != nil {
				return false, fail(node)
			}
			return false, nil
		},
	}
	entries := make([]*Entry, len(rows))
	for index, text := range rows {
		entries[index] = entryOf(t, text)
	}

	root := transformed(t, text)
	outcome.err = Assemble(root, context)
	if outcome.err != nil {
		return outcome
	}
	kept := []*Entry{}
	for _, entry := range entries {
		matched, err := root.Filter(entry)
		if err != nil {
			outcome.err = err
			return outcome
		}
		if matched {
			kept = append(kept, entry)
		}
	}
	sorted, err := root.Sort(kept)
	outcome.err = err
	for _, entry := range sorted {
		id, _ := entry.Fields["id"].(string)
		outcome.ids = append(outcome.ids, id[:1])
	}
	return outcome
}

func TestAssembleFilters(t *testing.T) {
	tests := map[string][]string{
		"":                             {"a", "b", "c", "d"},
		"dog":                          {"a"},
		"DOG":                          {"a"},
		"boat or dog":                  {"a", "b"},
		"image not boat":               {"a", "d"},
		"not (boat or dog)":            {"c", "d"},
		"object:boat":                  {"b"},
		"object!=boat":                 {"a", "c", "d"},
		"tag:holiday":                  {"a"},
		"width > 1000":                 {"a", "b"},
		"width:1600 type:image":        {"a", "b"},
		"year >= 2026":                 {"a", "b", "c", "d"},
		"tags in (HOLIDAY, a)":         {"a", "b"},
		"tags all in (a)":              {},
		"tags all in (holiday, beach)": {"a"},
		"exists(tags)":                 {"a", "b", "d"},
		"exists(objects)":              {"a", "b"},
		"count(objects) = 2":           {"b"},
		"count(tags) = 0":              {"c"},
		"count(files) = 1":             {"a", "b", "c", "d"},
		"filesize > 1500":              {"a", "c"},
		"type:video":                   {"c"},
	}
	for text, want := range tests {
		got := run(t, text, nil)
		if got.err != nil {
			t.Errorf("%q: %v", text, got.err)
			continue
		}
		if !slices.Equal(got.ids, want) {
			t.Errorf("%q: ids = %v, want %v (reasons %v)", text, got.ids, want, got.reasons)
		}
	}
}

func TestAssembleReportsWhatItCannotServe(t *testing.T) {
	tests := map[string]string{
		"bogus = 1":            "cmp: " + UnknownCompareMessage("bogus", "="),
		"year = abc":           "cmp: " + UnknownCompareMessage("year", "="),
		"exists(bogus)":        "existsFn: " + UnknownExistsMessage("bogus"),
		"bogus in (a)":         "inList: " + UnknownInListMessage("bogus"),
		"bogus all in (a)":     "allIn: Unknown allIn function mapping. key=bogus is known",
		"date:2010":            "keyValue: ",
		"count(bogus) > 1":     "cmpFn: Unknown cmpFn compare mapping. fn=count, key=bogus, op=> or value='1' is unknown",
		"count(tags) > x":      "cmpFn: Unknown cmpFn compare mapping. fn=count, key=tags, op=> or value='x' is unknown",
		"order by bogus":       "orderKey: " + UnknownOrderKeyMessage("undefined"),
		"order by COUNT(tags)": "orderFn: " + UnknownOrderFnMessage("COUNT"),
		"order by count(bogus)": "orderFn: " +
			UnknownOrderCountMessage("count", "undefined"),
	}
	for text, want := range tests {
		got := run(t, text, nil)
		if got.err != nil {
			t.Errorf("%q: %v", text, got.err)
			continue
		}
		if !slices.Contains(got.reasons, want) {
			t.Errorf("%q: reasons = %q, want %q", text, got.reasons, want)
		}
		if text[:5] != "order" && len(got.ids) != len(libraryEntries) {
			t.Errorf("%q: an unusable term matched %v, not everything", text, got.ids)
		}
	}
}

func TestAssembleStopsAtTheFirstHandlerError(t *testing.T) {
	refusal := errors.New("refused")
	got := run(t, "dog bogus:1 other:2", func(*Node) error { return refusal })
	if !errors.Is(got.err, refusal) {
		t.Errorf("err = %v", got.err)
	}
	if len(got.reasons) != 1 {
		t.Errorf("reasons = %v, want the first only", got.reasons)
	}
}

func TestAssembleOrdering(t *testing.T) {
	tests := map[string][]string{
		"order by width":                 {"a", "b", "c", "d"},
		"order by width asc":             {"d", "c", "b", "a"},
		"order by date":                  {"d", "a", "b", "c"},
		"order by date asc":              {"c", "b", "a", "d"},
		"order by updated":               {"c", "b", "d", "a"},
		"order by updated asc":           {"a", "d", "b", "c"},
		"order by filesize":              {"a", "c", "b", "d"},
		"order by count(tags)":           {"a", "b", "d", "c"},
		"order by count(files)":          {"d", "a", "b", "c"},
		"order by count(tags) asc":       {"c", "d", "b", "a"},
		"order by COUNT(tags)":           {"c", "b", "a", "d"},
		"order by bogus":                 {"c", "b", "a", "d"},
		"dog or boat order by width asc": {"b", "a"},
	}
	for text, want := range tests {
		got := run(t, text, nil)
		if got.err != nil {
			t.Errorf("%q: %v", text, got.err)
			continue
		}
		if !slices.Equal(got.ids, want) {
			t.Errorf("%q: ids = %v, want %v", text, got.ids, want)
		}
	}
}

func TestAssemblePhotoOrdering(t *testing.T) {
	rows := []string{
		`{"id":"f","date":"2026-01-03","files":[{"filename":"z/IMG_2.jpg","mtimeMs":1.25,"ctimeMs":4.5}]}`,
		`{"id":"d","date":"2026-01-03","files":[{"filename":"z/IMG_10.jpg","index":"b","mtimeMs":1.5,"ctimeMs":4.5}]}`,
		`{"id":"c","date":"2026-01-03","files":[{"filename":"z/img_10.jpg","index":"a","mtimeMs":1.5,"ctimeMs":4.5}]}`,
		`{"id":"b","date":"2026-01-03","files":[{"filename":"z/IMG_10.jpg","index":"a","mtimeMs":1.5,"ctimeMs":4.5}]}`,
		`{"id":"a","date":"2026-01-03","files":[{"filename":"z/IMG_10.jpg","index":"a","mtimeMs":1.5,"ctimeMs":4.5}]}`,
		`{"id":"e","date":"2026-01-02","files":[{"filename":"x/B.jpg","mtimeMs":0,"ctimeMs":2},{"filename":"aaa","mtimeMs":500,"ctimeMs":500}]}`,
		`{"id":"g","files":[{"filename":"a.jpg"}]}`,
		`{"id":"h","files":[null,{"filename":"aaa","mtimeMs":1,"ctimeMs":1}]}`,
	}
	for _, test := range []struct{ clause, ids string }{
		{"date", "abcdfegh"}, {"date asc", "eabcdfgh"}, {"date desc", "abcdfegh"},
		{"filename", "geabcdfh"}, {"filename asc", "geabcdfh"}, {"filename desc", "fabcdegh"},
		{"mtime", "abcdfegh"}, {"mtime asc", "efabcdgh"}, {"mtime desc", "abcdfegh"},
		{"ctime", "abcdfegh"}, {"ctime asc", "eabcdfgh"}, {"ctime desc", "abcdfegh"},
	} {
		got := runWithEntries(t, "order by "+test.clause, nil, rows)
		if got.err != nil || len(got.reasons) != 0 || !slices.Equal(got.ids, strings.Split(test.ids, "")) {
			t.Errorf("%s: got %+v, want %s", test.clause, got, test.ids)
		}
	}
}

func TestAssembleRandomOrderKeepsEveryEntry(t *testing.T) {
	got := run(t, "order by random", nil)
	slices.Sort(got.ids)
	if got.err != nil || !slices.Equal(got.ids, []string{"a", "b", "c", "d"}) {
		t.Errorf("ids = %v, err = %v", got.ids, got.err)
	}
}

func TestAssembleFailsWhereTheEntryCannotBeRead(t *testing.T) {
	context := &Context{
		Text: func(entry *Entry) (string, error) { return StringifyEntry(entry.Fields) },
		HandleError: func(*Node, *Context, string) (bool, error) {
			return false, nil
		},
	}
	root := transformed(t, "dog")
	if err := Assemble(root, context); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Filter(entryOf(t, `{"type":"image"}`)); err == nil {
		t.Error("an entry without an id was matched")
	}
}

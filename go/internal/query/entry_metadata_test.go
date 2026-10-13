package query

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPreparedEntryPreservesFilterResults(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"date":"2026-01-02","tags":["Beach","é",null,2]}`,
		`{"date":"","tags":null}`, `{"date":12,"tags":"beach"}`,
		`{"date":"bad date","tags":[]}`,
	} {
		entry := entryOf(t, raw)
		prepared := PrepareEntry(entry)
		if entry.metadata != nil || prepared == entry || !bytes.Equal(entry.Raw, prepared.Raw) {
			t.Fatal("preparation changed the source entry")
		}
		for _, text := range []string{
			"tag:beach", "tag != beach", "tag ~ EA", "tag:é", "tag:null", "tag:2",
			"year:2026", "year != 2026", "year >= 0", "year < 2026", "month:1",
		} {
			ast := transformed(t, text)
			if err := Assemble(ast, &Context{}); err != nil {
				t.Fatal(err)
			}
			want, wantErr := ast.Filter(entry)
			got, gotErr := ast.Filter(prepared)
			if got != want || (gotErr != nil) != (wantErr != nil) {
				t.Fatalf("%s on %s: prepared = %v, %v; original = %v, %v", text, raw, got, gotErr, want, wantErr)
			}
		}
	}
}

func TestPreparedEntryPreservesDateComparisons(t *testing.T) {
	entries := []*Entry{entryOf(t, `{}`)}
	for _, value := range []any{"", "2026-01-01", "2026-01-01", "2025-01-01", "é", "😀", "\uffff", 0, true, nil} {
		raw, err := json.Marshal(map[string]any{"date": value})
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entryOf(t, string(raw)))
	}
	for _, direction := range []string{orderAscending, orderDescending} {
		generic := sortBy(func(entry *Entry) any { return entry.field("date") }, direction)
		prepared := sortDate(direction, generic)
		for _, left := range entries {
			for _, right := range entries {
				if got, want := prepared(PrepareEntry(left), PrepareEntry(right)), generic(left, right); got != want {
					t.Fatalf("%s %s %s: got %v, want %v", direction, left.Raw, right.Raw, got, want)
				}
			}
		}
	}
}

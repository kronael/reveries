package main

import "testing"

func TestListNameReportsAuthoredOrderOffset(t *testing.T) {
	text := `  tag:"😀 order by date" order by ctime`
	title, nameable, start := listName(text)
	if title != "Tag 😀 order by date" || nameable || start == nil || *start != 25 {
		t.Fatalf("listName(%q) = %q, %v, %v", text, title, nameable, start)
	}
	if _, _, start := listName("žába, ( order by date"); start == nil || *start != 8 {
		t.Fatalf("order offset after punctuation = %v", start)
	}
	if _, _, start := listName(`tag:"order by date"`); start != nil {
		t.Fatal("quoted text reported an order clause")
	}
}

func TestListNameTitles(t *testing.T) {
	for _, row := range [][2]string{
		{`(year:2026) (path:"cars")`, "2026 · Folder cars"},
		{`(year:2024) (path:"20240518_our-trip/lake")`, "Our trip, 18 May 2024 / lake"},
		{`(year:2026) (path:"20240518_our-trip")`, "2026 · Our trip, 18 May 2024"},
		{"tag:holiday", "Tag holiday"},
		{`tag:"@babi/Zahrada"`, "Tag Zahrada · babi"},
		{"path = 'Trips/Summer'", "Folder Trips/Summer"},
		{"year:2024", "2024"},
		{"year = 2024", "2024"},
		{"year:2024 month:02", "February 2024"},
		{"year:2024 month:02 day:11", "11 February 2024"},
		{"(year:2024 month:02 day:11) order by date", "11 February 2024"},
		{`(path:"cars") (year:2024 month:2 day:1)`, "Folder cars · 1 February 2024"},
		{"date in ['2024-09-01':'2024-09-06']", "1 September 2024 to 6 September 2024"},
		{"date in ['2024-09-01':'2024-09-01']", "1 September 2024"},
		{`path:"Trash"`, "Trash"},
		{"date in ['2024-09':'2024-10']", "date in ['2024-09':'2024-10']"},
		{"month:02", "month:02"},
		{"year:2024 month:13", "year:2024 month:13"},
		{"dog and cat", "dog and cat"},
		{"(year:2026) and (tag:x)", "(year:2026) and (tag:x)"},
		{"year:2024 tag:x", "year:2024 tag:x"},
		{`path:"a" tag:"b"`, `path:"a" tag:"b"`},
		{`path:"My trips"`, "Folder My trips"},
		{"similar:abc", "Similar photos"},
		{"similar:abc red boat", "Similar photos · red boat"},
		{"face:abc.0", "Unnamed person"},
		{"face:abc.0 beach", "Unnamed person · beach"},
		{`(story:"2025-05") order by date asc`, "May 2025"},
		{`story:"journey/trip/2024/Alps"`, "2024/Alps"},
		{`story:"folder/"`, "Without a date"},
		{"(year:2024) (face:abc.0)", "2024 · Unnamed person"},
		{"type:video", "Videos"},
		{`(year:2024) (tag:"person/Anna")`, "2024 · Anna"},
		{`tag:"person/Anna"`, "Anna"},
		{`(tag:"journey/trip/Alps")`, "Alps"},
		{`tag:"journey/2024/Alps"`, "Alps"},
		{`(year:2024) (city:"Rome")`, "2024 · Rome"},
		{"(year:2024)", "2024"},
		{"", "All photos"},
		{"   ", "All photos"},
		{"red boat", "Results for “red boat”"},
		{`"sunset at beach"`, "Results for “\"sunset at beach\"”"},
		{"tag:x order by date asc", "Tag x"},
		{"red boat order by date asc", "Results for “red boat”"},
		{"order by date asc", "All photos"},
		{"Grandma, ( order by date desc", "Results for “Grandma, (”"},
		{"(year:2026) (object:person)", "2026 · Photos with people"},
		{"not tag:x", "not tag:x"},
		{"(year:2024 tag:x)", "(year:2024 tag:x)"},
		{"unknown:value", "unknown:value"},
		{"face:abc(x)", "face:abc(x)"},
	} {
		if title, _, _ := listName(row[0]); title != row[1] {
			t.Errorf("listName(%q) = %q, want %q", row[0], title, row[1])
		}
	}
}

func TestListNameable(t *testing.T) {
	for _, row := range []struct {
		query string
		want  bool
	}{
		{`tag:"face:paint"`, false},
		{"tag:'face:paint'", false},
		{`"face:abc.0"`, false},
		{`tag:"summer face:paint"`, false},
		{`tag:"a \" face:paint"`, false},
		{`tag:'a \' face:paint'`, false},
		{"tag:face:paint", false},
		{"interface:paint", false},
		{"face:abc.0", true},
		{"(face:abc.0) and year:2024", true},
		{`tag:"face:paint" and face:abc.0`, true},
		{`tag:'a \\ path' and face:abc.0`, true},
		{"not face:abc.0", false},
		{"face:abc.0 or year:2024", false},
		{"(face:abc.0 or face:def.0) and year:2024", false},
		{"face:abc.0 and (year:2024 or year:2025)", true},
		{"person:m1", false},
		{"person:m1 and face:abc.0", true},
	} {
		if _, nameable, _ := listName(row.query); nameable != row.want {
			t.Errorf("listName(%q) nameable = %v, want %v", row.query, nameable, row.want)
		}
	}
}

func TestDayQuery(t *testing.T) {
	for _, date := range []string{"2024-06-01T12:00:00.000Z", "2024-06-01"} {
		if got := dayQuery(date); got != "year:2024 month:06 day:01" {
			t.Errorf("dayQuery(%q) = %q", date, got)
		}
	}
	for _, date := range []string{"", "2024", "2024-13-01T00:00:00Z", "undated"} {
		if got := dayQuery(date); got != "" {
			t.Errorf("dayQuery(%q) = %q, want empty", date, got)
		}
	}
}

func TestAnErrorIsASentence(t *testing.T) {
	for text, want := range map[string]string{"": "", "no user": "No user.", "šárka is gone.": "Šárka is gone."} {
		if got := sentence(text); got != want {
			t.Errorf("%q = %q, want %q", text, got, want)
		}
	}
}

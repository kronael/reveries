package query

import "testing"

// The expected texts were captured from the oracle's stringifyEntry.
func TestStringifyEntryMatchesTheOracleText(t *testing.T) {
	tests := []struct {
		entry string
		want  string
	}{
		{
			`{"id":"abcdefghijklmnop","type":"image","files":[{"filename":"A.JPG"}],"tags":["Holiday"],"objects":[{"class":"Dog"},{"class":"dog"},{"class":"Dog"}],"faces":[{"age":"35"},{},{"age":-5,"expressions":["Happy"]}],"date":"2026-01-02T03:04:05.000Z"}`,
			"abcdefghij image 2026-01-02   a.jpg      holiday dog dog  happy 30s nans 0s",
		},
		{
			`{"id":"abcdefghijklmnop","type":"image","files":"abc","tags":"Single"}`,
			"abcdefghij image          single",
		},
		{
			`{"id":"abcdefghijklmnop","make":7,"files":[{}],"description":["a",null,"B"]}`,
			"abcdefghij   7   a,,b    ",
		},
		{
			`{"id":"abcdefghijklmnop","files":[{"filename":"a"}],"faces":[{"age":0.5},{"age":3}]}`,
			"abcdefghij     a       0s",
		},
	}
	for _, test := range tests {
		got, err := StringifyEntry(entryOf(t, test.entry).Fields)
		if err != nil {
			t.Errorf("%s: %v", test.entry, err)
			continue
		}
		if got != test.want {
			t.Errorf("%s\n got %q\nwant %q", test.entry, got, test.want)
		}
	}
}

func TestStringifyEntryFailsWhereTheOracleThrows(t *testing.T) {
	entries := []string{
		`{"type":"image"}`,
		`{"id":12345}`,
		`{"id":"abcdefghijklmnop","files":[]}`,
		`{"id":"abcdefghijklmnop","files":[null]}`,
		`{"id":"abcdefghijklmnop","date":5}`,
		`{"id":"abcdefghijklmnop","objects":"x"}`,
		`{"id":"abcdefghijklmnop","objects":[null]}`,
		`{"id":"abcdefghijklmnop","faces":"x"}`,
		`{"id":"abcdefghijklmnop","faces":[null]}`,
	}
	for _, entry := range entries {
		if _, err := StringifyEntry(entryOf(t, entry).Fields); err == nil {
			t.Errorf("%s: no error", entry)
		}
	}
}

func TestUTF16PrefixCountsUnits(t *testing.T) {
	if got := utf16Prefix("ab\U0001F30Cdef", 3); got != "ab�" {
		t.Errorf("prefix = %q", got)
	}
	if got := utf16Prefix("abc", 10); got != "abc" {
		t.Errorf("prefix = %q", got)
	}
}

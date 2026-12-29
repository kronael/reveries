package query

import "testing"

func TestCompareEntryFileFieldsKeepTheirCase(t *testing.T) {
	entry := map[string]any{
		"id": "abcdef0123456789", "type": "image",
		"files": []any{map[string]any{
			"index": "Photos", "filename": "Vacation/Sunset.JPG", "size": float64(2048),
		}},
	}
	for _, test := range []struct {
		key, op, value string
		want           bool
	}{
		{"index", "=", "Photos", true},
		{"index", "=", "photos", false},
		{"file", "=", "Vacation/Sunset.JPG", true},
		{"file", "=", "vacation/sunset.jpg", false},
		{"file", "!=", "Vacation/Sunset.JPG", false},
		{"path", "=", "Vacation", true},
		{"path", "!=", "Vacation", false},
		{"path", "=", "Vac", false},
		{"path", "=", "Sunset.JPG", false},
		{"path", "~", "VAC", true},
		{"path", "=", "Vacation/", true},
		{"path", "!=", "Vacation/", false},
		{"path", "~", "Vacation/", false}, // or members would see "Vacation-private"
		{"filename", "=", "Sunset.JPG", true},
		{"file", "~", "sunset.jpg", true},
		{"index", "~", "PHOTOS", true},
	} {
		if got := CompareEntry(entry, test.key, test.op, test.value); got != test.want {
			t.Errorf("%s %s %s = %v, want %v", test.key, test.op, test.value, got, test.want)
		}
	}
}

// An entry without a numeric field has no value to equal, so `!=` matches it.
func TestCompareEntryNotEqualMatchesAMissingNumber(t *testing.T) {
	entry := map[string]any{"id": "abcdef0123456789", "type": "image"}
	for _, key := range []string{"iso", "latitude", "width", "duration"} {
		if !CompareEntry(entry, key, "!=", "200") {
			t.Errorf("%s != 200 does not match an entry without %s", key, key)
		}
	}
}

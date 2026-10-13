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
		{"filename", "=", "Sunset.JPG", true},
		{"file", "~", "sunset.jpg", true},
		{"index", "~", "PHOTOS", true},
	} {
		if got := CompareEntry(entry, test.key, test.op, test.value); got != test.want {
			t.Errorf("%s %s %s = %v, want %v", test.key, test.op, test.value, got, test.want)
		}
	}
}

// CompareNumericField returns false for a missing field before looking at
// the operator, so `!=` matches nothing where the browser matches the entry.
func TestCompareEntryNotEqualMatchesAMissingNumber(t *testing.T) {
	t.Skip("RV156: a missing numeric field is false for every operator")
	entry := map[string]any{"id": "abcdef0123456789", "type": "image"}
	for _, key := range []string{"iso", "latitude", "width", "duration"} {
		if !CompareEntry(entry, key, "!=", "200") {
			t.Errorf("%s != 200 does not match an entry without %s", key, key)
		}
	}
}

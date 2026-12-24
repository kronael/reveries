package main

import "testing"

func TestTagMatchesAPersonalTagOnItsNameAsWellAsItsStoredText(t *testing.T) {
	for _, test := range []struct {
		tag, prefix string
		want        bool
	}{
		{"summer", "sum", true},
		{"@viewer/dog", "@view", true},
		{"@viewer/dog", "dog", true},
		{"@viewer/dog", "viewer", false},
		{"a/dog", "dog", false},
		{"person/nevesta", "nev", true},
		{"journey/alps", "alp", true},
		{"summer", "dog", false},
	} {
		if got := tagMatches(test.tag, test.prefix); got != test.want {
			t.Errorf("tagMatches(%q, %q) = %v, want %v", test.tag, test.prefix, got, test.want)
		}
	}
}

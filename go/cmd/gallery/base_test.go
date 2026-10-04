package main

import "testing"

func TestRelativeBaseResolvesToTheApplicationRoot(t *testing.T) {
	cases := map[string]string{
		"/":             "./",
		"/index.html":   "./",
		"/view":         "./",
		"/view/abc":     "../",
		"/view/abc/":    "../../",
		"/search/a/b/c": "../../../",
	}
	for path, want := range cases {
		if got := relativeBase(path); got != want {
			t.Errorf("relativeBase(%q) = %q, want %q", path, got, want)
		}
	}
}

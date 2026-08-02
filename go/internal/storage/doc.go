// Package storage owns Reveries' content-addressed files and directory caches.
//
// The Go boundary deliberately refuses three unsafe behaviors of the JavaScript
// oracle: paths may not escape the configured storage root, malformed metadata
// and caches fail loudly at read and write boundaries, and purge never follows
// symbolic links or hides filesystem failures.
package storage

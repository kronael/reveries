// Package storage owns Reveries' content-addressed files and directory caches.
//
// The storage boundary refuses three unsafe behaviors: paths may not escape
// the configured root, malformed metadata and caches fail loudly at read and
// write boundaries, and purge never follows symbolic links or hides filesystem
// failures.
package storage

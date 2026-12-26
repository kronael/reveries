package common

import "time"

// ISOTime writes a time as the gallery files do, in UTC with milliseconds.
func ISOTime(value time.Time) string { return value.UTC().Format("2006-01-02T15:04:05.000Z") }

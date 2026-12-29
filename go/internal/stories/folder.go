package stories

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var datedFolder = regexp.MustCompile(`^(\d{4})(?:[-_.]?(\d{2})[-_.]?(\d{2}))?[-_. ]+(.*\p{L}.*)$`)

// FolderName is a folder as people read it: "20240518_our-trip" is
// "Our trip, 18 May 2024" and "2019_italy" is "Italy, 2019". A path without a
// date at the start of a name stays as it is.
func FolderName(folder string) string {
	names := strings.Split(folder, "/")
	dated := false
	for index, name := range names {
		parts := datedFolder.FindStringSubmatch(name)
		if parts == nil {
			continue
		}
		day := parts[1]
		if parts[2] != "" {
			date, err := time.Parse("20060102", parts[1]+parts[2]+parts[3])
			if err != nil {
				continue
			}
			day = date.Format("2 January 2006")
		}
		words := strings.Join(strings.FieldsFunc(parts[4], func(char rune) bool {
			return char == '_' || char == '-' || unicode.IsSpace(char)
		}), " ")
		first, size := utf8.DecodeRuneInString(words)
		names[index], dated = string(unicode.ToUpper(first))+words[size:]+", "+day, true
	}
	if !dated {
		return folder
	}
	return strings.Join(names, " / ")
}

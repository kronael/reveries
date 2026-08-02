package storage

import "regexp"

var (
	checksumPrefix = regexp.MustCompile(`^[0-9a-f]+-`)
	wordExtension  = regexp.MustCompile(`\.\w+$`)
	dashLowercase  = regexp.MustCompile(`-([a-z])`)
)

func GetMetaKeyName(filename string) string {
	name := nodeBasename(filename)
	name = checksumPrefix.ReplaceAllString(name, "")
	name = wordExtension.ReplaceAllString(name, "")
	name = dashLowercase.ReplaceAllStringFunc(name, func(match string) string {
		return string(match[1] - 'a' + 'A')
	})
	if name == "" {
		return "root"
	}
	return name
}

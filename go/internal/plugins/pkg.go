package plugins

import (
	"regexp"
	"strings"
)

// pathPattern splits an entry path into plain or quoted segments, matching
// name. or 'name'.
var pathPattern = regexp.MustCompile(`([^'.]+|'[^']+')\.?`)

var nodeEntryPaths = []string{
	"exports",
	"exports.module",
	"exports.node",
	"exports.node.module",
	"exports.'.'.module",
	"exports.'.'.node",
	"exports.'.'.node.module",
	"main",
}

var browserEntryPaths = []string{
	"exports.browser",
	"exports.'.'.browser",
	"browser",
}

// getPath walks a decoded package.json along a dotted path. It stops on any
// falsy intermediate value and yields undefined once a non-object is indexed.
func getPath(object any, path string) any {
	parts := []string{}
	for _, match := range pathPattern.FindAllStringSubmatch(path, -1) {
		name := match[1]
		if strings.HasPrefix(name, "'") {
			name = name[1 : len(name)-1]
		}
		parts = append(parts, name)
	}

	result := object
	index := 0
	for truthy(result) && index < len(parts) {
		if isObjectLike(result) {
			properties, ok := result.(map[string]any)
			if !ok {
				result = Undefined{}
				index++
				continue
			}
			result = property(properties, parts[index])
			index++
		} else {
			result = Undefined{}
		}
	}
	return result
}

// ResolvePackageEntry returns the Node entry of a decoded package.json.
func ResolvePackageEntry(pkg any) (string, bool) {
	return firstStringEntry(pkg, nodeEntryPaths)
}

// ResolveBrowserEntry returns the browser entry of a decoded package.json.
func ResolveBrowserEntry(pkg any) (string, bool) {
	return firstStringEntry(pkg, browserEntryPaths)
}

func firstStringEntry(pkg any, paths []string) (string, bool) {
	for _, path := range paths {
		if entry, ok := getPath(pkg, path).(string); ok {
			return entry, true
		}
	}
	return "", false
}

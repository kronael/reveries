package cli

import (
	"fmt"
	"strings"
)

// MapArgsLogModule is the @home-gallery/logger module name the argument
// mapping logs under.
const MapArgsLogModule = "cli.config.mapArgs"

// getSegment walks a dotted path and reports the object holding the final
// name. With create set, missing intermediate objects are added.
func getSegment(
	config map[string]any,
	path string,
	create bool,
) (map[string]any, string, bool) {
	parts := strings.Split(path, ".")
	segment := config

	for index := 0; index < len(parts)-1; index++ {
		value, exists := segment[parts[index]]
		object, isObject := value.(map[string]any)
		if !exists || !truthyConfigValue(value) {
			if !create {
				return nil, "", false
			}
			object = map[string]any{}
			segment[parts[index]] = object
		} else if !isObject {
			// A non object step cannot be descended into; the assignment
			// below would throw in JavaScript, so the walk stops here.
			return nil, "", false
		}
		segment = object
	}
	return segment, parts[len(parts)-1], true
}

func truthyConfigValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		return typed != ""
	case float64:
		return typed != 0
	default:
		return true
	}
}

// setTo writes a value at a dotted path, creating the objects on the way.
func setTo(config map[string]any, path string, value any) {
	segment, name, ok := getSegment(config, path, true)
	if !ok {
		return
	}
	segment[name] = value
}

// Mapper rewrites a configuration value.
type Mapper func(value any) any

// Mapping attaches a mapper to a dotted configuration path.
type Mapping struct {
	Path   string
	Mapper Mapper
}

// MapConfig applies each mapping to the value at its path. A list is mapped
// element by element; a path that holds nothing is left alone.
func MapConfig(config map[string]any, mappings []Mapping) map[string]any {
	for _, mapping := range mappings {
		segment, name, ok := getSegment(config, mapping.Path, false)
		if !ok {
			continue
		}
		// Only an absent property is skipped: a null one is mapped.
		value, exists := segment[name]
		if !exists {
			continue
		}

		if items, isList := value.([]any); isList {
			mapped := make([]any, len(items))
			for index, item := range items {
				mapped[index] = mapping.Mapper(item)
			}
			setTo(config, mapping.Path, mapped)
			continue
		}
		setTo(config, mapping.Path, mapping.Mapper(value))
	}
	return config
}

// KeyValueToProps turns a single entry object into a named pair, which is how
// the configuration accepts `{username: password}` shorthand.
func KeyValueToProps(keyName, valueName string) Mapper {
	return func(value any) any {
		object, ok := value.(map[string]any)
		if !ok || len(object) != 1 {
			return value
		}
		for key, entry := range object {
			return map[string]any{keyName: key, valueName: entry}
		}
		return value
	}
}

// MissingPaths reports the configured paths that hold nothing.
func MissingPaths(config map[string]any, paths []string) []string {
	missing := []string{}
	for _, path := range paths {
		segment, name, ok := getSegment(config, path, false)
		if !ok {
			missing = append(missing, path)
			continue
		}
		// A property set to null is present, so it is not missing.
		if _, exists := segment[name]; !exists {
			missing = append(missing, path)
		}
	}
	return missing
}

// ValidatePaths reports every required path that holds nothing.
func ValidatePaths(config map[string]any, requiredPaths []string) error {
	missing := MissingPaths(config, requiredPaths)
	if len(missing) == 0 {
		return nil
	}
	//lint:ignore ST1005 This error is part of the configuration contract.
	return fmt.Errorf("Missing config paths %s", strings.Join(missing, ", "))
}

// addTo appends to a list at a dotted path, replacing whatever is there when
// it is not already a list.
func addTo(config map[string]any, path string, value any) {
	segment, name, ok := getSegment(config, path, true)
	if !ok {
		return
	}

	list, isList := segment[name].([]any)
	if !truthyConfigValue(segment[name]) || !isList {
		list = []any{}
	}
	if items, ok := value.([]any); ok {
		list = append(list, items...)
	} else {
		list = append(list, value)
	}
	segment[name] = list
}

// ArgvMapping binds one command line argument to a configuration path.
//
// Type "add" appends to a list at the path; anything else replaces it.
type ArgvMapping struct {
	Arg  string
	Path string
	Type string
}

// MapArgs writes the given arguments into the configuration. An argument that
// was not supplied is skipped, which is how a configured value survives.
func MapArgs(
	argv map[string]any,
	config map[string]any,
	mappings []ArgvMapping,
) map[string]any {
	for _, mapping := range mappings {
		value, exists := argv[mapping.Arg]
		if !exists {
			continue
		}
		if mapping.Type == "add" {
			addTo(config, mapping.Path, value)
			continue
		}
		setTo(config, mapping.Path, value)
	}
	return config
}

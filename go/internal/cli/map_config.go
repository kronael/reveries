package cli

import (
	"fmt"
	"math"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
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

// MapArgs writes the given arguments into the configuration. An argument that
// was not supplied is skipped, which is how a configured value survives.
//
// A mapping that cannot use its argument is skipped too, so a list option that
// carries nothing leaves the configured value alone.
func MapArgs(
	argv map[string]any,
	config map[string]any,
	mappings []CommandArgMapping,
) map[string]any {
	for _, mapping := range mappings {
		value, exists := argv[mapping.Arg]
		if !exists {
			continue
		}
		mapped, usable := applyTransform(mapping, value)
		if !usable {
			continue
		}
		if mapping.Add {
			addTo(config, mapping.Path, mapped)
			continue
		}
		setTo(config, mapping.Path, mapped)
	}
	return config
}

// applyTransform turns a command line argument into the value written to the
// configuration. The second result reports whether the mapping applies at all.
func applyTransform(mapping CommandArgMapping, value any) (any, bool) {
	switch mapping.Transform {
	case ArgTransformNegate:
		return !common.JSTruthy(value), true
	case ArgTransformSplitList:
		values := splitListValues(value)
		// A list of nothing but absent entries leaves the configuration alone.
		return values, len(values) > 0
	case ArgTransformClamp:
		return clampNumber(mapping.Minimum, value, mapping.Maximum), true
	case ArgTransformUsers:
		return splitPairs(value, "username", "password"), true
	case ArgTransformRules:
		return splitPairs(value, "type", "value"), true
	}
	return value, true
}

// splitListValues drops the absent entries of a list option and splits what
// remains on commas.
func splitListValues(value any) []any {
	values, isList := value.([]any)
	if !isList {
		return nil
	}
	result := []any{}
	for _, entry := range values {
		if entry == nil {
			continue
		}
		text, isText := entry.(string)
		if !isText {
			continue
		}
		for _, part := range strings.Split(text, ",") {
			result = append(result, part)
		}
	}
	return result
}

// clampNumber keeps a number inside the range its option allows. A value that
// is not a number stays outside the range, as the oracle's arithmetic does.
func clampNumber(minimum float64, value any, maximum float64) any {
	number, isNumber := value.(float64)
	if !isNumber {
		return math.NaN()
	}
	return math.Max(minimum, math.Min(maximum, number))
}

// splitPairs turns "left:right" arguments into objects under the given names.
// An argument without a separator is dropped.
func splitPairs(value any, leftName, rightName string) []any {
	values, isList := value.([]any)
	if !isList {
		return []any{}
	}
	result := []any{}
	for _, entry := range values {
		text, isText := entry.(string)
		if !isText {
			continue
		}
		position := strings.Index(text, ":")
		if position < 0 {
			continue
		}
		result = append(result, common.JSObject{Properties: []common.Property{
			{Name: leftName, Value: text[:position]},
			{Name: rightName, Value: text[position+1:]},
		}})
	}
	return result
}

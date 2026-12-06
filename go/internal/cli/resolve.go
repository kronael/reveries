package cli

import (
	"path"
	"regexp"
	"strings"
)

var (
	homePattern     = regexp.MustCompile(`^~`)
	relativePattern = regexp.MustCompile(`^\.([\\/]|$)`)
	functionPattern = regexp.MustCompile(`\{\s*([^}]+)\(([^)]+)\)\s*\}`)
	variablePattern = regexp.MustCompile(`\{\s*([^}]+)\s*\}`)
)

// resolveKey walks a dotted key and reports the object holding the final
// property. The walk stops at the first missing step, and a key that did not
// resolve fully reports no property.
func resolveKey(object map[string]any, key string) (map[string]any, string, bool) {
	parts := strings.Split(key, ".")
	parent := object
	property := ""
	found := false

	current := object
	for len(parts) > 0 && current != nil {
		value, exists := current[parts[0]]
		if !exists || isUndefinedValue(value) {
			break
		}
		property = parts[0]
		found = true
		parts = parts[1:]
		parent = current
		current, _ = value.(map[string]any)
	}

	if len(parts) > 0 {
		return parent, "", false
	}
	return parent, property, found
}

func isUndefinedValue(value any) bool {
	return value == nil
}

// resolveEnvOrKey prefers an environment variable over the configuration.
func resolveEnvOrKey(
	env map[string]string,
	object map[string]any,
	key string,
) (map[string]any, string, bool, bool) {
	if name, ok := ResolveEnv(env, key); ok {
		return nil, name, true, true
	}
	parent, property, ok := resolveKey(object, key)
	return parent, property, ok, false
}

// lookup reads a resolved reference, rendering an absent one the way string
// interpolation would.
func lookup(
	env map[string]string,
	parent map[string]any,
	property string,
	fromEnv bool,
	ok bool,
) string {
	if fromEnv {
		return env[property]
	}
	if !ok {
		return "undefined"
	}
	value, exists := parent[property]
	if !exists {
		return "undefined"
	}
	return jsStringValue(value)
}

func jsStringValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case string:
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case map[string]any:
		return "[object Object]"
	default:
		return jsNumberOrDefault(value)
	}
}

// Resolve expands one configuration value in place.
func Resolve(
	object map[string]any,
	key string,
	config map[string]any,
	baseDir string,
	env map[string]string,
) {
	parent, property, ok, fromEnv := resolveEnvOrKey(env, object, key)
	if fromEnv {
		return
	}
	if !ok || property == "" {
		return
	}
	text, isString := parent[property].(string)
	if !isString {
		return
	}

	scope := map[string]any{}
	for name, value := range config {
		scope[name] = value
	}
	for name, value := range object {
		scope[name] = value
	}

	text = homePattern.ReplaceAllString(text, replacementLiteral(env["HOME"]))
	text = relativePattern.ReplaceAllStringFunc(text, func(match string) string {
		separator := strings.TrimPrefix(match, ".")
		joined := path.Join(baseDir, separator)
		// path.join keeps a trailing separator that Go's Join cleans away.
		if separator == "/" && !strings.HasSuffix(joined, "/") {
			joined += "/"
		}
		return joined
	})
	text = replaceAllSubmatchFunc(functionPattern, text, func(groups []string) string {
		parent, property, ok, fromEnv := resolveEnvOrKey(env, scope, groups[2])
		if groups[1] != "basename" {
			return ""
		}
		if !ok && !fromEnv {
			return ""
		}
		return path.Base(lookup(env, parent, property, fromEnv, ok))
	})
	text = replaceAllSubmatchFunc(variablePattern, text, func(groups []string) string {
		parent, property, ok, fromEnv := resolveEnvOrKey(env, scope, groups[1])
		return lookup(env, parent, property, fromEnv, ok)
	})

	parent[property] = text
}

// ResolveAll expands every listed configuration key in order.
func ResolveAll(
	object map[string]any,
	keys []string,
	config map[string]any,
	baseDir string,
	env map[string]string,
) {
	for _, key := range keys {
		Resolve(object, key, config, baseDir, env)
	}
}

// replacementLiteral escapes a replacement so regexp expansion leaves it
// alone, matching the literal replacement of String.replace.
func replacementLiteral(value string) string {
	if value == "" {
		return "undefined"
	}
	return strings.ReplaceAll(value, "$", "$$")
}

// replaceAllSubmatchFunc applies a replacement that needs its capture groups.
func replaceAllSubmatchFunc(
	pattern *regexp.Regexp,
	text string,
	replace func(groups []string) string,
) string {
	result := strings.Builder{}
	last := 0
	for _, match := range pattern.FindAllStringSubmatchIndex(text, -1) {
		groups := make([]string, len(match)/2)
		for index := range groups {
			if match[2*index] >= 0 {
				groups[index] = text[match[2*index]:match[2*index+1]]
			}
		}
		result.WriteString(text[last:match[0]])
		result.WriteString(replace(groups))
		last = match[1]
	}
	result.WriteString(text[last:])
	return result.String()
}

// configKeys are the top level values resolved before anything else, so later
// references to them see their expanded form.
var configKeys = []string{"baseDir", "configDir", "configPrefix", "cacheDir"}

// sourceKeys are resolved for every configured source.
var sourceKeys = []string{"dir", "index", "excludeIfPresent", "excludeFromFile"}

// pathKeys are the nested file locations resolved after the sources.
var pathKeys = []string{
	"storage.dir", "database.file", "events.file", "server.key", "server.cert",
	"server.auth.usersFile", "extractor.geoReverse.geonames",
}

// ResolveConfig expands every configuration value that may carry a reference,
// in the order the loader applies them.
func ResolveConfig(
	config map[string]any,
	baseDir string,
	env map[string]string,
) map[string]any {
	ResolveAll(config, configKeys, config, baseDir, env)

	for _, source := range objectList(config["sources"]) {
		ResolveAll(source, sourceKeys, config, baseDir, env)
	}

	ResolveAll(config, pathKeys, config, baseDir, env)

	for _, logger := range objectList(config["logger"]) {
		ResolveAll(logger, []string{"file"}, config, baseDir, env)
	}
	return config
}

// objectList reads a configuration list, skipping entries that are not
// objects the way a for-of over a mixed array would still visit them.
func objectList(value any) []map[string]any {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	objects := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if object, ok := item.(map[string]any); ok {
			objects = append(objects, object)
		}
	}
	return objects
}

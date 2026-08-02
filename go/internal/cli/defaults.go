package cli

// defaultVars are the base locations every other default is written against.
// They are filled from the environment before the configuration overrides
// them, so an unset value falls back to the literal here.
var defaultVars = []struct {
	Key   string
	Value string
}{
	{"baseDir", "~"},
	{"configDir", "{baseDir}/.config/home-gallery"},
	{"configPrefix", ""},
	{"cacheDir", "{baseDir}/.cache/home-gallery"},
}

// ExpandConfigDefaults fills in every default the loader applies before the
// values are resolved. The configuration is mutated in place and returned.
func ExpandConfigDefaults(
	config map[string]any,
	env map[string]string,
) map[string]any {
	for _, variable := range defaultVars {
		value := EnvDefault(env, variable.Key, variable.Value)
		if !truthyConfigValue(config[variable.Key]) {
			config[variable.Key] = value
		}
	}

	config["sources"] = expandSources(config["sources"])

	config["storage"] = withDefaults(config["storage"], map[string]any{
		"dir": "{cacheDir}/storage",
	})
	config["database"] = withDefaults(config["database"], map[string]any{
		"file": "{configDir}/{configPrefix}database.db",
	})

	extractor, _ := config["extractor"].(map[string]any)
	expanded := map[string]any{}
	for key, value := range extractor {
		expanded[key] = value
	}
	expanded["stream"] = withDefaults(extractor["stream"], map[string]any{
		"concurrent": float64(0),
		"skip":       float64(0),
		"limit":      float64(0),
		"printEntry": false,
	})
	expanded["image"] = withDefaults(extractor["image"], map[string]any{
		"previewSizes":   []any{float64(1920), float64(1280), float64(800), float64(320), float64(128)},
		"previewQuality": float64(80),
	})
	expanded["video"] = withDefaults(extractor["video"], map[string]any{
		"previewSize": float64(720),
		"ext":         "mp4",
	})
	expanded["geoReverse"] = withDefaults(extractor["geoReverse"], map[string]any{
		"url":             "https://nominatim.openstreetmap.org",
		"addressLanguage": "en",
	})
	expanded["apiServer"] = withDefaults(extractor["apiServer"], map[string]any{
		"url":        "http://127.0.0.1:3001",
		"timeout":    float64(30),
		"concurrent": float64(5),
	})
	config["extractor"] = expanded

	config["events"] = withDefaults(config["events"], map[string]any{
		"file": "{configDir}/{configPrefix}events.db",
	})

	if !truthyConfigValue(config["logger"]) {
		config["logger"] = []any{
			map[string]any{"type": "console", "level": "info"},
			map[string]any{
				"type":  "file",
				"level": "debug",
				"file":  "{configDir}/{configPrefix}gallery.log",
			},
		}
	}

	config["server"] = withDefaults(config["server"], map[string]any{
		"host":         "0.0.0.0",
		"port":         float64(3000),
		"openBrowser":  true,
		"basePath":     "/",
		"watchSources": true,
	})

	pluginManager, _ := config["pluginManager"].(map[string]any)
	plugins := map[string]any{}
	for key, value := range pluginManager {
		plugins[key] = value
	}
	plugins["dirs"] = toArray(pluginManager["dirs"], []any{"plugins"})
	plugins["plugins"] = toArray(pluginManager["plugins"], []any{})
	plugins["disabled"] = toArray(pluginManager["disabled"], []any{})
	config["pluginManager"] = plugins

	return MapConfig(config, []Mapping{
		{Path: "server.auth.users", Mapper: KeyValueToProps("username", "password")},
		{Path: "server.auth.rules", Mapper: KeyValueToProps("type", "value")},
	})
}

// expandSources gives every source its defaults. A source written as a bare
// string names its directory.
func expandSources(value any) []any {
	sources, ok := value.([]any)
	if !ok || len(sources) == 0 {
		return []any{}
	}

	expanded := make([]any, len(sources))
	for index, entry := range sources {
		source, isObject := entry.(map[string]any)
		if !isObject {
			if dir, isString := entry.(string); isString {
				source = map[string]any{"dir": dir}
			} else {
				source = map[string]any{"dir": entry}
			}
		}
		expanded[index] = withDefaults(source, map[string]any{
			"index":            "{configDir}/{configPrefix}{basename(dir)}.idx",
			"offline":          false,
			"downloadable":     false,
			"excludeIfPresent": ".galleryignore",
		})
	}
	return expanded
}

// withDefaults merges a configured object over a set of defaults. A property
// the configuration set, even to null, wins.
func withDefaults(configured any, defaults map[string]any) map[string]any {
	result := map[string]any{}
	for key, value := range defaults {
		result[key] = value
	}
	if object, ok := configured.(map[string]any); ok {
		for key, value := range object {
			result[key] = value
		}
	}
	return result
}

// toArray wraps a lone value in a list, mirroring the configuration shorthand.
func toArray(value any, defaultValue []any) []any {
	if value == nil {
		if _, present := value.([]any); !present {
			return defaultValue
		}
	}
	switch typed := value.(type) {
	case nil:
		return defaultValue
	case []any:
		return typed
	default:
		return []any{typed}
	}
}

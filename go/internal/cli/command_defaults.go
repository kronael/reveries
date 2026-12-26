package cli

// SetDatabaseDefaults fills in what the database command needs before it runs.
//
// The indices come from the configured sources. A configured value wins over
// each default.
func SetDatabaseDefaults(
	config map[string]any,
	updated string,
) {
	fileIndex, _ := config["fileIndex"].(map[string]any)

	merged := map[string]any{}
	// Without a source list the index list is undefined, which is a property
	// that exists but does not serialise, so it is left out here.
	if files, ok := sourceIndices(config["sources"]); ok {
		merged["files"] = files
	}
	for key, value := range fileIndex {
		merged[key] = value
	}
	config["fileIndex"] = merged

	database := map[string]any{
		"updated": updated,
	}
	if configured, ok := config["database"].(map[string]any); ok {
		for key, value := range configured {
			database[key] = value
		}
	}
	config["database"] = database
	ensurePluginManager(config)
}

// sourceIndices reports the index of every source the build reads. A source
// list that is absent yields no list at all, which the caller keeps.
func sourceIndices(value any) ([]any, bool) {
	sources, ok := value.([]any)
	if !ok {
		return nil, false
	}

	indices := []any{}
	for _, entry := range sources {
		source, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		indices = append(indices, mapValue(source, "index"))
	}
	return indices, true
}

// SetStorageDefaults fills in what the storage command needs before it runs.
//
// The indices are taken from the sources only when none are configured, so a
// configured list is left alone even if it is empty.
func SetStorageDefaults(config map[string]any) {
	fileIndex, _ := config["fileIndex"].(map[string]any)
	if truthyConfigValue(mapValue(fileIndex, "files")) {
		return
	}

	files := []any{}
	if sources, ok := config["sources"].([]any); ok {
		for _, entry := range sources {
			source, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			files = append(files, mapValue(source, "index"))
		}
	}

	merged := map[string]any{}
	for key, value := range fileIndex {
		merged[key] = value
	}
	merged["files"] = files
	config["fileIndex"] = merged
}

func mapValue(object map[string]any, name string) any {
	if object == nil {
		return nil
	}
	return object[name]
}

// SetExtractorDefaults fills in what the extractor command needs before it
// runs.
//
// The extractor object is created even when nothing configured it, so the
// command line only options have somewhere to live.
func SetExtractorDefaults(config map[string]any) {
	fileIndex, _ := config["fileIndex"].(map[string]any)

	merged := map[string]any{}
	if files, ok := sourceIndices(config["sources"]); ok {
		merged["files"] = files
	}
	for key, value := range fileIndex {
		merged[key] = value
	}
	config["fileIndex"] = merged

	extractor := map[string]any{}
	if configured, ok := config["extractor"].(map[string]any); ok {
		for key, value := range configured {
			extractor[key] = value
		}
	}
	config["extractor"] = extractor
	ensurePluginManager(config)
}

func ensurePluginManager(config map[string]any) {
	if _, ok := config["pluginManager"].(map[string]any); !ok {
		config["pluginManager"] = map[string]any{}
	}
}

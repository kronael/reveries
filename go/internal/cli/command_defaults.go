package cli

import (
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// DatabaseSupportedTypesDefault are the entry types a built database contains.
var DatabaseSupportedTypesDefault = []any{"image", "rawImage", "video"}

// SetDatabaseDefaults fills in what the database command needs before it runs.
//
// The indices come from the configured sources. An offline source is included
// only when the build is not journalled, because a journal describes a change
// to sources that are online. A configured value wins over each default.
func SetDatabaseDefaults(
	config map[string]any,
	basePluginFiles []any,
	updated string,
) {
	fileIndex, _ := config["fileIndex"].(map[string]any)
	withOfflineSources := !truthyConfigValue(mapValue(fileIndex, "journal"))

	merged := map[string]any{}
	// Without a source list the index list is undefined, which is a property
	// that exists but does not serialise, so it is left out here.
	if files, ok := sourceIndices(config["sources"], withOfflineSources); ok {
		merged["files"] = files
	}
	for key, value := range fileIndex {
		merged[key] = value
	}
	config["fileIndex"] = merged

	database := map[string]any{
		"supportedTypes": DatabaseSupportedTypesDefault,
		"updated":        updated,
	}
	if configured, ok := config["database"].(map[string]any); ok {
		for key, value := range configured {
			database[key] = value
		}
	}
	config["database"] = database

	config["pluginManager"] = withPlugins(config["pluginManager"], basePluginFiles)
}

// sourceIndices reports the index of every source the build reads. A source
// list that is absent yields no list at all, which the caller keeps.
func sourceIndices(value any, withOfflineSources bool) ([]any, bool) {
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
		if !withOfflineSources && truthyConfigValue(source["offline"]) {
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
// An offline source is always left out, because extraction reads the files
// themselves. The extractor object is created even when nothing configured it,
// so the command line only options have somewhere to live.
func SetExtractorDefaults(config map[string]any, extractorPlugins []any) {
	fileIndex, _ := config["fileIndex"].(map[string]any)

	merged := map[string]any{}
	if files, ok := sourceIndices(config["sources"], false); ok {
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

	config["pluginManager"] = withPlugins(config["pluginManager"], extractorPlugins)
}

// MigrateExtractorConfig brings an older extractor configuration forward.
//
// Up to v1.4.1 the api server was written as a plain url, and the address
// language sat beside the geo reverse settings rather than inside them.
func MigrateExtractorConfig(config map[string]any) error {
	extractor, _ := config["extractor"].(map[string]any)
	if url, isText := mapValue(extractor, "apiServer").(string); isText {
		extractor["apiServer"] = map[string]any{"url": url}
	}

	language := mapValue(extractor, "geoAddressLanguage")
	if !truthyConfigValue(language) {
		return nil
	}
	geoReverse, ok := extractor["geoReverse"].(map[string]any)
	if !ok {
		// The oracle writes through a geo reverse object it never creates, so
		// a configuration that carries the old key without the new object
		// fails there. The port reports it instead of writing nothing.
		return fmt.Errorf(
			"cannot migrate geoAddressLanguage without extractor.geoReverse",
		)
	}
	geoReverse["addressLanguage"] = language
	return nil
}

// SetServerDefaults fills in what the server command needs before it runs.
func SetServerDefaults(config map[string]any, serverPluginFiles []any) {
	config["pluginManager"] = withPlugins(config["pluginManager"], serverPluginFiles)
}

// SetExportMetaDefaults fills in what the meta export needs before it runs.
//
// An offline source is left out, because the export reads the files.
func SetExportMetaDefaults(config map[string]any) {
	fileIndex, _ := config["fileIndex"].(map[string]any)

	merged := map[string]any{}
	if files, ok := sourceIndices(config["sources"], false); ok {
		merged["files"] = files
	}
	for key, value := range fileIndex {
		merged[key] = value
	}
	config["fileIndex"] = merged
}

// SetFetchDefaults fills in what the fetch command needs before it runs. The
// remote object is created even when nothing configured it.
func SetFetchDefaults(config map[string]any) {
	remote := map[string]any{}
	if configured, ok := config["remote"].(map[string]any); ok {
		for key, value := range configured {
			remote[key] = value
		}
	}
	config["remote"] = remote
}

// CreatePluginModulesDefault are the modules a new plugin is created with.
var CreatePluginModulesDefault = []any{"extractor", "database", "query"}

// SetCreatePluginDefaults fills in what creating a plugin needs.
//
// The base directory falls back to the first configured plugin directory, and
// then to a plugins directory beside the working directory.
func SetCreatePluginDefaults(config map[string]any, resolve func(string) string) error {
	createPlugin, ok := config["createPlugin"].(map[string]any)
	if !ok {
		// The oracle reads through the createPlugin object without creating
		// it, so a configuration without one fails there.
		return fmt.Errorf("cannot set plugin defaults without createPlugin")
	}

	if !truthyConfigValue(createPlugin["baseDir"]) {
		dir := "plugins"
		pluginManager, _ := config["pluginManager"].(map[string]any)
		if dirs, ok := mapValue(pluginManager, "dirs").([]any); ok && len(dirs) > 0 {
			if configured, isText := dirs[0].(string); isText && configured != "" {
				dir = configured
			}
		}
		createPlugin["baseDir"] = resolve(dir)
	}

	if length, _ := common.JSLength(createPlugin["modules"]); length == 0 {
		createPlugin["modules"] = CreatePluginModulesDefault
	}
	return nil
}

// withPlugins puts the given plugin files before the configured ones.
func withPlugins(value any, pluginFiles []any) map[string]any {
	pluginManager := map[string]any{}
	if configured, ok := value.(map[string]any); ok {
		for key, configuredValue := range configured {
			pluginManager[key] = configuredValue
		}
	}
	plugins := append([]any{}, pluginFiles...)
	if configured, ok := pluginManager["plugins"].([]any); ok {
		plugins = append(plugins, configured...)
	}
	pluginManager["plugins"] = plugins
	return pluginManager
}

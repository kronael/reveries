package cli

// ArgTransform names the transformation a mapping applies to its argument.
// A mapping without one writes the argument through unchanged.
type ArgTransform string

const (
	// ArgTransformNone writes the argument as it arrived.
	ArgTransformNone ArgTransform = ""
	// ArgTransformNegate inverts a flag, so a disable option sets an enable
	// value and the other way round.
	ArgTransformNegate ArgTransform = "negate"
	// ArgTransformSplitList splits comma separated values into one list.
	ArgTransformSplitList ArgTransform = "splitList"
	// ArgTransformClamp keeps a number inside the range the option allows.
	ArgTransformClamp ArgTransform = "clamp"
	// ArgTransformUsers expands the user shorthand of the server command.
	ArgTransformUsers ArgTransform = "users"
	// ArgTransformRules expands the whitelist rule shorthand.
	ArgTransformRules ArgTransform = "rules"
)

// CommandArgMapping binds one command line argument to a configuration path.
type CommandArgMapping struct {
	Arg  string
	Path string
	// Add appends to a list at the path instead of replacing it.
	Add       bool
	Transform ArgTransform
	// Minimum and Maximum bound a clamped value.
	Minimum float64
	Maximum float64
}

// commandArgMappings holds every command's table, keyed by command name so a
// handler and its test reach the same data.
var commandArgMappings = map[string][]CommandArgMapping{
	"database": {
		{Arg: "index", Path: "fileIndex.files"},
		{Arg: "journal", Path: "fileIndex.journal"},
		{Arg: "storage", Path: "storage.dir"},
		{Arg: "database", Path: "database.file"},
		{Arg: "exclude", Path: "database.excludes"},
		{Arg: "excludeFromFile", Path: "database.excludeFromFile"},
	},
	"export": {
		{Arg: "database", Path: "database.file"},
		{Arg: "events", Path: "events.file"},
		{Arg: "storage", Path: "storage.dir"},
		{Arg: "output", Path: "export.dir"},
		{Arg: "basePath", Path: "export.basePath"},
		{Arg: "file", Path: "export.archiveFile"},
		{Arg: "keep", Path: "export.keepDir"},
		{Arg: "query", Path: "export.query"},
		{Arg: "edit", Path: "export.disableEdit", Transform: ArgTransformNegate},
	},
	"fetch": {
		{Arg: "url", Path: "remote.url"},
		{Arg: "insecure", Path: "remote.insecure"},
		{Arg: "query", Path: "remote.query"},
		{Arg: "watch", Path: "remote.watch"},
		{Arg: "downloadAll", Path: "remote.downloadAll"},
		{Arg: "forceDownload", Path: "remote.forceDownload"},
		{Arg: "delete", Path: "remote.deleteLocal"},
		{Arg: "storage", Path: "storage.dir"},
		{Arg: "database", Path: "database.file"},
		{Arg: "events", Path: "events.file"},
	},
	"plugin": {
		{Arg: "name", Path: "createPlugin.name"},
		{Arg: "dir", Path: "createPlugin.baseDir"},
		{Arg: "modules", Path: "createPlugin.modules"},
		{Arg: "sourceType", Path: "createPlugin.sourceType"},
		{Arg: "force", Path: "createPlugin.force"},
		{Arg: "environment", Path: "createPlugin.environments"},
	},
	"extractor": {
		{Arg: "index", Path: "fileIndex.files"},
		{Arg: "checksumFrom", Path: "fileIndex.minChecksumDate"},
		{Arg: "journal", Path: "fileIndex.journal"},
		{Arg: "storage", Path: "storage.dir"},
		{Arg: "exclude", Path: "extractor.excludes"},
		{Arg: "excludeFromFile", Path: "extractor.excludeFromFile"},
		{Arg: "apiServer", Path: "extractor.apiServer.url"},
		{
			Arg: "apiServerTimeout", Path: "extractor.apiServer.timeout",
			Transform: ArgTransformClamp, Minimum: 1, Maximum: 300,
		},
		{
			Arg: "apiServerConcurrent", Path: "extractor.apiServer.concurrent",
			Transform: ArgTransformClamp, Minimum: 1, Maximum: 20,
		},
		{Arg: "concurrent", Path: "extractor.stream.concurrent"},
		{Arg: "skip", Path: "extractor.stream.skip"},
		{Arg: "limit", Path: "extractor.stream.limit"},
		{Arg: "printEntry", Path: "extractor.stream.printEntry"},
		{
			Arg: "useNative", Path: "extractor.useNative",
			Transform: ArgTransformSplitList,
		},
		{Arg: "geoServer", Path: "extractor.geoReverse.url"},
		{
			Arg: "geoAddressLanguage", Path: "extractor.geoReverse.addressLanguage",
			Transform: ArgTransformSplitList,
		},
	},
	"storage": {
		{Arg: "index", Path: "fileIndex.files"},
		{Arg: "storage", Path: "storage.dir"},
		{Arg: "dryRun", Path: "storage.dryRun"},
		{Arg: "database", Path: "database.file"},
	},
	"server": {
		{Arg: "host", Path: "server.host"},
		{Arg: "port", Path: "server.port"},
		{Arg: "storage", Path: "storage.dir"},
		{Arg: "database", Path: "database.file"},
		{Arg: "events", Path: "events.file"},
		{Arg: "key", Path: "server.key"},
		{Arg: "cert", Path: "server.cert"},
		{Arg: "prefix", Path: "server.prefix"},
		{Arg: "basePath", Path: "server.basePath"},
		{Arg: "openBrowser", Path: "server.openBrowser"},
		// The configuration key is misspelled; the argument is not.
		{Arg: "remoteConsoleToken", Path: "server.removeConsoleToken"},
		{Arg: "apiServer", Path: "extractor.apiServer.url"},
		{Arg: "apiServerTimeout", Path: "extractor.apiServer.timeout"},
		{Arg: "user", Path: "server.auth.users", Add: true, Transform: ArgTransformUsers},
		{Arg: "ipWhitelistRule", Path: "server.auth.rules", Transform: ArgTransformRules},
		{Arg: "importSources", Path: "server.importSources"},
		{Arg: "watchSources", Path: "server.watchSources"},
	},
}

// CommandArgMappings reports the argument table of a command.
func CommandArgMappings(command string) ([]CommandArgMapping, bool) {
	mappings, ok := commandArgMappings[command]
	return mappings, ok
}

// MappedCommands reports every command that has an argument table.
func MappedCommands() []string {
	names := make([]string, 0, len(commandArgMappings))
	for name := range commandArgMappings {
		names = append(names, name)
	}
	return names
}

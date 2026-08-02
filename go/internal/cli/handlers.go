package cli

import "fmt"

// PreparedCommand is the configuration a command runs against, together with
// where it came from.
type PreparedCommand struct {
	ConfigFile string
	Config     map[string]any
	// AutoConfigFile marks a configuration that was found rather than named.
	AutoConfigFile bool
	ConfigEnv      map[string]string
}

// NoConfigMessage is what a command that needs a configuration reports when
// none can be found.
const NoConfigMessage = "No configuration could be found. " +
	"Please initialize a configuration via ./gallery.js run init"

// LoadConfig finds and reads the configuration a command runs against.
//
// A named file wins over a found one. When neither exists, a command that
// requires a configuration fails and one that does not runs against an empty
// configuration.
func LoadConfig(
	file string,
	required bool,
	autoConfig bool,
	lookup ConfigLookup,
	exists func(string) bool,
	env map[string]string,
) (PreparedCommand, error) {
	found := ""
	if file == "" && autoConfig {
		if candidate, ok := FindConfig(lookup, exists); ok {
			found = candidate
		}
	}

	autoConfigFile := found != "" && (file == "" || file == found)
	if file == "" && found == "" {
		if required {
			return PreparedCommand{}, fmt.Errorf("%s", NoConfigMessage)
		}
		return PreparedCommand{
			Config:    map[string]any{},
			ConfigEnv: map[string]string{},
		}, nil
	}

	configFile := file
	if configFile == "" {
		configFile = found
	}

	config, err := ReadConfig(configFile, env)
	if err != nil {
		return PreparedCommand{}, err
	}

	configEnv := map[string]string{}
	if !autoConfigFile {
		configEnv["GALLERY_CONFIG"] = configFile
	}
	return PreparedCommand{
		ConfigFile:     configFile,
		Config:         config,
		AutoConfigFile: autoConfigFile,
		ConfigEnv:      configEnv,
	}, nil
}

// commandRequiredPaths lists what each command needs set before it runs.
var commandRequiredPaths = map[string][]string{
	"database":  {"fileIndex.files", "storage.dir", "database.file"},
	"storage":   {"storage.dir", "database.file"},
	"extractor": {"fileIndex.files", "storage.dir"},
	"server":    {"database.file", "events.file", "storage.dir"},
	"export":    {"database.file", "storage.dir", "export.dir"},
	"fetch":     {"remote.url", "database.file", "storage.dir", "events.file"},
	"plugin":    {},
}

// CommandRequiredPaths reports what the given command needs set before it runs.
func CommandRequiredPaths(command string) ([]string, bool) {
	paths, known := commandRequiredPaths[command]
	return paths, known
}

// CommandPreparation carries what a command needs beyond its configuration.
type CommandPreparation struct {
	// PluginFiles are the plugin files the command's own package provides.
	PluginFiles []any
	// Updated stamps a database build.
	Updated string
	// Resolve makes a configured directory absolute.
	Resolve func(string) string
}

// PrepareCommand runs everything a command does before it acts: apply the
// arguments, fill the defaults and check that every required path is set.
func PrepareCommand(
	command string,
	prepared PreparedCommand,
	argv map[string]any,
	preparation CommandPreparation,
) error {
	mappings, known := CommandArgMappings(command)
	if !known {
		return fmt.Errorf("unknown command %s", command)
	}
	MapArgs(argv, prepared.Config, mappings)

	if err := setCommandDefaults(command, prepared.Config, preparation); err != nil {
		return err
	}

	requiredPaths, _ := CommandRequiredPaths(command)
	return ValidatePaths(prepared.Config, requiredPaths)
}

// setCommandDefaults fills in what the given command needs.
func setCommandDefaults(
	command string,
	config map[string]any,
	preparation CommandPreparation,
) error {
	switch command {
	case "database":
		SetDatabaseDefaults(config, preparation.PluginFiles, preparation.Updated)
	case "storage":
		SetStorageDefaults(config)
	case "extractor":
		SetExtractorDefaults(config, preparation.PluginFiles)
		return MigrateExtractorConfig(config)
	case "server":
		SetServerDefaults(config, preparation.PluginFiles)
	case "export":
		SetExportMetaDefaults(config)
	case "fetch":
		SetFetchDefaults(config)
	case "plugin":
		return SetCreatePluginDefaults(config, preparation.Resolve)
	}
	return nil
}

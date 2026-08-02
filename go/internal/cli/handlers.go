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

// PrepareDatabaseCommand runs everything the database command does before it
// builds: read the configuration, apply the arguments, fill the defaults, and
// check that every required path is set.
func PrepareDatabaseCommand(
	prepared PreparedCommand,
	argv map[string]any,
	basePluginFiles []any,
	updated string,
) error {
	mappings, _ := CommandArgMappings("database")
	MapArgs(argv, prepared.Config, mappings)
	SetDatabaseDefaults(prepared.Config, basePluginFiles, updated)
	return ValidatePaths(prepared.Config, DatabaseRequiredPaths())
}

// StorageRequiredPaths must be set before orphan files can be purged.
func StorageRequiredPaths() []string {
	return []string{"storage.dir", "database.file"}
}

// PrepareStorageCommand runs everything the storage command does before it
// purges.
func PrepareStorageCommand(prepared PreparedCommand, argv map[string]any) error {
	mappings, _ := CommandArgMappings("storage")
	MapArgs(argv, prepared.Config, mappings)
	SetStorageDefaults(prepared.Config)
	return ValidatePaths(prepared.Config, StorageRequiredPaths())
}

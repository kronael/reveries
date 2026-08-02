package cli

// Command is the declarative part of a cli command: what it is called, what it
// accepts, and what it requires. The handler behaviour is separate.
type Command struct {
	Names       []string
	Describe    string
	Options     []Option
	Subcommands []Command
}

// ArgMapping binds a command line argument to a configuration path.
type ArgMapping struct {
	Arg  string
	Path string
}

// DatabaseLogModule is the @home-gallery/logger module name the database
// command logs under.
const DatabaseLogModule = "cli.database"

// DatabaseCommand is the declarative contract of the database command.
func DatabaseCommand() Command {
	return Command{
		Names:    []string{"database"},
		Describe: "Database commands",
		Options: []Option{
			{Name: "config", Aliases: []string{"c"}, Describe: "Configuration file"},
			{
				Name:     "auto-config",
				Boolean:  true,
				Default:  true,
				Describe: "Search for configuration on common configuration directories",
			},
			{Name: "database", Aliases: []string{"d"}, Describe: "Database filename"},
		},
		Subcommands: []Command{
			{
				Names: []string{"create", "$0"},
				Describe: "Create database from file indices, extracted meta " +
					"data and preview files from the storage",
				Options: []Option{
					{Name: "index", Aliases: []string{"i"}, Array: true, Describe: "File index"},
					{Name: "storage", Aliases: []string{"s"}, Describe: "Storage directory"},
					{Name: "exclude", Aliases: []string{"e"}, Array: true, Describe: "Exclude gitignore pattern"},
					{
						Name:     "exclude-from-file",
						Aliases:  []string{"E"},
						Describe: "Exclude gitignore patterns from file",
					},
					{Name: "journal", String: true, Describe: "Journal id"},
				},
			},
			{
				Names:    []string{"remove"},
				Describe: "Remove entries by given query",
				Options: []Option{
					{Name: "events", Aliases: []string{"e"}, Describe: "Events filename"},
					{
						Name:     "query",
						Aliases:  []string{"q"},
						String:   true,
						Describe: "Query to remove from the database",
					},
					{
						Name:     "keep",
						Aliases:  []string{"k", "inverse"},
						Boolean:  true,
						Describe: "Keep matching entries instead of removing it",
					},
					{Name: "dry-run", Aliases: []string{"n"}, Describe: "Do not perform any writes"},
					{Name: "config", Aliases: []string{"c"}, Describe: "Configuration file"},
				},
			},
		},
	}
}

// DatabaseArgMappings bind the create arguments to configuration paths.
func DatabaseArgMappings() []ArgMapping {
	return []ArgMapping{
		{"index", "fileIndex.files"},
		{"journal", "fileIndex.journal"},
		{"storage", "storage.dir"},
		{"database", "database.file"},
		{"exclude", "database.excludes"},
		{"excludeFromFile", "database.excludeFromFile"},
	}
}

// DatabaseRequiredPaths must be set before a database can be built.
func DatabaseRequiredPaths() []string {
	return []string{"fileIndex.files", "storage.dir", "database.file"}
}

// DatabaseSupportedTypes are the entry types a database contains.
var DatabaseSupportedTypes = []string{"image", "rawImage", "video"}

// DatabaseUnchangedCode marks a build that produced no change, which the
// command reports without failing.
const DatabaseUnchangedCode = "ENOCHANGE"

// DatabaseFailureExitCode is the status the command exits with when the build
// fails for any other reason.
const DatabaseFailureExitCode = 1

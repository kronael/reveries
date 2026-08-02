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

// CommandByName reports the declared command with the given primary name.
func CommandByName(name string) (Command, bool) {
	for _, command := range AllCommands() {
		if len(command.Names) > 0 && command.Names[0] == name {
			return command, true
		}
	}
	return Command{}, false
}

// DatabaseCommand is the declarative contract of the database command.
func DatabaseCommand() Command {
	command, _ := CommandByName("database")
	return command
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

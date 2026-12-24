package cli

// Option describes one command line option.
//
// The fields mirror the yargs option table the cli declares; the help text
// rendering itself belongs to yargs and is not part of this contract.
type Option struct {
	Name string
	// Aliases holds every short or long alternative name. AliasList records
	// whether the source table declared them as a list, which it does even
	// for a single alias, so the declaration round trips exactly.
	Aliases   []string
	AliasList bool
	Type      string
	Boolean   bool
	String    bool
	Array     bool
	Choices   []string
	Default   any
	Describe  string
}

// logLevels are the console log levels the cli accepts.
var logLevels = []string{"trace", "debug", "info", "warn", "error", "silent"}

// fileLogLevels omit silent: a log file with a silent level would be empty.
var fileLogLevels = []string{"trace", "debug", "info", "warn", "error"}

// BuildOptions are the global options describing the build itself.
func BuildOptions() []Option {
	return []Option{
		{
			Name:     "full-version",
			Boolean:  true,
			Describe: "Show full build version",
		},
	}
}

// LoggerOptions are the global logging options.
func LoggerOptions() []Option {
	return []Option{
		{
			Name:     "log-level",
			Aliases:  []string{"l"},
			Type:     "string",
			Choices:  logLevels,
			Describe: "Console log level",
		},
		{
			Name:     "log-json-format",
			Aliases:  []string{"J"},
			Boolean:  true,
			Describe: "Log output format in json",
		},
		{
			Name:     "log-file",
			Aliases:  []string{"L"},
			Describe: "Log file",
		},
		{
			Name:     "log-file-level",
			Type:     "string",
			Choices:  fileLogLevels,
			Default:  "debug",
			Describe: "Log file level",
		},
	}
}

// GlobalOptions are every option the cli accepts before a command, in the
// order they are registered.
func GlobalOptions() []Option {
	return append(BuildOptions(), LoggerOptions()...)
}

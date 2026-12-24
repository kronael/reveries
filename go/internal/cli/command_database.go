package cli

// Command is the declarative part of a cli command: what it is called, what it
// accepts, and what it requires. The handler behaviour is separate.
type Command struct {
	Names       []string
	Describe    string
	Options     []Option
	Subcommands []Command
}

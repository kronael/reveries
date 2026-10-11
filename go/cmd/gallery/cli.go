package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	gostd "runtime"
	"strconv"
	"strings"

	gallerycli "github.com/reveries-gallery/reveries/go/internal/cli"
)

const defaultVersion = "1.20.0"

type cliRuntime struct {
	in         io.Reader
	out        io.Writer
	err        io.Writer
	env        map[string]string
	workingDir string
	homeDir    string
	galleryDir string
	version    string
	serve      func(string) error
}

type cliInvocation struct {
	command string
	path    []string
	values  map[string]any
	help    bool
	version bool
	full    bool
}

func defaultCLIRuntime() (cliRuntime, error) {
	workingDir, err := os.Getwd()
	if err != nil {
		return cliRuntime{}, fmt.Errorf("get working directory: %w", err)
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return cliRuntime{}, fmt.Errorf("get home directory: %w", err)
	}
	executable, err := os.Executable()
	if err != nil {
		return cliRuntime{}, fmt.Errorf("get executable path: %w", err)
	}
	return cliRuntime{
		in:         os.Stdin,
		out:        os.Stdout,
		err:        os.Stderr,
		env:        environment(),
		workingDir: workingDir,
		homeDir:    homeDir,
		galleryDir: filepath.Dir(executable),
		version:    defaultVersion,
		serve: func(configFile string) error {
			gallery, err := loadGallery(configFile)
			if err != nil {
				return err
			}
			return serve(gallery)
		},
	}, nil
}

func runCLI(ctx context.Context, args []string, runtime cliRuntime) error {
	invocation, err := parseCLI(args)
	if err != nil {
		return err
	}
	if invocation.version {
		_, err := fmt.Fprintln(runtime.out, runtime.version)
		return err
	}
	if invocation.full {
		_, err := fmt.Fprintf(runtime.out, "Build version: %s\n", runtime.version)
		return err
	}
	if invocation.help {
		return writeCLIHelp(runtime.out, invocation.path)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	switch strings.Join(invocation.path, " ") {
	case "index create", "index update", "index stats", "index journal",
		"index journal apply", "index journal remove":
		return runIndexCLI(ctx, invocation, runtime)
	case "plugin list plugins":
		return runPluginListCLI(ctx, invocation, runtime)
	case "extract":
		return runExtractCLI(ctx, invocation, runtime)
	case "database create":
		return runDatabaseCreateCLI(ctx, invocation, runtime)
	case "run init":
		return runInit(invocation, runtime)
	case "run import":
		return runImportCLI(ctx, invocation, runtime)
	case "server", "run server":
		return runServerCLI(invocation, runtime)
	default:
		return fmt.Errorf("command %q is not available", strings.Join(invocation.path, " "))
	}
}

func parseCLI(args []string) (cliInvocation, error) {
	invocation := cliInvocation{values: map[string]any{}}
	if len(args) == 0 {
		invocation.path = []string{"interactive"}
		invocation.command = "interactive"
		return invocation, nil
	}

	index := 0
	for index < len(args) && strings.HasPrefix(args[index], "-") {
		name, value, consumed, err := parseGlobal(args[index:])
		if err != nil {
			return cliInvocation{}, err
		}
		index += consumed
		switch name {
		case "help":
			invocation.help = true
		case "version":
			invocation.version = true
		case "full-version":
			invocation.full = true
		default:
			invocation.values[name] = value
		}
	}
	if invocation.version || invocation.full {
		return invocation, nil
	}
	if index == len(args) {
		if invocation.help {
			return invocation, nil
		}
		return cliInvocation{}, errors.New("a command is required")
	}

	command, ok := findCommand(gallerycli.AllCommands(), args[index])
	if !ok && args[index] == "serve" {
		command, ok = findCommand(gallerycli.AllCommands(), "server")
	}
	if !ok {
		return cliInvocation{}, fmt.Errorf("unknown command %q", args[index])
	}
	invocation.command = command.Names[0]
	invocation.path = append(invocation.path, invocation.command)
	index++

	commands := []gallerycli.Command{command}
	for len(command.Subcommands) > 0 && index < len(args) && !strings.HasPrefix(args[index], "-") {
		next, found := findCommand(command.Subcommands, args[index])
		if !found {
			break
		}
		invocation.path = append(invocation.path, commandName(next))
		commands = append(commands, next)
		command = next
		index++
	}
	for len(command.Subcommands) > 0 {
		fallback, found := defaultCommand(command.Subcommands)
		if !found {
			break
		}
		invocation.path = append(invocation.path, commandName(fallback))
		commands = append(commands, fallback)
		command = fallback
	}

	options := append([]gallerycli.Option{}, gallerycli.GlobalOptions()...)
	for _, item := range commands {
		options = append(options, item.Options...)
	}
	for _, option := range options {
		key := optionKey(option.Name)
		if _, present := invocation.values[key]; !present && option.Default != nil {
			invocation.values[key] = option.Default
		}
	}
	if err := parseCommandOptions(args[index:], options, &invocation); err != nil {
		return cliInvocation{}, err
	}
	return invocation, nil
}

func parseGlobal(args []string) (string, any, int, error) {
	token := args[0]
	if token == "-h" || token == "--help" {
		return "help", true, 1, nil
	}
	if token == "-v" || token == "--version" {
		return "version", true, 1, nil
	}
	if token == "--full-version" {
		return "full-version", true, 1, nil
	}
	nameValue := strings.TrimLeft(token, "-")
	name, text, assigned := strings.Cut(nameValue, "=")
	option, found := findOption(gallerycli.GlobalOptions(), name)
	if !found {
		return "", nil, 0, fmt.Errorf("unknown option %q", token)
	}
	if option.Boolean {
		value := true
		if assigned {
			parsed, err := strconv.ParseBool(text)
			if err != nil {
				return "", nil, 0, fmt.Errorf("option --%s: %w", name, err)
			}
			value = parsed
		}
		return optionKey(option.Name), value, 1, nil
	}
	if !assigned {
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return "", nil, 0, fmt.Errorf("option --%s needs a value", name)
		}
		text = args[1]
	}
	consumed := 1
	if !assigned {
		consumed = 2
	}
	return optionKey(option.Name), parseOptionValue(option, text), consumed, nil
}

func parseCommandOptions(
	args []string,
	options []gallerycli.Option,
	invocation *cliInvocation,
) error {
	byName := map[string]gallerycli.Option{}
	for _, option := range options {
		byName[option.Name] = option
		for _, alias := range option.Aliases {
			byName[alias] = option
		}
	}
	for index := 0; index < len(args); index++ {
		token := args[index]
		if token == "-h" || token == "--help" {
			invocation.help = true
			continue
		}
		if !strings.HasPrefix(token, "-") {
			return fmt.Errorf("unexpected argument %q", token)
		}
		nameValue := strings.TrimLeft(token, "-")
		name, text, assigned := strings.Cut(nameValue, "=")
		negated := strings.HasPrefix(name, "no-")
		if negated {
			name = strings.TrimPrefix(name, "no-")
		}
		option, ok := byName[name]
		if !ok {
			return fmt.Errorf("unknown option %q", token)
		}
		boolean := isBooleanOption(option)
		if negated && !boolean {
			return fmt.Errorf("option --%s cannot be negated", name)
		}

		var value any
		if boolean {
			value = !negated
			if assigned {
				parsed, err := strconv.ParseBool(text)
				if err != nil {
					return fmt.Errorf("option --%s: %w", name, err)
				}
				value = parsed
			}
		} else {
			if !assigned {
				if index+1 == len(args) || strings.HasPrefix(args[index+1], "-") {
					return fmt.Errorf("option --%s needs a value", name)
				}
				index++
				text = args[index]
			}
			value = parseOptionValue(option, text)
		}
		key := optionKey(option.Name)
		if option.Array {
			values, _ := invocation.values[key].([]any)
			invocation.values[key] = append(values, value)
		} else {
			invocation.values[key] = value
		}
	}
	return nil
}

func isBooleanOption(option gallerycli.Option) bool {
	if option.Boolean {
		return true
	}
	if _, ok := option.Default.(bool); ok {
		return true
	}
	switch option.Name {
	case "dry-run", "keep", "edit":
		return true
	default:
		return false
	}
}

func parseOptionValue(option gallerycli.Option, value string) any {
	if _, numeric := option.Default.(float64); numeric || isNumericOption(option.Name) {
		if parsed, err := strconv.ParseFloat(value, 64); err == nil {
			return parsed
		}
	}
	return value
}

func isNumericOption(name string) bool {
	switch name {
	case "port", "delay", "max-preview-size", "watch-delay",
		"watch-max-delay", "watch-poll-interval", "api-server-timeout",
		"api-server-concurrent", "concurrent", "skip", "limit":
		return true
	default:
		return false
	}
}

func optionKey(name string) string {
	parts := strings.Split(name, "-")
	for index := 1; index < len(parts); index++ {
		if parts[index] != "" {
			parts[index] = strings.ToUpper(parts[index][:1]) + parts[index][1:]
		}
	}
	return strings.Join(parts, "")
}

func findCommand(commands []gallerycli.Command, name string) (gallerycli.Command, bool) {
	for _, command := range commands {
		for _, candidate := range command.Names {
			if candidate == name {
				return command, true
			}
		}
	}
	return gallerycli.Command{}, false
}

func commandName(command gallerycli.Command) string {
	for _, name := range command.Names {
		if name != "$0" {
			return name
		}
	}
	return "$0"
}

func findOption(options []gallerycli.Option, name string) (gallerycli.Option, bool) {
	for _, option := range options {
		if option.Name == name {
			return option, true
		}
		for _, alias := range option.Aliases {
			if alias == name {
				return option, true
			}
		}
	}
	return gallerycli.Option{}, false
}

func defaultCommand(commands []gallerycli.Command) (gallerycli.Command, bool) {
	for _, command := range commands {
		for _, name := range command.Names {
			if name == "$0" {
				return command, true
			}
		}
	}
	return gallerycli.Command{}, false
}

func runServerCLI(invocation cliInvocation, runtime cliRuntime) error {
	configFile, err := commandConfigFile(invocation, runtime, true)
	if err != nil {
		return err
	}
	return runtime.serve(configFile)
}

func commandConfigFile(
	invocation cliInvocation,
	runtime cliRuntime,
	required bool,
) (string, error) {
	configFile, _ := invocation.values["config"].(string)
	autoConfig := true
	if value, ok := invocation.values["autoConfig"].(bool); ok {
		autoConfig = value
	}
	prepared, err := gallerycli.LoadConfig(
		configFile,
		required,
		autoConfig,
		gallerycli.ConfigLookup{
			ConfigFile: runtime.env["GALLERY_CONFIG"],
			ConfigDir:  runtime.env["GALLERY_CONFIG_DIR"],
			WorkingDir: runtime.workingDir,
			GalleryDir: runtime.galleryDir,
			HomeDir:    runtime.homeDir,
			Windows:    gostd.GOOS == "windows",
		},
		func(file string) bool {
			info, err := os.Stat(file)
			return err == nil && !info.IsDir()
		},
		runtime.env,
	)
	if err != nil {
		return "", err
	}
	return prepared.ConfigFile, nil
}

func writeCLIHelp(writer io.Writer, path []string) error {
	if len(path) == 0 {
		_, err := fmt.Fprintln(writer, `Usage: gallery [global options] <command> [options]

Commands:
  index       Create, update, inspect, or journal a file index
  extract     Extract media metadata and previews
  database    Create or remove database entries
  server      Start the web server
  storage     Purge unreferenced storage files
  export      Export metadata or a static gallery
  fetch       Fetch and merge a remote gallery
  cast        Cast a gallery slideshow
  interactive Open the command menu
  run         Initialize, import, or serve a gallery
  plugin      List or create plugins`)
		return err
	}
	_, err := fmt.Fprintf(writer, "Usage: gallery %s [options]\n", strings.Join(path, " "))
	return err
}

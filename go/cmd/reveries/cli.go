package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	gostd "runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	gallerycli "github.com/kronael/reveries/go/internal/cli"
	"github.com/kronael/reveries/go/internal/plugins"
)

const defaultVersion = "1.20.0"

var (
	buildCommit    string
	buildCreated   string
	buildCreatedBy string
)

type buildMetadata struct {
	Version   string
	Commit    string
	Created   string
	CreatedBy string
}

type cliRuntime struct {
	in          io.Reader
	interactive bool
	out         io.Writer
	err         io.Writer
	env         map[string]string
	workingDir  string
	homeDir     string
	galleryDir  string
	build       buildMetadata
	plugins     *plugins.ExtensionRegistry
	serve       func(serverLaunch) error
}

type serverLaunch struct {
	Context    context.Context
	ConfigFile string
	Config     *galleryConfig
	Plugins    *plugins.ExtensionRegistry
	Sources    sourceLaunch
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
		in:          os.Stdin,
		interactive: stdinInteractive(),
		out:         os.Stdout,
		err:         os.Stderr,
		env:         environment(),
		workingDir:  workingDir,
		homeDir:     homeDir,
		galleryDir:  filepath.Dir(executable),
		build:       currentBuildMetadata(),
		plugins:     newExtensionRegistry(),
		serve:       serveGallery,
	}, nil
}

func serveGallery(launch serverLaunch) error {
	gallery, err := loadConfiguredGallery(launch.ConfigFile, launch.Config, launch.Plugins)
	if err != nil {
		return err
	}
	closer, err := configureServerLogger(gallery, launch.Config.Logger, os.Stdout)
	if err != nil {
		return err
	}
	if closer != nil {
		defer closer.Close()
	}
	return serveWithContext(launch.Context, gallery, launch.Sources)
}

func runCLI(ctx context.Context, args []string, runtime cliRuntime) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx = plugins.WithRegistry(ctx, runtime.plugins)
	invocation, err := parseCLIEnv(args, runtime.env)
	if err != nil {
		return err
	}
	if invocation.version {
		_, err := fmt.Fprintln(runtime.out, runtime.build.Version)
		return err
	}
	if invocation.full {
		_, err := fmt.Fprintf(
			runtime.out,
			"Build version: %s (commit %s) created by %s at %s\n",
			runtime.build.Version, runtime.build.Commit,
			runtime.build.CreatedBy, runtime.build.Created,
		)
		return err
	}
	if invocation.help {
		return writeCLIHelp(runtime.out, invocation.path)
	}
	if err := ctx.Err(); err != nil {
		return &cliExitError{Code: 130, Err: err}
	}

	var runErr error
	switch strings.Join(invocation.path, " ") {
	case "index create", "index update", "index stats", "index journal",
		"index journal apply", "index journal remove":
		runErr = runIndexCLI(ctx, invocation, runtime)
	case "plugin list plugins":
		runErr = runPluginListCLI(ctx, invocation, runtime)
	case "extract":
		runErr = runExtractCLI(ctx, invocation, runtime)
	case "database create":
		runErr = runDatabaseCreateCLI(ctx, invocation, runtime)
	case "database remove":
		runErr = runDatabaseRemoveCLI(ctx, invocation, runtime)
	case "storage purge":
		runErr = runStoragePurgeCLI(invocation, runtime)
	case "export meta":
		runErr = runExportMetaCLI(invocation, runtime)
	case "fetch":
		runErr = runFetchCLI(ctx, invocation, runtime)
	case "cast":
		runErr = runCastCLI(ctx, invocation, runtime)
	case "plugin create":
		runErr = runPluginCreateCLI(invocation, runtime)
	case "interactive":
		runErr = runInteractiveCLI(ctx, invocation, runtime)
	case "run init":
		runErr = runInit(invocation, runtime)
	case "run import":
		runErr = runImportCLI(ctx, invocation, runtime)
	case "server", "run server":
		runErr = runServerCLI(ctx, invocation, runtime)
	default:
		return unavailableCommandError(invocation.path)
	}
	if errors.Is(runErr, context.Canceled) && ctx.Err() != nil {
		return &cliExitError{Code: 130, Err: runErr}
	}
	return runErr
}

func parseCLI(args []string) (cliInvocation, error) {
	return parseCLIEnv(args, nil)
}

func parseCLIEnv(args []string, env map[string]string) (cliInvocation, error) {
	invocation := cliInvocation{values: map[string]any{}}
	if err := applyOptionEnv(gallerycli.GlobalOptions(), env, &invocation); err != nil {
		return cliInvocation{}, err
	}
	invocation.full = boolValue(invocation.values["fullVersion"], false)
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
			invocation.full = boolValue(value, false)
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
	for len(command.Subcommands) > 0 {
		var next gallerycli.Command
		var found bool
		if index < len(args) && !strings.HasPrefix(args[index], "-") {
			next, found = findCommand(command.Subcommands, args[index])
		}
		if found {
			index++
		} else {
			next, found = defaultCommand(command.Subcommands)
		}
		if !found {
			break
		}
		invocation.path = append(invocation.path, commandName(next))
		commands = append(commands, next)
		command = next
	}

	options := append([]gallerycli.Option{}, gallerycli.GlobalOptions()...)
	for _, item := range commands {
		options = append(options, item.Options...)
	}
	if err := applyOptionEnv(options, env, &invocation); err != nil {
		return cliInvocation{}, err
	}
	applyOptionDefaults(options, invocation.values)
	if err := parseCommandOptions(args[index:], options, &invocation); err != nil {
		return cliInvocation{}, err
	}
	invocation.full = invocation.full || boolValue(invocation.values["fullVersion"], false)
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
		if len(args) < 2 {
			return "", nil, 0, fmt.Errorf("option --%s needs a value", name)
		}
		text = args[1]
	}
	consumed := 1
	if !assigned {
		consumed = 2
	}
	value, err := parseOptionValue(option, text)
	if err != nil {
		return "", nil, 0, err
	}
	return optionKey(option.Name), value, consumed, nil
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
		if token == "-v" || token == "--version" {
			invocation.version = true
			continue
		}
		if token == "--full-version" {
			invocation.full = true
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
				if index+1 == len(args) {
					return fmt.Errorf("option --%s needs a value", name)
				}
				index++
				text = args[index]
			}
			var err error
			value, err = parseOptionValue(option, text)
			if err != nil {
				return err
			}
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

func parseOptionValue(option gallerycli.Option, value string) (any, error) {
	if _, numeric := option.Default.(float64); numeric || isNumericOption(option.Name) {
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsInf(parsed, 0) || math.IsNaN(parsed) {
			return nil, fmt.Errorf("option --%s needs a finite number, got %q", option.Name, value)
		}
		return parsed, nil
	}
	if len(option.Choices) > 0 {
		for _, choice := range option.Choices {
			if value == choice {
				return value, nil
			}
		}
		return nil, fmt.Errorf(
			"option --%s must be one of %s, got %q",
			option.Name, strings.Join(option.Choices, ", "), value,
		)
	}
	return value, nil
}

func applyOptionEnv(
	options []gallerycli.Option,
	env map[string]string,
	invocation *cliInvocation,
) error {
	for _, option := range options {
		key := optionKey(option.Name)
		if _, set := invocation.values[key]; set {
			continue
		}
		text, present := env[gallerycli.EnvName(key)]
		if !present || text == "" {
			continue
		}
		var value any
		if isBooleanOption(option) {
			parsed, err := strconv.ParseBool(text)
			if err != nil {
				return fmt.Errorf("environment %s: %w", gallerycli.EnvName(key), err)
			}
			value = parsed
		} else if option.Array {
			items := strings.Split(text, ",")
			values := make([]any, 0, len(items))
			for _, item := range items {
				parsed, err := parseOptionValue(option, item)
				if err != nil {
					return fmt.Errorf("environment %s: %w", gallerycli.EnvName(key), err)
				}
				values = append(values, parsed)
			}
			invocation.values[key] = values
			continue
		} else {
			parsed, err := parseOptionValue(option, text)
			if err != nil {
				return fmt.Errorf("environment %s: %w", gallerycli.EnvName(key), err)
			}
			value = parsed
		}
		invocation.values[key] = value
	}
	return nil
}

func currentBuildMetadata() buildMetadata {
	metadata := buildMetadata{
		Version: defaultVersion, Commit: buildCommit,
		Created: buildCreated, CreatedBy: buildCreatedBy,
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if metadata.CreatedBy == "" {
			metadata.CreatedBy = info.GoVersion
		}
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				if metadata.Commit == "" {
					metadata.Commit = setting.Value
				}
			case "vcs.time":
				if metadata.Created == "" {
					metadata.Created = setting.Value
				}
			}
		}
	}
	if metadata.Commit == "" {
		metadata.Commit = "unknown"
	}
	if metadata.Created == "" {
		metadata.Created = "unknown"
	}
	if metadata.CreatedBy == "" {
		metadata.CreatedBy = "unknown"
	}
	return metadata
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

func applyOptionDefaults(options []gallerycli.Option, values map[string]any) {
	for _, option := range options {
		key := optionKey(option.Name)
		if _, present := values[key]; !present && option.Default != nil {
			values[key] = option.Default
		}
	}
}

func runServerCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	serverCommand, found := findCommand(gallerycli.AllCommands(), "server")
	if !found {
		return errors.New("server command is not registered")
	}
	applyOptionDefaults(serverCommand.Options, invocation.values)
	prepared, err := commandConfig(invocation, runtime, false)
	if err != nil {
		return err
	}
	if err := gallerycli.PrepareCommand(
		"server", prepared, invocation.values, gallerycli.CommandPreparation{},
	); err != nil {
		return err
	}
	if err := gallerycli.ValidateConfig(
		prepared.Config, gallerycli.OSPaths(), nil,
	); err != nil {
		return err
	}
	applyLoggerOptions(prepared.Config, invocation.values)
	config, err := decodeGalleryConfig(prepared.Config)
	if err != nil {
		return err
	}
	if boolValue(invocation.values["printPort"], false) {
		_, err := fmt.Fprintln(runtime.out, *config.Server.Port)
		return err
	}
	importSources := config.Server.ImportSources != nil &&
		*config.Server.ImportSources
	services, err := loadConfiguredPluginServices(ctx, config, runtime.plugins)
	if err != nil {
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			return nil
		}
		return err
	}
	extractorOptions, err := extractorOptionsFromConfig(prepared.Config)
	if err != nil {
		return err
	}
	return runtime.serve(serverLaunch{
		Context:    ctx,
		ConfigFile: prepared.ConfigFile,
		Config:     config,
		Plugins:    runtime.plugins,
		Sources: sourceLaunch{
			Import: importSources,
			Watch: config.Server.WatchSources != nil &&
				*config.Server.WatchSources,
			Options: configuredImportOptions(
				config, configuredPipelineSources(config, false),
				extractorOptions, services,
			),
			WatchOptions: serverWatchOptions(),
		},
	})
}

func applyLoggerOptions(config map[string]any, values map[string]any) {
	configured, _ := config["logger"].([]any)
	loggers := make([]any, 0, len(configured)+1)
	consoleFound := false
	fileFound := false
	for _, value := range configured {
		logger, ok := value.(map[string]any)
		if !ok {
			loggers = append(loggers, value)
			continue
		}
		copy := make(map[string]any, len(logger))
		for key, entry := range logger {
			copy[key] = entry
		}
		switch copy["type"] {
		case "console":
			consoleFound = true
			if level, ok := values["logLevel"].(string); ok && level != "" {
				copy["level"] = level
			}
			if jsonFormat, ok := values["logJsonFormat"].(bool); ok {
				if jsonFormat {
					copy["format"] = "json"
				} else {
					delete(copy, "format")
				}
			}
		case "file":
			fileFound = true
			if file, ok := values["logFile"].(string); ok && file != "" {
				copy["file"] = file
			}
			if level, ok := values["logFileLevel"].(string); ok && level != "" {
				copy["level"] = level
			}
		}
		loggers = append(loggers, copy)
	}
	if !consoleFound {
		console := map[string]any{"type": "console", "level": "info"}
		if level, ok := values["logLevel"].(string); ok && level != "" {
			console["level"] = level
		}
		if boolValue(values["logJsonFormat"], false) {
			console["format"] = "json"
		}
		loggers = append(loggers, console)
	}
	if file, ok := values["logFile"].(string); ok && file != "" && !fileFound {
		loggers = append(loggers, map[string]any{
			"type": "file", "file": file,
			"level": stringValue(values["logFileLevel"], "debug"),
		})
	}
	config["logger"] = loggers
}

func configureServerLogger(
	gallery *Gallery,
	configured []loggerConfig,
	console io.Writer,
) (io.Closer, error) {
	infoWriters := []io.Writer{}
	errorWriters := []io.Writer{}
	closers := []io.Closer{}
	for _, target := range configured {
		if target.Level == "silent" {
			continue
		}
		var writer io.Writer
		jsonFormat := target.Format == "json"
		switch target.Type {
		case "console":
			writer = console
		case "file":
			if err := os.MkdirAll(filepath.Dir(target.File), 0o755); err != nil {
				closeWriters(closers)
				return nil, fmt.Errorf("create log directory for %s: %w", target.File, err)
			}
			handle, err := os.OpenFile(target.File, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				closeWriters(closers)
				return nil, fmt.Errorf("open log file %s: %w", target.File, err)
			}
			closers = append(closers, handle)
			writer = handle
			jsonFormat = true
		default:
			continue
		}
		errorWriters = append(errorWriters, lineWriter(writer, jsonFormat, "error"))
		if logsInfo(target.Level) {
			infoWriters = append(infoWriters, lineWriter(writer, jsonFormat, "info"))
		}
	}
	gallery.logger.SetOutput(io.MultiWriter(infoWriters...))
	gallery.logger.SetPrefix("[reveries] ")
	gallery.logger.SetFlags(0)
	gallery.errorLogger.SetOutput(io.MultiWriter(errorWriters...))
	gallery.errorLogger.SetPrefix("[reveries] ")
	gallery.errorLogger.SetFlags(0)
	if len(closers) == 0 {
		return nil, nil
	}
	return writerClosers(closers), nil
}

func lineWriter(target io.Writer, jsonFormat bool, level string) io.Writer {
	if jsonFormat {
		return &jsonLineWriter{target: target, level: level}
	}
	return target
}

func logsInfo(level string) bool {
	switch level {
	case "", "trace", "debug", "info":
		return true
	default:
		return false
	}
}

type jsonLineWriter struct {
	target io.Writer
	level  string
}

func (writer *jsonLineWriter) Write(data []byte) (int, error) {
	line := map[string]any{
		"level": writer.level, "time": time.Now().UTC().Format(time.RFC3339Nano),
		"message": strings.TrimSuffix(string(data), "\n"),
	}
	encoded, err := json.Marshal(line)
	if err != nil {
		return 0, err
	}
	encoded = append(encoded, '\n')
	if _, err := writer.target.Write(encoded); err != nil {
		return 0, err
	}
	return len(data), nil
}

type writerClosers []io.Closer

func (closers writerClosers) Close() error {
	return closeWriters(closers)
}

func closeWriters(closers []io.Closer) error {
	var result error
	for index := len(closers) - 1; index >= 0; index-- {
		result = errors.Join(result, closers[index].Close())
	}
	return result
}

func commandConfigFile(
	invocation cliInvocation,
	runtime cliRuntime,
	required bool,
) (string, error) {
	prepared, err := commandConfig(invocation, runtime, required)
	if err != nil {
		return "", err
	}
	return prepared.ConfigFile, nil
}

func commandConfig(
	invocation cliInvocation,
	runtime cliRuntime,
	required bool,
) (gallerycli.PreparedCommand, error) {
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
			ConfigFile: runtime.env["REVERIES_CONFIG"],
			ConfigDir:  runtime.env["REVERIES_CONFIG_DIR"],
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
		return gallerycli.PreparedCommand{}, err
	}
	return prepared, nil
}

func writeCLIHelp(writer io.Writer, path []string) error {
	if len(path) == 0 {
		_, err := fmt.Fprintln(writer, `Usage: reveries [global options] <command> [options]

Commands:
  index       Create, update, inspect, or journal a file index
  extract     Extract media metadata and previews
  database    Create or remove database entries
  server      Start the web server
  storage     Purge unreferenced storage files
  export      Export metadata sidecars
  fetch       Fetch and merge a remote gallery
  cast        Cast a gallery slideshow
  interactive Open the command menu
  run         Initialize, import, or serve a gallery
  plugin      List or create plugins`)
		return err
	}
	var help strings.Builder
	fmt.Fprintf(&help, "Usage: reveries %s [options]\n", strings.Join(path, " "))
	chain := commandChain(path)
	var options []gallerycli.Option
	for _, command := range chain {
		options = append(options, command.Options...)
	}
	if len(options) > 0 {
		help.WriteString("\nOptions:\n")
		for _, option := range options {
			fmt.Fprintf(&help, "  %-28s %s\n", optionFlags(option), option.Describe)
		}
	}
	if len(chain) > 0 {
		subcommands := chain[len(chain)-1].Subcommands
		if len(subcommands) > 0 {
			help.WriteString("\nCommands:\n")
		}
		for _, subcommand := range subcommands {
			fmt.Fprintf(&help, "  %-12s %s\n", commandName(subcommand), subcommand.Describe)
		}
	}
	_, err := io.WriteString(writer, help.String())
	return err
}

func commandChain(path []string) []gallerycli.Command {
	var chain []gallerycli.Command
	commands := gallerycli.AllCommands()
	for _, name := range path {
		command, found := findCommand(commands, name)
		if !found {
			break
		}
		chain = append(chain, command)
		commands = command.Subcommands
	}
	return chain
}

func optionFlags(option gallerycli.Option) string {
	flags := []string{"--" + option.Name}
	for _, alias := range option.Aliases {
		if len(alias) == 1 {
			flags = append(flags, "-"+alias)
		} else {
			flags = append(flags, "--"+alias)
		}
	}
	return strings.Join(flags, ", ")
}

func unavailableCommandError(path []string) error {
	name := strings.Join(path, " ")
	chain := commandChain(path)
	if len(chain) > 0 {
		if subcommands := chain[len(chain)-1].Subcommands; len(subcommands) > 0 {
			names := make([]string, len(subcommands))
			for index, subcommand := range subcommands {
				names[index] = commandName(subcommand)
			}
			return fmt.Errorf(
				"command %q needs a subcommand: %s", name, strings.Join(names, ", "),
			)
		}
	}
	return fmt.Errorf("command %q is not available", name)
}

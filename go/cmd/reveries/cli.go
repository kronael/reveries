package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	gallerycli "github.com/kronael/reveries/go/internal/cli"
	"github.com/kronael/reveries/go/internal/plugins"
)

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
	out        io.Writer
	err        io.Writer
	env        map[string]string
	workingDir string
	homeDir    string
	galleryDir string
	build      buildMetadata
	plugins    *plugins.ExtensionRegistry
	serve      func(serverLaunch) error
}

type serverLaunch struct {
	Context    context.Context
	ConfigFile string
	Config     *galleryConfig
	Plugins    *plugins.ExtensionRegistry
	Sources    sourceLaunch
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
		out:        os.Stdout,
		err:        os.Stderr,
		env:        environment(),
		workingDir: workingDir,
		homeDir:    homeDir,
		galleryDir: filepath.Dir(executable),
		build:      currentBuildMetadata(),
		plugins:    plugins.NewExtensionRegistry(),
		serve:      serveGallery,
	}, nil
}

func serveGallery(launch serverLaunch) error {
	gallery, err := loadConfiguredGallery(launch.ConfigFile, launch.Config, launch.Plugins)
	if err != nil {
		return err
	}
	configureServerLogger(gallery, launch.Config.Logger, os.Stdout)
	return serveWithContext(launch.Context, gallery, launch.Sources)
}

func runCLI(ctx context.Context, args []string, runtime cliRuntime) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(args) == 0 {
		return writeCLIHelp(runtime.out)
	}
	switch args[0] {
	case "-h", "--help":
		return writeCLIHelp(runtime.out)
	case "--version":
		_, err := fmt.Fprintln(runtime.out, runtime.build.Version)
		return err
	case "--full-version":
		_, err := fmt.Fprintf(
			runtime.out,
			"Build version: %s (commit %s) created by %s at %s\n",
			runtime.build.Version, runtime.build.Commit,
			runtime.build.CreatedBy, runtime.build.Created,
		)
		return err
	}
	if err := ctx.Err(); err != nil {
		return &cliExitError{Code: 130, Err: err}
	}
	if err := gallerycli.CheckEnvironment(runtime.env); err != nil {
		return err
	}

	var runErr error
	switch args[0] {
	case "server", "serve":
		runErr = runServerCLI(ctx, args[1:], runtime)
	case "storage":
		if len(args) < 2 || args[1] != "purge" {
			return subcommandError("storage", "purge", args[1:], runtime.out)
		}
		runErr = runStoragePurgeCLI(args[2:], runtime)
	case "export":
		if len(args) < 2 || args[1] != "meta" {
			return subcommandError("export", "meta", args[1:], runtime.out)
		}
		runErr = runExportMetaCLI(args[2:], runtime)
	case "plugin":
		if len(args) < 2 || args[1] != "list" {
			return subcommandError("plugin", "list", args[1:], runtime.out)
		}
		runErr = runPluginListCLI(ctx, args[2:], runtime)
	case "run":
		if len(args) < 2 {
			return fmt.Errorf("command %q needs a subcommand: init, import, server", "run")
		}
		switch args[1] {
		case "-h", "--help":
			_, err := fmt.Fprintln(runtime.out, "Usage: reveries run <init|import|server> [options]")
			return err
		case "init":
			runErr = runInit(args[2:], runtime)
		case "import":
			runErr = runImportCLI(ctx, args[2:], runtime)
		case "server":
			runErr = runServerCLI(ctx, args[2:], runtime)
		default:
			return fmt.Errorf("command %q is not available", "run "+args[1])
		}
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	if errors.Is(runErr, flag.ErrHelp) {
		return nil
	}
	if errors.Is(runErr, context.Canceled) && ctx.Err() != nil {
		return &cliExitError{Code: 130, Err: runErr}
	}
	return runErr
}

func subcommandError(group, sub string, rest []string, out io.Writer) error {
	if len(rest) > 0 && (rest[0] == "-h" || rest[0] == "--help") {
		_, err := fmt.Fprintf(out, "Usage: reveries %s %s [options]\n", group, sub)
		return err
	}
	if len(rest) == 0 {
		return fmt.Errorf("command %q needs a subcommand: %s", group, sub)
	}
	return fmt.Errorf("command %q is not available", group+" "+rest[0])
}

func newFlagSet(name string, out io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(out)
	return flags
}

// parseFlags refuses a word that is not a flag: the flag package stops there and
// drops the flags after it, --dry-run included.
func parseFlags(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q: write every setting as a flag, "+
			"such as --import-sources=false", flags.Arg(0))
	}
	return nil
}

type stringSliceFlag []string

func (list *stringSliceFlag) String() string {
	return strings.Join(*list, ",")
}

func (list *stringSliceFlag) Set(value string) error {
	*list = append(*list, value)
	return nil
}

func runServerCLI(ctx context.Context, args []string, runtime cliRuntime) error {
	flags := newFlagSet("reveries server", runtime.out)
	var configFile, host, prefix, port string
	var importSources, noImportSources, watchSources, noWatchSources bool
	flags.StringVar(&configFile, "config", "", "Configuration file")
	flags.StringVar(&host, "host", "", "HTTP listen host")
	flags.StringVar(&port, "port", "", "HTTP listen port")
	flags.StringVar(&prefix, "prefix", "", "URL path prefix")
	flags.BoolVar(&importSources, "import-sources", true, "Import sources on startup")
	flags.BoolVar(&noImportSources, "no-import-sources", false, "Do not import sources on startup")
	flags.BoolVar(&watchSources, "watch-sources", true, "Watch sources for changes")
	flags.BoolVar(&noWatchSources, "no-watch-sources", false, "Do not watch sources for changes")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	setFlags := map[string]bool{}
	flags.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	prepared, err := loadCommandConfig(configFile, runtime)
	if err != nil {
		return err
	}
	if err := gallerycli.ValidateConfig(prepared.Config); err != nil {
		return err
	}
	config, err := decodeGalleryConfig(prepared.Config)
	if err != nil {
		return err
	}

	// Order: flag > environment variable > config file > default.
	if setFlags["host"] {
		config.Server.Host = host
	} else if envHost := runtime.env["REVERIES_HOST"]; envHost != "" {
		config.Server.Host = envHost
	}

	portName := "--port"
	if !setFlags["port"] {
		portName, port = "REVERIES_PORT", runtime.env["REVERIES_PORT"]
	}
	if setFlags["port"] || port != "" {
		parsed, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return fmt.Errorf("%s %q is not a port: write a number from 0 to 65535", portName, port)
		}
		value := float64(parsed)
		config.Server.Port = &value
	}

	if setFlags["prefix"] {
		config.Server.Prefix = prefix
	}

	if setFlags["no-import-sources"] && noImportSources {
		value := false
		config.Server.ImportSources = &value
	} else if setFlags["import-sources"] {
		value := importSources
		config.Server.ImportSources = &value
	}

	if setFlags["no-watch-sources"] && noWatchSources {
		value := false
		config.Server.WatchSources = &value
	} else if setFlags["watch-sources"] {
		value := watchSources
		config.Server.WatchSources = &value
	}

	// the flags and variables above are not checked yet
	if err := config.validate(); err != nil {
		return err
	}

	if config.Database.File == "" {
		return fmt.Errorf("missing required configuration path database.file")
	}
	if config.Events.File == "" {
		return fmt.Errorf("missing required configuration path events.file")
	}
	if config.Storage.Dir == "" {
		return fmt.Errorf("missing required configuration path storage.dir")
	}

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
			Import: *config.Server.ImportSources,
			Watch:  *config.Server.WatchSources,
			Options: configuredImportOptions(
				config, configuredPipelineSources(config),
				extractorOptions, services,
			),
			WatchOptions: serverWatchOptions(),
		},
	})
}

func configureServerLogger(
	gallery *Gallery,
	configured []loggerConfig,
	console io.Writer,
) {
	infoWriters := []io.Writer{}
	errorWriters := []io.Writer{}
	for _, target := range configured {
		if target.Level == "silent" || target.Type != "console" {
			continue
		}
		jsonFormat := target.Format == "json"
		errorWriters = append(errorWriters, lineWriter(console, jsonFormat, "error"))
		if logsInfo(target.Level) {
			infoWriters = append(infoWriters, lineWriter(console, jsonFormat, "info"))
		}
	}
	gallery.logger.SetOutput(io.MultiWriter(infoWriters...))
	gallery.logger.SetPrefix("[reveries] ")
	gallery.logger.SetFlags(0)
	gallery.errorLogger.SetOutput(io.MultiWriter(errorWriters...))
	gallery.errorLogger.SetPrefix("[reveries] ")
	gallery.errorLogger.SetFlags(0)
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

func loadCommandConfig(configFile string, runtime cliRuntime) (gallerycli.PreparedCommand, error) {
	return gallerycli.LoadConfig(
		cmp.Or(configFile, runtime.env["REVERIES_CONFIG"]),
		gallerycli.ConfigLookup{
			ConfigDir:  runtime.env["REVERIES_CONFIG_DIR"],
			WorkingDir: runtime.workingDir,
			HomeDir:    runtime.homeDir,
		},
		runtime.env,
	)
}

func writeCLIHelp(writer io.Writer) error {
	_, err := fmt.Fprintln(writer, `Usage: reveries <command> [options]

Commands:
  server      Start the web server (alias: serve)
  storage     Purge unreferenced storage files (storage purge)
  export      Export metadata sidecars (export meta)
  run         Initialize, import, or serve a gallery (run init, run import, run server)
  plugin      List plugins (plugin list)

Options:
  --version   Print the version
  --help      Show this help`)
	return err
}

func currentBuildMetadata() buildMetadata {
	metadata := buildMetadata{
		Version:   buildVersion,
		Commit:    buildCommit,
		Created:   buildCreated,
		CreatedBy: buildCreatedBy,
	}
	if metadata.Commit == "" || metadata.Created == "" || metadata.CreatedBy == "" {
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
	}
	if metadata.Version == "" {
		metadata.Version = "1.20.0"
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

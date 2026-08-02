package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/reveries-gallery/reveries/go/internal/cli"
)

type cliRequest struct {
	Operation string            `json:"operation"`
	Key       string            `json:"key"`
	Keys      []string          `json:"keys"`
	Config    map[string]string `json:"config"`
	Env       map[string]string `json:"env"`

	Requests []cliRequest `json:"requests"`
}

type cliResolveRequest struct {
	Object  map[string]any    `json:"object"`
	Keys    []string          `json:"keys"`
	Config  map[string]any    `json:"config"`
	BaseDir string            `json:"baseDir"`
	Env     map[string]string `json:"env"`
}

func handleCLIResolve(decoder *json.Decoder) (any, error) {
	var request cliResolveRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli resolve request: %w", err)
	}

	cli.ResolveAll(request.Object, request.Keys, request.Config, request.BaseDir, request.Env)
	return map[string]any{"object": request.Object}, nil
}

type cliConfigRequest struct {
	Config  map[string]any    `json:"config"`
	BaseDir string            `json:"baseDir"`
	Env     map[string]string `json:"env"`
}

func handleCLIConfig(decoder *json.Decoder) (any, error) {
	var request cliConfigRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli config request: %w", err)
	}
	return map[string]any{
		"config": cli.ResolveConfig(request.Config, request.BaseDir, request.Env),
	}, nil
}

type cliValidateRequest struct {
	Config map[string]any `json:"config"`
}

type validateLog struct {
	messages []string
}

func (log *validateLog) Warn(message string) {
	log.messages = append(log.messages, message)
}

func handleCLIValidate(decoder *json.Decoder) (any, error) {
	var request cliValidateRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli validate request: %w", err)
	}

	log := &validateLog{}
	messages := []string{}
	errorMessage := any(nil)
	if err := cli.ValidateConfig(request.Config, cli.OSPaths(), log); err != nil {
		errorMessage = err.Error()
	}
	messages = append(messages, log.messages...)
	return map[string]any{"error": errorMessage, "warnings": messages}, nil
}

type cliMapRequest struct {
	Operation string         `json:"operation"`
	Config    map[string]any `json:"config"`
	Mappings  []struct {
		Path      string `json:"path"`
		KeyName   string `json:"keyName"`
		ValueName string `json:"valueName"`
	} `json:"mappings"`
	Paths []string       `json:"paths"`
	Args  map[string]any `json:"args"`
	Argv  []struct {
		Arg       string  `json:"arg"`
		Path      string  `json:"path"`
		Type      string  `json:"type"`
		Transform string  `json:"transform"`
		Minimum   float64 `json:"minimum"`
		Maximum   float64 `json:"maximum"`
	} `json:"argv"`
}

func handleCLIMap(decoder *json.Decoder) (any, error) {
	var request cliMapRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli map request: %w", err)
	}

	switch request.Operation {
	case "mapArgs":
		mappings := make([]cli.CommandArgMapping, len(request.Argv))
		for index, mapping := range request.Argv {
			mappings[index] = cli.CommandArgMapping{
				Arg:       mapping.Arg,
				Path:      mapping.Path,
				Add:       mapping.Type == "add",
				Transform: cli.ArgTransform(mapping.Transform),
				Minimum:   mapping.Minimum,
				Maximum:   mapping.Maximum,
			}
		}
		return map[string]any{
			"config": cli.MapArgs(request.Args, request.Config, mappings),
		}, nil
	case "missingPaths":
		return map[string]any{
			"missing": cli.MissingPaths(request.Config, request.Paths),
		}, nil
	case "validatePaths":
		errorMessage := any(nil)
		if err := cli.ValidatePaths(request.Config, request.Paths); err != nil {
			errorMessage = err.Error()
		}
		return map[string]any{"error": errorMessage}, nil
	default:
		mappings := make([]cli.Mapping, len(request.Mappings))
		for index, mapping := range request.Mappings {
			mappings[index] = cli.Mapping{
				Path:   mapping.Path,
				Mapper: cli.KeyValueToProps(mapping.KeyName, mapping.ValueName),
			}
		}
		return map[string]any{
			"config": cli.MapConfig(request.Config, mappings),
		}, nil
	}
}

type cliDefaultsRequest struct {
	Config map[string]any    `json:"config"`
	Env    map[string]string `json:"env"`
}

func handleCLIDefaults(decoder *json.Decoder) (any, error) {
	var request cliDefaultsRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli defaults request: %w", err)
	}
	if request.Config == nil {
		request.Config = map[string]any{}
	}
	return map[string]any{
		"config": cli.ExpandConfigDefaults(request.Config, request.Env),
	}, nil
}

func wireCommand(command cli.Command) map[string]any {
	options := []map[string]any{}
	for _, option := range command.Options {
		entry := map[string]any{"name": option.Name}
		// An option may declare no description at all, which the wire omits.
		if option.Describe != "" {
			entry["describe"] = option.Describe
		}
		if len(option.Aliases) > 0 {
			if option.AliasList {
				entry["alias"] = option.Aliases
			} else {
				entry["alias"] = option.Aliases[0]
			}
		}
		if option.Boolean {
			entry["boolean"] = true
		}
		if option.String {
			entry["string"] = true
		}
		if option.Array {
			entry["array"] = true
		}
		if option.Default != nil {
			entry["default"] = option.Default
		}
		options = append(options, entry)
	}

	subcommands := []map[string]any{}
	for _, sub := range command.Subcommands {
		subcommands = append(subcommands, wireCommand(sub))
	}
	return map[string]any{
		"names":       command.Names,
		"describe":    command.Describe,
		"options":     options,
		"subcommands": subcommands,
	}
}

func handleCLICommand(decoder *json.Decoder) (any, error) {
	var ignored map[string]any
	if err := decoder.Decode(&ignored); err != nil && err.Error() != "EOF" {
		return nil, fmt.Errorf("decode cli command request: %w", err)
	}

	mappings := []map[string]string{}
	databaseRequiredPaths, _ := cli.CommandRequiredPaths("database")
	databaseMappings, _ := cli.CommandArgMappings("database")
	for _, mapping := range databaseMappings {
		mappings = append(mappings, map[string]string{
			"arg": mapping.Arg, "path": mapping.Path,
		})
	}
	all := []map[string]any{}
	for _, command := range cli.AllCommands() {
		all = append(all, wireCommand(command))
	}
	return map[string]any{
		"commands":       all,
		"command":        wireCommand(cli.DatabaseCommand()),
		"argMappings":    mappings,
		"requiredPaths":  databaseRequiredPaths,
		"supportedTypes": cli.DatabaseSupportedTypes,
	}, nil
}

type cliFindRequest struct {
	ConfigFile string   `json:"configFile"`
	ConfigDir  string   `json:"configDir"`
	WorkingDir string   `json:"workingDir"`
	GalleryDir string   `json:"galleryDir"`
	HomeDir    string   `json:"homeDir"`
	Existing   []string `json:"existing"`
}

func handleCLIFind(decoder *json.Decoder) (any, error) {
	var request cliFindRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli find request: %w", err)
	}

	lookup := cli.ConfigLookup{
		ConfigFile: request.ConfigFile,
		ConfigDir:  request.ConfigDir,
		WorkingDir: request.WorkingDir,
		GalleryDir: request.GalleryDir,
		HomeDir:    request.HomeDir,
	}

	present := map[string]bool{}
	for _, file := range request.Existing {
		present[file] = true
	}
	found, ok := cli.FindConfig(lookup, func(file string) bool {
		return present[file]
	})

	var result any
	if ok {
		result = found
	}
	return map[string]any{
		"candidates": cli.ConfigLookupFiles(lookup),
		"found":      result,
	}, nil
}

type cliReadRequest struct {
	ConfigFile string            `json:"configFile"`
	Raw        string            `json:"raw"`
	BaseDir    string            `json:"baseDir"`
	Env        map[string]string `json:"env"`
	FormatOnly bool              `json:"formatOnly"`
	Yaml       bool              `json:"yaml"`
}

func handleCLIRead(decoder *json.Decoder) (any, error) {
	var request cliReadRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli read request: %w", err)
	}

	if request.FormatOnly {
		format := "unknown"
		switch cli.ConfigFormatOf(request.ConfigFile) {
		case cli.ConfigFormatYAML:
			format = "yaml"
		case cli.ConfigFormatJSON:
			format = "json"
		}
		return map[string]any{"format": format}, nil
	}

	if request.ConfigFile != "" {
		config, err := cli.ReadConfig(request.ConfigFile, request.Env)
		if err != nil {
			return map[string]any{"error": err.Error(), "config": nil}, nil
		}
		return map[string]any{"error": nil, "config": config}, nil
	}

	format := cli.ConfigFormatJSON
	if request.Yaml {
		format = cli.ConfigFormatYAML
	}
	config, err := cli.ReadData([]byte(request.Raw), format, request.BaseDir, request.Env)
	if err != nil {
		return map[string]any{"error": err.Error(), "config": nil}, nil
	}
	return map[string]any{"error": nil, "config": config}, nil
}

func handleCLIArgMappings(decoder *json.Decoder) (any, error) {
	var request struct {
		Command string `json:"command"`
	}
	if err := decoder.Decode(&request); err != nil && err.Error() != "EOF" {
		return nil, fmt.Errorf("decode cli arg mapping request: %w", err)
	}

	mappings, ok := cli.CommandArgMappings(request.Command)
	if !ok {
		return map[string]any{"mappings": nil}, nil
	}

	entries := []map[string]any{}
	for _, mapping := range mappings {
		entry := map[string]any{"arg": mapping.Arg, "path": mapping.Path}
		if mapping.Add {
			entry["type"] = "add"
		}
		if mapping.Transform != cli.ArgTransformNone {
			entry["transform"] = string(mapping.Transform)
		}
		entries = append(entries, entry)
	}
	return map[string]any{"mappings": entries}, nil
}

type cliDefaultsCommandRequest struct {
	Command         string         `json:"command"`
	Config          map[string]any `json:"config"`
	BasePluginFiles []any          `json:"basePluginFiles"`
	Updated         string         `json:"updated"`
	Cases           []struct {
		Command     string         `json:"command"`
		Config      map[string]any `json:"config"`
		PluginFiles []any          `json:"pluginFiles"`
		Updated     string         `json:"updated"`
	} `json:"cases"`
}

func handleCLICommandDefaults(decoder *json.Decoder) (any, error) {
	var request cliDefaultsCommandRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli command defaults request: %w", err)
	}

	if len(request.Cases) > 0 {
		results := []map[string]any{}
		for _, entry := range request.Cases {
			config := entry.Config
			if config == nil {
				config = map[string]any{}
			}
			if err := applyCommandDefaults(
				entry.Command, config, entry.PluginFiles, entry.Updated,
			); err != nil {
				results = append(results, map[string]any{"error": err.Error()})
				continue
			}
			results = append(results, map[string]any{"config": config})
		}
		return map[string]any{"results": results}, nil
	}

	if request.Config == nil {
		request.Config = map[string]any{}
	}
	if err := applyCommandDefaults(
		request.Command, request.Config, request.BasePluginFiles, request.Updated,
	); err != nil {
		return nil, err
	}
	return map[string]any{"config": request.Config}, nil
}

// applyCommandDefaults fills in what the given command needs, resolving a
// plugin base directory the way Node resolves one.
func applyCommandDefaults(
	command string,
	config map[string]any,
	pluginFiles []any,
	updated string,
) error {
	switch command {
	case "database":
		cli.SetDatabaseDefaults(config, pluginFiles, updated)
	case "storage":
		cli.SetStorageDefaults(config)
	case "extractor":
		cli.SetExtractorDefaults(config, pluginFiles)
		return cli.MigrateExtractorConfig(config)
	case "server":
		cli.SetServerDefaults(config, pluginFiles)
	case "export":
		cli.SetExportMetaDefaults(config)
	case "fetch":
		cli.SetFetchDefaults(config)
	case "plugin":
		return cli.SetCreatePluginDefaults(config, func(dir string) string {
			absolute, err := filepath.Abs(dir)
			if err != nil {
				return dir
			}
			return absolute
		})
	default:
		return fmt.Errorf("unknown command defaults %q", command)
	}
	return nil
}

func handleCLIOptions(decoder *json.Decoder) (any, error) {
	var ignored map[string]any
	if err := decoder.Decode(&ignored); err != nil && err.Error() != "EOF" {
		return nil, fmt.Errorf("decode cli options request: %w", err)
	}

	options := []map[string]any{}
	for _, option := range cli.GlobalOptions() {
		entry := map[string]any{"name": option.Name}
		if option.Describe != "" {
			entry["describe"] = option.Describe
		}
		if len(option.Aliases) == 1 {
			entry["alias"] = option.Aliases[0]
		} else if len(option.Aliases) > 1 {
			entry["alias"] = option.Aliases
		}
		if option.Type != "" {
			entry["type"] = option.Type
		}
		if option.Boolean {
			entry["boolean"] = true
		}
		if option.Choices != nil {
			entry["choices"] = option.Choices
		}
		if option.Default != nil {
			entry["default"] = option.Default
		}
		options = append(options, entry)
	}

	commands := [][]string{}
	commands = append(commands, cli.CLICommands...)
	return map[string]any{
		"options":  options,
		"commands": commands,
		"usage":    cli.CLIUsage,
		"epilog":   cli.CLIEpilog,
		"env":      cli.CLIEnvPrefix,
	}, nil
}

func handleCLI(decoder *json.Decoder) (any, error) {
	var request cliRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli request: %w", err)
	}
	return runCLI(request)
}

func runCLI(request cliRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runCLI(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "resolveEnv":
		name, found := cli.ResolveEnv(request.Env, request.Key)
		if !found {
			return map[string]any{"name": false}, nil
		}
		return map[string]any{"name": name}, nil
	case "useEnvDefaults":
		config := map[string]string{}
		for key, value := range request.Config {
			config[key] = value
		}
		cli.UseEnvDefaults(request.Keys, config, request.Env)

		values := []map[string]string{}
		for _, key := range request.Keys {
			values = append(values, map[string]string{"key": key, "value": config[key]})
		}
		return map[string]any{"config": values}, nil
	default:
		return nil, fmt.Errorf("unknown cli operation %q", request.Operation)
	}
}

type cliTransformRequest struct {
	Cases []struct {
		Command string         `json:"command"`
		Args    map[string]any `json:"args"`
		Config  map[string]any `json:"config"`
	} `json:"cases"`
}

func handleCLITransform(decoder *json.Decoder) (any, error) {
	var request cliTransformRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli transform request: %w", err)
	}

	results := []map[string]any{}
	for _, entry := range request.Cases {
		mappings, known := cli.CommandArgMappings(entry.Command)
		if !known {
			results = append(results, map[string]any{
				"error": "unknown command " + entry.Command,
			})
			continue
		}
		config := entry.Config
		if config == nil {
			config = map[string]any{}
		}
		results = append(results, map[string]any{
			"config": cli.MapArgs(entry.Args, config, mappings),
		})
	}
	return map[string]any{"results": results}, nil
}

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var (
	yamlExtension = regexp.MustCompile(`(?i)\.ya?ml$`)
	jsonExtension = regexp.MustCompile(`(?i)\.json$`)
)

// ConfigFormat is how a configuration file is encoded.
type ConfigFormat int

const (
	// ConfigFormatUnknown marks a file the loader refuses.
	ConfigFormatUnknown ConfigFormat = iota
	ConfigFormatYAML
	ConfigFormatJSON
)

// ConfigFormatOf reports the encoding of a configuration file. A yaml suffix
// is recognised in either spelling and regardless of case.
func ConfigFormatOf(configFile string) ConfigFormat {
	switch {
	case yamlExtension.MatchString(configFile):
		return ConfigFormatYAML
	case jsonExtension.MatchString(configFile):
		return ConfigFormatJSON
	default:
		return ConfigFormatUnknown
	}
}

// ReadConfig reads and expands a configuration file.
//
// Only the json encoding is read here: parsing yaml would need a parser this
// module does not have, and adding one is a project decision. A yaml file is
// reported as unsupported rather than silently mis-parsed.
func ReadConfig(configFile string, env map[string]string) (map[string]any, error) {
	format := ConfigFormatOf(configFile)
	if format == ConfigFormatUnknown {
		//lint:ignore ST1005 This error is part of the configuration contract.
		return nil, fmt.Errorf(
			"Unknown file extension of '%s'. Expect a .yaml or .json file",
			configFile,
		)
	}

	raw, err := os.ReadFile(configFile)
	if err != nil {
		//lint:ignore ST1005 This error is part of the configuration contract.
		return nil, fmt.Errorf("Configuration file %s does not exist", configFile)
	}
	if format == ConfigFormatYAML {
		return nil, ErrYAMLUnsupported
	}

	return ReadData(raw, filepath.Dir(configFile), env)
}

// ErrYAMLUnsupported reports that a yaml configuration cannot be read yet.
var ErrYAMLUnsupported = fmt.Errorf("yaml configuration needs a parser this port does not have")

// ReadData parses a json configuration and expands it: the defaults are filled
// in first, then every value is resolved against the configuration directory.
func ReadData(
	raw []byte,
	baseDir string,
	env map[string]string,
) (map[string]any, error) {
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	if config == nil {
		config = map[string]any{}
	}

	ExpandConfigDefaults(config, env)
	ResolveConfig(config, baseDir, env)
	return config, nil
}

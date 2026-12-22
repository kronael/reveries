package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"gopkg.in/yaml.v3"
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
	if errors.Is(err, fs.ErrNotExist) {
		//lint:ignore ST1005 This error is part of the configuration contract.
		return nil, fmt.Errorf("Configuration file %s does not exist", configFile)
	}
	if err != nil {
		return nil, fmt.Errorf("read configuration: %w", err)
	}
	return ReadData(raw, format, filepath.Dir(configFile), env)
}

// ReadData parses a configuration and expands it: the defaults are filled in
// first, then every value is resolved against the configuration directory.
func ReadData(
	raw []byte,
	format ConfigFormat,
	baseDir string,
	env map[string]string,
) (map[string]any, error) {
	config, err := ParseConfig(raw, format)
	if err != nil {
		return nil, err
	}

	for _, path := range []string{
		"storage", "database", "events", "server", "extractor",
		"pluginManager", "extractor.stream", "extractor.image",
		"extractor.video", "extractor.geoReverse", "extractor.apiServer",
	} {
		parent, key, present := resolveKey(config, path)
		if !present {
			continue
		}
		if _, ok := parent[key].(map[string]any); !ok {
			return nil, fmt.Errorf(
				"configuration section %s is %s, not an object",
				path, jsonKind(parent[key]),
			)
		}
	}

	ExpandConfigDefaults(config, env)
	ResolveConfig(config, baseDir, env)
	return config, nil
}

// ParseConfig decodes a configuration in either encoding. A document that is
// not a mapping is a *NotObjectError.
//
// Yaml numbers, keys, and nested values are normalised to the shapes a decoded
// json document has, so both encodings expand and resolve identically.
func ParseConfig(raw []byte, format ConfigFormat) (map[string]any, error) {
	var decoded any
	if format == ConfigFormatYAML {
		var document yaml.Node
		if err := yaml.Unmarshal(raw, &document); err != nil {
			return nil, err
		}
		value, err := decodeYAMLNode(&document)
		if err != nil {
			return nil, err
		}
		decoded = value
	} else if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}

	config, ok := normaliseConfigValue(decoded).(map[string]any)
	if !ok {
		return nil, &NotObjectError{Kind: jsonKind(decoded)}
	}
	return config, nil
}

// NotObjectError reports a configuration document whose top level is not a
// mapping, which the loader cannot expand.
type NotObjectError struct {
	// Kind names what the document holds instead: empty, a list, a string,
	// a number or a boolean.
	Kind string
}

func (err *NotObjectError) Error() string {
	return "configuration is " + err.Kind + ", not an object"
}

func jsonKind(value any) string {
	switch value.(type) {
	case nil:
		return "empty"
	case []any:
		return "a list"
	case string:
		return "a string"
	case bool:
		return "a boolean"
	case int, int64, uint64, float64:
		return "a number"
	default:
		return "a scalar"
	}
}

func normaliseConfigValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, nested := range typed {
			result[key] = normaliseConfigValue(nested)
		}
		return result
	case map[any]any:
		result := make(map[string]any, len(typed))
		for key, nested := range typed {
			result[fmt.Sprintf("%v", key)] = normaliseConfigValue(nested)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, nested := range typed {
			result[index] = normaliseConfigValue(nested)
		}
		return result
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case uint64:
		return float64(typed)
	default:
		return typed
	}
}

func decodeYAMLNode(node *yaml.Node) (any, error) {
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) == 0 {
			return nil, nil
		}
		return decodeYAMLNode(node.Content[0])
	case yaml.AliasNode:
		return decodeYAMLNode(node.Alias)
	case yaml.MappingNode:
		result := map[string]any{}
		var merges []*yaml.Node
		for index := 0; index+1 < len(node.Content); index += 2 {
			if node.Content[index].ShortTag() == "!!merge" {
				merges = append(merges, node.Content[index+1])
				continue
			}
			key, err := decodeYAMLNode(node.Content[index])
			if err != nil {
				return nil, err
			}
			value, err := decodeYAMLNode(node.Content[index+1])
			if err != nil {
				return nil, err
			}
			result[fmt.Sprintf("%v", key)] = value
		}
		for _, merge := range merges {
			sources := []*yaml.Node{merge}
			if merge.Kind == yaml.SequenceNode {
				sources = merge.Content
			}
			for _, source := range sources {
				if err := mergeYAMLMapping(result, source); err != nil {
					return nil, err
				}
			}
		}
		return result, nil
	case yaml.SequenceNode:
		result := make([]any, len(node.Content))
		for index, item := range node.Content {
			value, err := decodeYAMLNode(item)
			if err != nil {
				return nil, err
			}
			result[index] = value
		}
		return result, nil
	default:
		var scalar any
		if err := node.Decode(&scalar); err != nil {
			return nil, err
		}
		return scalar, nil
	}
}

func mergeYAMLMapping(result map[string]any, source *yaml.Node) error {
	value, err := decodeYAMLNode(source)
	if err != nil {
		return err
	}
	mapping, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("YAML merge key <<: line %d is not a mapping", source.Line)
	}
	for key, nested := range mapping {
		if _, set := result[key]; !set {
			result[key] = nested
		}
	}
	return nil
}

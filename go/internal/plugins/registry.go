package plugins

import (
	"fmt"
	"strings"
)

// RegistryLogModule is the @home-gallery/logger module name the extension
// registry logs under.
const RegistryLogModule = "extensionRegistry"

// SchemaBinding attaches a schema to an extension type. The order of bindings
// is the order getSupportedExtensionTypes reports.
type SchemaBinding struct {
	Type   string
	Schema *Schema
}

// ExtensionEntry is one registered extension.
type ExtensionEntry struct {
	Plugin    *Plugin
	Type      string
	Extension map[string]any
}

// LegacyFactory is the deprecated object an initialize call may return. A nil
// field is an absent method.
type LegacyFactory struct {
	GetExtractors      func() []map[string]any
	GetDatabaseMappers func() []map[string]any
	GetQueryPlugins    func() []map[string]any
}

// ExtensionRegistry validates and collects plugin extensions in registration
// order.
type ExtensionRegistry struct {
	entries  []ExtensionEntry
	bindings []SchemaBinding
	disabled []string
	log      LogSink
}

func NewExtensionRegistry(
	bindings []SchemaBinding,
	disabled []string,
	log LogSink,
) *ExtensionRegistry {
	return &ExtensionRegistry{
		entries:  []ExtensionEntry{},
		bindings: bindings,
		disabled: disabled,
		log:      log,
	}
}

// Register validates one extension and appends it on success.
//
// The stored extension is the caller's object, not the validated copy, so
// schema defaults such as the extractor phase are never applied.
func (registry *ExtensionRegistry) Register(
	plugin *Plugin,
	extensionType string,
	extension map[string]any,
) error {
	name, named := extensionName(extension)
	if !named {
		return fmt.Errorf(
			"Plugin extension of type %s has no name of plugin %s",
			extensionType, plugin.Name,
		)
	}

	disabledName := plugin.Name + "." + name
	if contains(registry.disabled, disabledName) {
		if registry.log != nil {
			registry.log.Info(fmt.Sprintf(
				"Plugin extension %s is disabled. Skip extension registration",
				disabledName,
			))
		}
		return nil
	}

	schema := registry.schemaFor(extensionType)
	if schema == nil {
		//lint:ignore ST1005 This error is part of the plugin registration contract.
		return fmt.Errorf(
			"Registration error for plugin %s: Unsupported extension type: %s",
			plugin.Name, extensionType,
		)
	}

	if err := schema.Validate(extension); err != nil {
		validationErr, ok := err.(*ValidationError)
		if !ok {
			return err
		}
		//lint:ignore ST1005 This error is part of the plugin registration contract.
		return fmt.Errorf(
			"Registration error for plugin %s: %s",
			plugin.Name, validationErr.String(),
		)
	}

	registry.entries = append(registry.entries, ExtensionEntry{
		Plugin:    plugin,
		Type:      extensionType,
		Extension: extension,
	})
	return nil
}

// RegisterLegacyFactory registers the extensions of a deprecated module
// factory, always extractors first, then database mappers, then query plugins.
func (registry *ExtensionRegistry) RegisterLegacyFactory(
	plugin *Plugin,
	factory *LegacyFactory,
) error {
	if factory == nil {
		return nil
	}

	groups := []struct {
		extensionType string
		get           func() []map[string]any
	}{
		{"extractor", factory.GetExtractors},
		{"database", factory.GetDatabaseMappers},
		{"query", factory.GetQueryPlugins},
	}
	for _, group := range groups {
		if group.get == nil {
			continue
		}
		for _, extension := range group.get() {
			if err := registry.Register(plugin, group.extensionType, extension); err != nil {
				return err
			}
		}
	}
	return nil
}

// GetSupportedExtensionTypes reports the registered schema types in order.
func (registry *ExtensionRegistry) GetSupportedExtensionTypes() []string {
	types := make([]string, len(registry.bindings))
	for index, binding := range registry.bindings {
		types[index] = binding.Type
	}
	return types
}

// GetExtensions reports the registered extensions in registration order.
func (registry *ExtensionRegistry) GetExtensions() []ExtensionEntry {
	return registry.entries
}

func (registry *ExtensionRegistry) schemaFor(extensionType string) *Schema {
	for _, binding := range registry.bindings {
		if binding.Type == extensionType {
			return binding.Schema
		}
	}
	return nil
}

// extensionName reports the name the registry checks for truthiness before any
// schema runs. A missing extension object fails the same way.
func extensionName(extension map[string]any) (string, bool) {
	if extension == nil {
		return "", false
	}
	value := property(extension, "name")
	if !truthy(value) {
		return "", false
	}
	return jsString(value), true
}

// jsString renders a value the way a template literal would.
func jsString(value any) string {
	if items, ok := value.([]any); ok {
		parts := make([]string, len(items))
		for index, item := range items {
			if item == nil || isUndefined(item) {
				continue
			}
			parts[index] = jsString(item)
		}
		return strings.Join(parts, ",")
	}
	if cast, _ := castString(value); cast != nil {
		if text, ok := cast.(string); ok {
			return text
		}
	}
	if isObjectLike(value) {
		return "[object Object]"
	}
	return ""
}

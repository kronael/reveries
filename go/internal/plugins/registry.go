package plugins

import (
	"fmt"
	"strings"
	"sync"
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

type ExtensionStatus struct {
	Type string `json:"type"`
	Name string `json:"name"`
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
	mu         sync.Mutex
	entries    []ExtensionEntry
	plugins    []*PluginContext
	services   []*RemoteService
	failed     []ServiceStatus
	bindings   []SchemaBinding
	disabled   []string
	log        LogSink
	extractors []compiledExtractor
	mappers    []compiledDatabaseMapper
	queries    []compiledQueryPlugin
}

func NewExtensionRegistry(
	bindings []SchemaBinding,
	disabled []string,
	log LogSink,
) *ExtensionRegistry {
	if bindings == nil {
		bindings = []SchemaBinding{
			{Type: "extractor", Schema: ExtractorSchema},
			{Type: "database", Schema: DatabaseSchema},
			{Type: "query", Schema: QuerySchema},
		}
	}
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
	registry.mu.Lock()
	defer registry.mu.Unlock()
	name, named := extensionName(extension)
	if !named {
		err := fmt.Errorf(
			"Plugin extension of type %s has no name of plugin %s",
			extensionType, plugin.Name,
		)
		registry.recordFailureLocked("compiled", plugin, "", err)
		return err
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
		err := fmt.Errorf(
			"Registration error for plugin %s: Unsupported extension type: %s",
			plugin.Name, extensionType,
		)
		registry.recordFailureLocked("compiled", plugin, "", err)
		return err
	}

	if err := schema.Validate(extension); err != nil {
		validationErr, ok := err.(*ValidationError)
		if !ok {
			registry.recordFailureLocked("compiled", plugin, "", err)
			return err
		}
		//lint:ignore ST1005 This error is part of the plugin registration contract.
		registrationErr := fmt.Errorf(
			"Registration error for plugin %s: %s",
			plugin.Name, validationErr.String(),
		)
		registry.recordFailureLocked("compiled", plugin, "", registrationErr)
		return registrationErr
	}

	if err := registry.registerPluginLocked(plugin, "compiled", nil); err != nil {
		registry.recordFailureLocked("compiled", plugin, "", err)
		return err
	}
	for _, entry := range registry.entries {
		entryName, _ := extensionName(entry.Extension)
		if entry.Plugin == plugin && entry.Type == extensionType && entryName == name {
			//lint:ignore ST1005 This error is part of the plugin registration contract.
			err := fmt.Errorf(
				"Registration error for plugin %s: duplicate %s extension %s",
				plugin.Name, extensionType, name,
			)
			registry.recordFailureLocked("compiled", plugin, "", err)
			return err
		}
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
	registry.mu.Lock()
	defer registry.mu.Unlock()
	types := make([]string, len(registry.bindings))
	for index, binding := range registry.bindings {
		types[index] = binding.Type
	}
	return types
}

// GetExtensions reports the registered extensions in registration order.
func (registry *ExtensionRegistry) GetExtensions() []ExtensionEntry {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	return append([]ExtensionEntry{}, registry.entries...)
}

// Catalog is the single inventory for compiled extensions, remote services,
// and registrations that failed. Callers use this for both CLI and HTTP data.
func (registry *ExtensionRegistry) Catalog() []ServiceStatus {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	result := []ServiceStatus{}
	services := map[string]*RemoteService{}
	for _, service := range registry.services {
		services[service.Descriptor.Name] = service
	}
	for _, context := range registry.plugins {
		if service := services[context.Plugin.Name]; service != nil {
			result = append(result, statusForService(service))
			continue
		}
		status := ServiceStatus{
			Kind: "compiled", Name: context.Plugin.Name,
			Version: context.Plugin.Version, Ready: true,
			Requires: append([]string{}, context.Plugin.Requires...),
		}
		for _, entry := range registry.entries {
			if entry.Plugin.Name != context.Plugin.Name {
				continue
			}
			name, _ := extensionName(entry.Extension)
			status.Extensions = append(status.Extensions, ExtensionStatus{
				Type: entry.Type, Name: name,
			})
		}
		result = append(result, status)
	}
	result = append(result, registry.failed...)
	return result
}

func (registry *ExtensionRegistry) registerPluginLocked(
	plugin *Plugin,
	kind string,
	service *RemoteService,
) error {
	for _, registered := range registry.plugins {
		if registered.Plugin.Name != plugin.Name {
			continue
		}
		if registered.Plugin == plugin && kind == "compiled" {
			return nil
		}
		if kind == "service" && service != nil {
			for index, current := range registry.services {
				if current.Descriptor.Name == plugin.Name && current.URL == service.URL {
					registry.services[index] = service
					registered.Plugin = plugin
					kept := registry.failed[:0]
					for _, failure := range registry.failed {
						if failure.Kind != "service" || failure.URL != service.URL {
							kept = append(kept, failure)
						}
					}
					registry.failed = kept
					return nil
				}
			}
		}
		return fmt.Errorf("duplicate plugin name %s", plugin.Name)
	}
	registry.plugins = append(registry.plugins, &PluginContext{Plugin: plugin, Initialized: true})
	if service != nil {
		registry.services = append(registry.services, service)
	}
	return nil
}

func (registry *ExtensionRegistry) recordFailureLocked(
	kind string,
	plugin *Plugin,
	address string,
	err error,
) {
	status := ServiceStatus{Kind: kind, URL: address, Error: err.Error()}
	if plugin != nil {
		status.Name = plugin.Name
		status.Version = plugin.Version
	}
	registry.failed = append(registry.failed, status)
}

func (registry *ExtensionRegistry) RecordFailure(
	kind string,
	name string,
	version string,
	address string,
	err error,
) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.recordFailureLocked(kind, &Plugin{Name: name, Version: version}, address, err)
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

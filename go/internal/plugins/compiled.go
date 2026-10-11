package plugins

import (
	"context"
	"fmt"
	"sort"
)

// ExtractionInput is the stable, storage-independent input to a compiled extractor.
type ExtractionInput struct {
	EntryID, Filename, MediaType, Source string
	Preview                              []byte
}

// ExtractionArtifact is one JSON artifact published under EntrySuffix.
type ExtractionArtifact struct {
	EntrySuffix string
	Value       any
}

// Extractor is executable compiled extraction behavior.
type Extractor interface {
	Name() string
	Phase() string
	Extract(context.Context, ExtractionInput) ([]ExtractionArtifact, error)
}

// DatabaseInput is the decoded extraction data available to a compiled mapper.
type DatabaseInput struct {
	EntryID, Filename, MediaType string
	Metadata                     map[string]any
}

// DatabaseMapper returns the value stored at plugin.<Name()>.
type DatabaseMapper interface {
	Name() string
	Order() float64
	MapEntry(context.Context, DatabaseInput) (any, error)
}

type compiledExtractor struct {
	plugin *Plugin
	value  Extractor
}
type compiledDatabaseMapper struct {
	plugin *Plugin
	value  DatabaseMapper
}
type compiledQueryPlugin struct {
	plugin *Plugin
	value  QueryPlugin
}

func (registry *ExtensionRegistry) RegisterExtractor(plugin *Plugin, value Extractor) error {
	if value == nil {
		return fmt.Errorf("compiled extractor is nil")
	}
	if err := registry.Register(plugin, "extractor", map[string]any{
		"name": value.Name(), "phase": value.Phase(), "create": Func{},
	}); err != nil {
		return err
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.hasEntryLocked(plugin, "extractor", value.Name()) {
		registry.extractors = append(registry.extractors, compiledExtractor{plugin, value})
	}
	return nil
}

func (registry *ExtensionRegistry) RegisterDatabaseMapper(plugin *Plugin, value DatabaseMapper) error {
	if value == nil {
		return fmt.Errorf("compiled database mapper is nil")
	}
	if err := registry.Register(plugin, "database", map[string]any{
		"name": value.Name(), "order": value.Order(), "mapEntry": Func{},
	}); err != nil {
		return err
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.hasEntryLocked(plugin, "database", value.Name()) {
		registry.mappers = append(registry.mappers, compiledDatabaseMapper{plugin, value})
	}
	return nil
}

func (registry *ExtensionRegistry) RegisterQueryPlugin(plugin *Plugin, value QueryPlugin) error {
	if value == nil {
		return fmt.Errorf("compiled query plugin is nil")
	}
	if err := registry.Register(plugin, "query", map[string]any{
		"name": value.Name(), "order": value.Order(), "textFn": Func{},
	}); err != nil {
		return err
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.hasEntryLocked(plugin, "query", value.Name()) {
		registry.queries = append(registry.queries, compiledQueryPlugin{plugin, value})
	}
	return nil
}

func (registry *ExtensionRegistry) hasEntryLocked(plugin *Plugin, kind, name string) bool {
	for _, entry := range registry.entries {
		entryName, _ := extensionName(entry.Extension)
		if entry.Plugin == plugin && entry.Type == kind && entryName == name {
			return true
		}
	}
	return false
}

func serverEnvironment(plugin *Plugin) bool {
	return len(plugin.Environments) == 0 || contains(plugin.Environments, "server")
}

func (registry *ExtensionRegistry) activeOrder() (map[string]int, error) {
	registry.mu.Lock()
	serverPlugins := make([]*PluginContext, 0, len(registry.plugins))
	for _, plugin := range registry.plugins {
		if serverEnvironment(plugin.Plugin) {
			serverPlugins = append(serverPlugins, plugin)
		}
	}
	registry.mu.Unlock()
	ordered, err := Resolve(serverPlugins)
	if err != nil {
		return nil, err
	}
	order := make(map[string]int, len(ordered))
	for index, plugin := range ordered {
		order[plugin.Plugin.Name] = index
	}
	return order, nil
}

func (registry *ExtensionRegistry) Extractors() ([]Extractor, error) {
	order, err := registry.activeOrder()
	if err != nil {
		return nil, err
	}
	registry.mu.Lock()
	values := append([]compiledExtractor(nil), registry.extractors...)
	registry.mu.Unlock()
	sort.SliceStable(values, func(i, j int) bool { return order[values[i].plugin.Name] < order[values[j].plugin.Name] })
	result := []Extractor{}
	for _, item := range values {
		if _, ok := order[item.plugin.Name]; ok {
			result = append(result, item.value)
		}
	}
	return result, nil
}

func (registry *ExtensionRegistry) DatabaseMappers() ([]DatabaseMapper, error) {
	order, err := registry.activeOrder()
	if err != nil {
		return nil, err
	}
	registry.mu.Lock()
	values := append([]compiledDatabaseMapper(nil), registry.mappers...)
	registry.mu.Unlock()
	sort.SliceStable(values, func(i, j int) bool {
		if order[values[i].plugin.Name] != order[values[j].plugin.Name] {
			return order[values[i].plugin.Name] < order[values[j].plugin.Name]
		}
		return values[i].value.Order() < values[j].value.Order()
	})
	result := []DatabaseMapper{}
	for _, item := range values {
		if _, ok := order[item.plugin.Name]; ok {
			result = append(result, item.value)
		}
	}
	return result, nil
}

func (registry *ExtensionRegistry) QueryPlugins() ([]QueryPlugin, error) {
	order, err := registry.activeOrder()
	if err != nil {
		return nil, err
	}
	registry.mu.Lock()
	values := append([]compiledQueryPlugin(nil), registry.queries...)
	registry.mu.Unlock()
	sort.SliceStable(values, func(i, j int) bool {
		if order[values[i].plugin.Name] != order[values[j].plugin.Name] {
			return order[values[i].plugin.Name] < order[values[j].plugin.Name]
		}
		return pluginOrder(values[i].value) < pluginOrder(values[j].value)
	})
	result := []QueryPlugin{}
	for _, item := range values {
		if _, ok := order[item.plugin.Name]; ok {
			result = append(result, item.value)
		}
	}
	return result, nil
}

package plugins

import (
	"context"
	"errors"
	"fmt"
	"math"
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

func (registry *ExtensionRegistry) RegisterExtractor(plugin *Plugin, value Extractor) error {
	if value == nil {
		return errors.New("compiled extractor is nil")
	}
	return registry.registerCompiled(
		plugin, "extractor", value.Name(),
		compiledExtension{extractor: value}, func() error {
			phase := value.Phase()
			if phase != "meta" && phase != "raw" && phase != "file" {
				return fmt.Errorf("extractor phase %q is invalid", phase)
			}
			return nil
		})
}

func (registry *ExtensionRegistry) RegisterDatabaseMapper(plugin *Plugin, value DatabaseMapper) error {
	if value == nil {
		return errors.New("compiled database mapper is nil")
	}
	return registry.registerCompiled(
		plugin, "database", value.Name(),
		compiledExtension{mapper: value}, func() error {
			if math.IsNaN(value.Order()) {
				return errors.New("database mapper order is NaN")
			}
			return nil
		})
}

func (registry *ExtensionRegistry) RegisterQueryPlugin(plugin *Plugin, value QueryPlugin) error {
	if value == nil {
		return errors.New("compiled query plugin is nil")
	}
	return registry.registerCompiled(
		plugin, "query", value.Name(),
		compiledExtension{query: value}, func() error {
			if math.IsNaN(value.Order()) {
				return errors.New("query plugin order is NaN")
			}
			_, prepares := value.(QueryPreparer)
			_, texts := value.(QueryTexter)
			_, transforms := value.(QueryTransformer)
			_, handles := value.(QueryHandler)
			if !prepares && !texts && !transforms && !handles {
				return errors.New("query plugin has no executable hook")
			}
			return nil
		})
}

func (registry *ExtensionRegistry) compiled(kind string) []compiledExtension {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	values := make([]compiledExtension, 0, len(registry.extensions))
	for _, extension := range registry.extensions {
		if extension.kind == kind {
			values = append(values, extension)
		}
	}
	return values
}

func serverEnvironment(plugin *Plugin) bool {
	return len(plugin.Environments) == 0 || contains(plugin.Environments, "server")
}

func (registry *ExtensionRegistry) activeOrder() (map[string]int, error) {
	registry.mu.RLock()
	serverPlugins := make([]*PluginContext, 0, len(registry.plugins))
	for _, plugin := range registry.plugins {
		if serverEnvironment(plugin.Plugin) {
			context := *plugin
			serverPlugins = append(serverPlugins, &context)
		}
	}
	registry.mu.RUnlock()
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
	values := registry.compiled("extractor")
	sort.SliceStable(values, func(i, j int) bool {
		return order[values[i].plugin.Name] < order[values[j].plugin.Name]
	})
	result := []Extractor{}
	for _, item := range values {
		if _, active := order[item.plugin.Name]; active {
			result = append(result, item.extractor)
		}
	}
	return result, nil
}

func (registry *ExtensionRegistry) DatabaseMappers() ([]DatabaseMapper, error) {
	order, err := registry.activeOrder()
	if err != nil {
		return nil, err
	}
	values := registry.compiled("database")
	sort.SliceStable(values, func(i, j int) bool {
		if order[values[i].plugin.Name] != order[values[j].plugin.Name] {
			return order[values[i].plugin.Name] < order[values[j].plugin.Name]
		}
		return values[i].mapper.Order() < values[j].mapper.Order()
	})
	result := []DatabaseMapper{}
	for _, item := range values {
		if _, active := order[item.plugin.Name]; active {
			result = append(result, item.mapper)
		}
	}
	return result, nil
}

func (registry *ExtensionRegistry) QueryPlugins() ([]QueryPlugin, error) {
	order, err := registry.activeOrder()
	if err != nil {
		return nil, err
	}
	values := registry.compiled("query")
	sort.SliceStable(values, func(i, j int) bool {
		if order[values[i].plugin.Name] != order[values[j].plugin.Name] {
			return order[values[i].plugin.Name] < order[values[j].plugin.Name]
		}
		return pluginOrder(values[i].query) < pluginOrder(values[j].query)
	})
	result := []QueryPlugin{}
	for _, item := range values {
		if _, active := order[item.plugin.Name]; active {
			result = append(result, item.query)
		}
	}
	return result, nil
}

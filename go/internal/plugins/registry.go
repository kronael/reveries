package plugins

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

// Plugin is the registered plugin metadata.
type Plugin struct {
	Name    string
	Version string
}

// PluginContext holds a registered plugin and its initialization state.
type PluginContext struct {
	Plugin      *Plugin
	Initialized bool
}

// ExtensionRegistry validates and collects HTTP plugin services in
// registration order.
type ExtensionRegistry struct {
	mu          sync.RWMutex
	cacheMutex  sync.Mutex
	healthMutex sync.Mutex
	plugins     []*PluginContext
	services    []*RemoteService
	failed      []ServiceStatus
}

func NewExtensionRegistry() *ExtensionRegistry {
	return &ExtensionRegistry{}
}

func (registry *ExtensionRegistry) RefreshHealth(ctx context.Context) {
	if ctx.Err() != nil || !registry.healthMutex.TryLock() {
		return
	}
	defer registry.healthMutex.Unlock()
	registry.mu.RLock()
	services := append([]*RemoteService(nil), registry.services...)
	registry.mu.RUnlock()
	checkServices(len(services), func(index int) {
		// The catalogue reports probe failures in the corresponding service row.
		_ = services[index].Probe(ctx)
	})
}

// Catalog is the single inventory for remote services and registrations that
// failed. Callers use this for both CLI and HTTP data.
func (registry *ExtensionRegistry) Catalog() []ServiceStatus {
	registry.mu.RLock()
	plugins := make([]*Plugin, len(registry.plugins))
	for index, context := range registry.plugins {
		plugins[index] = context.Plugin
	}
	remote := append([]*RemoteService(nil), registry.services...)
	failed := append([]ServiceStatus(nil), registry.failed...)
	registry.mu.RUnlock()
	result := []ServiceStatus{}
	services := map[string]*RemoteService{}
	for _, service := range remote {
		services[service.Descriptor.Name] = service
	}
	for _, plugin := range plugins {
		if service := services[plugin.Name]; service != nil {
			result = append(result, statusForService(service))
		}
	}
	result = append(result, failed...)
	return result
}

func (registry *ExtensionRegistry) registerPluginLocked(
	plugin *Plugin,
	service *RemoteService,
) error {
	for _, registered := range registry.plugins {
		if registered.Plugin.Name != plugin.Name {
			continue
		}
		if service != nil {
			for index, current := range registry.services {
				if current.Descriptor.Name == plugin.Name && current.URL == service.URL {
					registry.services[index] = service
					registered.Plugin = plugin
					registry.dropServiceFailuresLocked(service.URL)
					return nil
				}
			}
		}
		return fmt.Errorf("duplicate plugin name %s", plugin.Name)
	}
	registry.plugins = append(registry.plugins, &PluginContext{Plugin: plugin, Initialized: true})
	if service != nil {
		registry.dropServiceFailuresLocked(service.URL)
		registry.services = append(registry.services, service)
	}
	return nil
}

func (registry *ExtensionRegistry) dropServiceFailuresLocked(address string) {
	registry.failed = slices.DeleteFunc(registry.failed, func(failure ServiceStatus) bool {
		return failure.Kind == "service" && failure.URL == address
	})
}

// PendingServices lists the service URLs that have no descriptor, fetched or
// cached, so discovery has not finished for them.
func (registry *ExtensionRegistry) PendingServices() []string {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	var pending []string
	for _, failure := range registry.failed {
		if failure.Kind == "service" && failure.Name == "" {
			pending = append(pending, failure.URL)
		}
	}
	return pending
}

func (registry *ExtensionRegistry) recordFailureLocked(
	kind string,
	plugin *Plugin,
	address string,
	err error,
) {
	if kind == "service" {
		registry.dropServiceFailuresLocked(address)
	}
	status := ServiceStatus{Kind: kind, URL: address, Error: err.Error(), RegistrationFailed: true}
	if plugin != nil {
		status.Name = plugin.Name
		status.Version = plugin.Version
	}
	registry.failed = append(registry.failed, status)
}

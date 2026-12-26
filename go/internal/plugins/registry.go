package plugins

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

type ExtensionStatus struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// Plugin is the registered plugin metadata.
type Plugin struct {
	Name         string
	Version      string
	Requires     []string
	Environments []string
}

// PluginContext holds a registered plugin and its optional file metadata.
type PluginContext struct {
	Plugin      *Plugin
	File        string
	PublicDir   string
	Initialized bool
}

type compiledExtension struct {
	plugin    *Plugin
	kind      string
	name      string
	extractor Extractor
	mapper    DatabaseMapper
	query     QueryPlugin
}

// ExtensionRegistry validates and collects plugin extensions in registration
// order.
type ExtensionRegistry struct {
	mu          sync.RWMutex
	cacheMutex  sync.Mutex
	healthMutex sync.Mutex
	plugins     []*PluginContext
	services    []*RemoteService
	extensions  []compiledExtension
	failed      []ServiceStatus
}

func NewExtensionRegistry() *ExtensionRegistry {
	return &ExtensionRegistry{}
}

func (registry *ExtensionRegistry) registerCompiled(
	plugin *Plugin,
	kind string,
	name string,
	extension compiledExtension,
	validate func() error,
) error {
	registry.mu.Lock()
	if name == "" {
		err := fmt.Errorf(
			"Plugin extension of type %s has no name of plugin %s",
			kind, plugin.Name,
		)
		registry.recordFailureLocked("compiled", plugin, "", err)
		registry.mu.Unlock()
		return err
	}
	registry.mu.Unlock()

	if err := validate(); err != nil {
		//lint:ignore ST1005 This error is part of the plugin registration contract.
		registrationErr := fmt.Errorf(
			"Registration error for plugin %s: %s",
			plugin.Name, err,
		)
		registry.mu.Lock()
		registry.recordFailureLocked("compiled", plugin, "", registrationErr)
		registry.mu.Unlock()
		return registrationErr
	}

	registry.mu.Lock()
	defer registry.mu.Unlock()
	if kind == "database" && serverEnvironment(plugin) {
		fields := registry.databaseFieldsLocked(nil)
		claim := fieldOwner{[]string{"plugin", name}, plugin.Name + "." + name}
		if err := checkFieldOwner(fields, claim); err != nil {
			registry.recordFailureLocked("compiled", plugin, "", err)
			return err
		}
	}
	if err := registry.registerPluginLocked(plugin, "compiled", nil); err != nil {
		registry.recordFailureLocked("compiled", plugin, "", err)
		return err
	}
	for _, extension := range registry.extensions {
		if extension.plugin == plugin && extension.kind == kind && extension.name == name {
			//lint:ignore ST1005 This error is part of the plugin registration contract.
			err := fmt.Errorf(
				"Registration error for plugin %s: duplicate %s extension %s",
				plugin.Name, kind, name,
			)
			registry.recordFailureLocked("compiled", plugin, "", err)
			return err
		}
	}

	extension.plugin = plugin
	extension.kind = kind
	extension.name = name
	registry.extensions = append(registry.extensions, extension)
	return nil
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

// Catalog is the single inventory for compiled extensions, remote services,
// and registrations that failed. Callers use this for both CLI and HTTP data.
func (registry *ExtensionRegistry) Catalog() []ServiceStatus {
	registry.mu.RLock()
	plugins := make([]*Plugin, len(registry.plugins))
	for index, context := range registry.plugins {
		plugins[index] = context.Plugin
	}
	remote := append([]*RemoteService(nil), registry.services...)
	extensions := append([]compiledExtension(nil), registry.extensions...)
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
			continue
		}
		status := ServiceStatus{
			Kind: "compiled", Name: plugin.Name,
			Version: plugin.Version, Ready: true,
			Requires: append([]string{}, plugin.Requires...),
		}
		for _, extension := range extensions {
			if extension.plugin.Name != plugin.Name {
				continue
			}
			status.Extensions = append(status.Extensions, ExtensionStatus{
				Type: extension.kind, Name: extension.name,
			})
		}
		result = append(result, status)
	}
	result = append(result, failed...)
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

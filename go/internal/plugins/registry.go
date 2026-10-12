package plugins

import (
	"fmt"
	"sync"
)

// RegistryLogModule is the @home-gallery/logger module name the extension
// registry logs under.
const RegistryLogModule = "extensionRegistry"

type ExtensionStatus struct {
	Type string `json:"type"`
	Name string `json:"name"`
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
	mu         sync.RWMutex
	cacheMutex sync.Mutex
	plugins    []*PluginContext
	services   []*RemoteService
	extensions []compiledExtension
	failed     []ServiceStatus
	disabled   []string
	log        LogSink
}

func NewExtensionRegistry(disabled []string, log LogSink) *ExtensionRegistry {
	return &ExtensionRegistry{
		disabled: disabled,
		log:      log,
	}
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

	disabledName := plugin.Name + "." + name
	if contains(registry.disabled, disabledName) {
		log := registry.log
		registry.mu.Unlock()
		if log != nil {
			log.Info(fmt.Sprintf(
				"Plugin extension %s is disabled. Skip extension registration",
				disabledName,
			))
		}
		return nil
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

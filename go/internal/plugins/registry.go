package plugins

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

// ExtensionRegistry validates and collects HTTP plugin services in
// registration order.
type ExtensionRegistry struct {
	mu          sync.RWMutex
	cacheMutex  sync.Mutex
	healthMutex sync.Mutex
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
	defer registry.mu.RUnlock()
	result := []ServiceStatus{}
	for _, service := range registry.services {
		result = append(result, statusForService(service))
	}
	return append(result, registry.failed...)
}

func (registry *ExtensionRegistry) registerServiceLocked(service *RemoteService) error {
	for index, current := range registry.services {
		if current.Descriptor.Name != service.Descriptor.Name {
			continue
		}
		if current.URL != service.URL {
			return fmt.Errorf("duplicate plugin name %s", service.Descriptor.Name)
		}
		registry.services[index] = service
		registry.dropServiceFailuresLocked(service.URL)
		return nil
	}
	registry.dropServiceFailuresLocked(service.URL)
	registry.services = append(registry.services, service)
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
	service *RemoteService,
	address string,
	err error,
) {
	if kind == "service" {
		registry.dropServiceFailuresLocked(address)
	}
	status := ServiceStatus{Kind: kind, URL: address, Error: err.Error(), RegistrationFailed: true}
	if service != nil {
		status.Name = service.Descriptor.Name
		status.Version = service.Descriptor.Version
	}
	registry.failed = append(registry.failed, status)
}

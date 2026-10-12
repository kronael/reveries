package plugins

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
)

func TestRegistryReadsWhileReplacingServices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		registry := NewExtensionRegistry(nil, nil)
		services := &Services{registry: registry}
		replace := func(version string) error {
			service := &RemoteService{
				URL:        "https://gallery.test/plugin",
				Descriptor: RemoteDescriptor{Name: "remote", Version: version},
			}
			plugin := &Plugin{Name: "remote", Version: version}
			registry.mu.Lock()
			defer registry.mu.Unlock()
			return registry.registerPluginLocked(plugin, "service", service)
		}
		if err := replace("0"); err != nil {
			t.Fatal(err)
		}
		var group sync.WaitGroup
		group.Go(func() {
			for version := range 500 {
				if err := replace(fmt.Sprint(version)); err != nil {
					t.Error(err)
					return
				}
			}
		})
		for range 3 {
			group.Go(func() {
				for range 500 {
					if _, err := registry.QueryPlugins(); err != nil {
						t.Error(err)
					}
					if status := registry.Catalog(); len(status) != 1 || status[0].Name != "remote" {
						t.Errorf("catalog = %+v", status)
					}
					if status := services.Status(); len(status) != 1 || status[0].Name != "remote" {
						t.Errorf("service status = %+v", status)
					}
					if service, found := services.Service("remote"); !found || service.Descriptor.Name != "remote" {
						t.Error("registered service is missing")
					}
				}
			})
		}
		group.Wait()
	})
}

func TestConcurrentCacheWritesKeepTheLatestRegistry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		registry := NewExtensionRegistry(nil, nil)
		services := &Services{
			registry: registry,
			options:  ServiceOptions{CacheFile: filepath.Join(t.TempDir(), "plugins.json")},
		}
		var group sync.WaitGroup
		for version := range 32 {
			service := &RemoteService{
				URL:        "https://gallery.test/plugin",
				Descriptor: RemoteDescriptor{Name: "remote", Version: fmt.Sprint(version)},
			}
			registry.mu.Lock()
			err := registry.registerPluginLocked(
				&Plugin{Name: "remote", Version: fmt.Sprint(version)},
				"service", service,
			)
			registry.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			group.Go(func() {
				if err := services.writeCache(); err != nil {
					t.Error(err)
				}
			})
		}
		group.Wait()
		cache, err := readServiceCache(services.options.CacheFile)
		if err != nil {
			t.Fatal(err)
		}
		if len(cache.Services) != 1 || cache.Services[0].Descriptor.Version != "31" {
			t.Fatalf("persisted services = %+v", cache.Services)
		}
	})
}

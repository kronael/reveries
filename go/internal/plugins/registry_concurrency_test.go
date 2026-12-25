package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type discoveryTransport func(*http.Request) (*http.Response, error)

func (transport discoveryTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestDiscoveryRunsInParallelAndRegistersInConfigOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		secondFinished := make(chan struct{})
		var completionOnce sync.Once
		client := &http.Client{Transport: discoveryTransport(func(request *http.Request) (*http.Response, error) {
			var body string
			switch request.URL.Path {
			case "/plugin.json":
				if request.URL.Host == "first.test" {
					select {
					case <-secondFinished:
					case <-request.Context().Done():
						return nil, request.Context().Err()
					}
				}
				encoded, err := json.Marshal(descriptor("duplicate"))
				if err != nil {
					return nil, err
				}
				body = string(encoded)
			case "/extract.schema.json":
				body = `{"type":"object"}`
			case "/ready":
				if request.URL.Host == "second.test" {
					completionOnce.Do(func() { close(secondFinished) })
				}
				body = `{"ready":true}`
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		urls := []string{"http://first.test", "http://second.test"}
		services, err := LoadServices(t.Context(), urls, ServiceOptions{Client: client, Timeout: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		rows := services.registry.Catalog()
		if len(rows) != 2 || !rows[0].Ready || rows[0].URL != urls[0] ||
			!rows[1].RegistrationFailed || rows[1].URL != urls[1] ||
			!strings.Contains(rows[1].Error, "duplicate plugin name") {
			t.Fatalf("catalogue = %+v", rows)
		}
	})
}

func TestDiscoveryDeadlineCoversDescriptorAndSchemas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &http.Client{Transport: discoveryTransport(func(request *http.Request) (*http.Response, error) {
			if request.URL.Path != "/plugin.json" {
				<-request.Context().Done()
				return nil, request.Context().Err()
			}
			time.Sleep(800 * time.Millisecond)
			body, err := json.Marshal(descriptor("slow"))
			if err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
		})}
		start := time.Now()
		services, err := LoadServices(t.Context(), []string{"http://slow.test"}, ServiceOptions{
			Client: client, Timeout: time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		rows := services.registry.Catalog()
		if time.Since(start) != time.Second || len(rows) != 1 || !rows[0].RegistrationFailed ||
			!strings.Contains(rows[0].Error, "context deadline exceeded") {
			t.Fatalf("elapsed = %s, catalogue = %+v", time.Since(start), rows)
		}
	})
}

func TestRegistryReadsWhileReplacingServices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		registry := NewExtensionRegistry()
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
		registry := NewExtensionRegistry()
		services := &Services{
			registry: registry,
			options:  ServiceOptions{CacheFile: filepath.Join(t.TempDir(), "plugins.json")},
		}
		var group sync.WaitGroup
		for version := range 32 {
			value := descriptor("remote")
			value.Version = fmt.Sprint(version)
			service := &RemoteService{
				URL: "https://gallery.test/plugin", Descriptor: value,
				Schemas: map[string]map[string]any{"objects": {"type": "object"}},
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
				if err := services.writeCache(false); err != nil {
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

func TestHealthRefreshSharesWorkersAndLetsCallersCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, release := make(chan struct{}, 16), make(chan struct{})
		client := &http.Client{Transport: discoveryTransport(func(request *http.Request) (*http.Response, error) {
			started <- struct{}{}
			select {
			case <-release:
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			case <-request.Context().Done():
				return nil, request.Context().Err()
			}
		})}
		registry := NewExtensionRegistry()
		for range 16 {
			registry.services = append(registry.services, &RemoteService{
				URL: "http://service.test", client: client, timeout: time.Second,
				maxBody: 1024, now: time.Now, readyTTL: time.Second,
			})
		}
		var group sync.WaitGroup
		group.Go(func() { registry.RefreshHealth(t.Context()) })
		synctest.Wait()
		secondDone := make(chan struct{})
		group.Go(func() {
			registry.RefreshHealth(t.Context())
			close(secondDone)
		})
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		group.Go(func() { result <- registry.services[0].Probe(ctx) })
		synctest.Wait()
		cancel()
		synctest.Wait()
		select {
		case err := <-result:
			if err != context.Canceled {
				t.Errorf("probe returned %v", err)
			}
		default:
			t.Error("canceled probe waited for network")
		}
		select {
		case <-secondDone:
		default:
			t.Error("concurrent refresh waited for network")
		}
		if len(started) != 8 {
			t.Errorf("%d active probes, want 8", len(started))
		}
		close(release)
		group.Wait()
	})
}

package main

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"

	"github.com/kronael/reveries/go/internal/plugins"
)

func runPluginListCLI(ctx context.Context, args []string, runtime cliRuntime) error {
	flags := newFlagSet("reveries plugin list", runtime.out)
	var configFile string
	var long bool
	flags.StringVar(&configFile, "config", "", "Configuration file")
	flags.BoolVar(&long, "long", false, "Print full plugin details")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	prepared, err := loadCommandConfig(configFile, runtime)
	if err != nil {
		return err
	}
	config, err := decodeGalleryConfig(prepared.Config)
	if err != nil {
		return err
	}
	registry := runtime.plugins
	if registry == nil {
		return fmt.Errorf("plugin registry is not initialized")
	}
	_, loadErr := loadConfiguredPluginServices(ctx, config, registry)
	if loadErr != nil {
		return loadErr
	}
	registry.RefreshHealth(ctx)
	return writePluginCatalog(runtime, registry.Catalog(), long)
}

// loadConfiguredPluginServices registers the extractor.apiServer service and
// every pluginManager.plugins URL into registry. It is the one loader for the
// batch commands, the server and plugin list, so they describe one registry.
func loadConfiguredPluginServices(
	ctx context.Context,
	config *galleryConfig,
	registry *plugins.ExtensionRegistry,
) (*plugins.Services, error) {
	if registry == nil {
		return nil, fmt.Errorf("plugin registry is not initialized")
	}
	urls := []string{}
	if address, _ := config.apiServer(); address != "" {
		urls = append(urls, address)
	}
	for _, entry := range config.Plugins {
		if entry.URL != "" {
			urls = append(urls, entry.URL)
		}
	}
	urls = uniqueStrings(urls)
	options := configuredServiceOptions(config)
	if len(urls) == 0 {
		options.CacheFile = ""
	}
	services, err := plugins.LoadServicesInto(ctx, registry, urls, options)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return services, nil
}

func uniqueStrings(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func configuredServiceOptions(config *galleryConfig) plugins.ServiceOptions {
	_, timeout := config.apiServer()
	return plugins.ServiceOptions{
		Timeout: timeout,
		CacheFile: filepath.Join(
			config.Storage.Dir, "plugin-services.json",
		),
	}
}

func writePluginCatalog(runtime cliRuntime, status []plugins.ServiceStatus, long bool) error {
	if long {
		for _, item := range status {
			state := "DOWN"
			if item.Ready {
				state = "READY"
			}
			if _, err := fmt.Fprintf(
				runtime.out, "%s %s v%s %s %s\n",
				item.Kind, item.Name, item.Version, state, item.URL,
			); err != nil {
				return err
			}
			for _, capability := range item.Capabilities {
				if _, err := fmt.Fprintf(
					runtime.out, "  %s %s %v\n", capability.Name,
					capability.EntrySuffix, capability.Hooks,
				); err != nil {
					return err
				}
			}
			if item.Error != "" {
				if _, err := fmt.Fprintf(runtime.out, "  error: %s\n", item.Error); err != nil {
					return err
				}
			}
			if item.Warning != "" {
				if _, err := fmt.Fprintf(runtime.out, "  warning: %s\n", item.Warning); err != nil {
					return err
				}
			}
			if item.HealthError != "" {
				if _, err := fmt.Fprintf(runtime.out, "  health: %s\n", item.HealthError); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, item := range status {
		name := item.Name
		if name == "" {
			name = item.URL
		}
		state := "READY"
		detail := ""
		if !item.Ready {
			state = "DOWN"
			detail = cmp.Or(item.Error, item.HealthError, item.Warning)
		}
		if detail != "" {
			detail = ": " + detail
		}
		if _, err := fmt.Fprintf(
			runtime.out, "%s %s %s%s\n", state, item.Kind, name, detail,
		); err != nil {
			return err
		}
	}
	return nil
}

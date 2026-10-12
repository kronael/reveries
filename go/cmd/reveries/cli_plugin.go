package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func runPluginListCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	prepared, err := commandConfig(invocation, runtime, true)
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
	services, err := loadConfiguredPluginServices(ctx, config, registry, false)
	if err != nil {
		return err
	}
	status := services.Catalog()
	if boolValue(invocation.values["json"], false) {
		return json.NewEncoder(runtime.out).Encode(status)
	}
	return writePluginCatalog(runtime, status, boolValue(invocation.values["long"], false))
}

func loadConfiguredPluginServices(
	ctx context.Context,
	config *galleryConfig,
	registry *plugins.ExtensionRegistry,
	includeAPIServer bool,
) (*plugins.Services, error) {
	if registry == nil {
		return nil, fmt.Errorf("plugin registry is not initialized")
	}
	urls := []string{}
	for _, entry := range config.Plugins {
		if entry.File != "" {
			err := fmt.Errorf(
				"backend JavaScript plugin %q is unsupported; migrate it to a compiled Go plugin or HTTP plugin service",
				entry.File,
			)
			registry.RecordFailure("compiled", filepath.Base(entry.File), "", entry.File, err)
			continue
		}
		if entry.URL != "" {
			urls = append(urls, entry.URL)
		}
	}
	if includeAPIServer && config.APIServer.URL != nil {
		urls = append(urls, *config.APIServer.URL)
	}
	urls = uniqueStrings(urls)
	cacheFile := ""
	if len(urls) > 0 {
		cacheFile = filepath.Join(config.Storage.Dir, "plugin-services.json")
	}
	options := configuredServiceOptions(config)
	options.CacheFile = cacheFile
	services, err := plugins.LoadServicesInto(ctx, registry, urls, options)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return services, nil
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
			for _, extension := range item.Extensions {
				if _, err := fmt.Fprintf(
					runtime.out, "  %s %s\n", extension.Type, extension.Name,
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
			detail = item.Error
			if detail == "" {
				detail = item.Warning
			}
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

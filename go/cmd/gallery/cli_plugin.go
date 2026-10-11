package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func runPluginListCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	configFile, err := commandConfigFile(invocation, runtime, true)
	if err != nil {
		return err
	}
	config, err := readGalleryConfig(configFile, runtime.env)
	if err != nil {
		return err
	}
	urls := []string{}
	for _, entry := range config.Plugins {
		if entry.File != "" {
			return fmt.Errorf(
				"backend JavaScript plugin %q is unsupported; migrate it to a compiled Go plugin or HTTP plugin service",
				entry.File,
			)
		}
		if entry.URL != "" {
			urls = append(urls, entry.URL)
		}
	}
	services, err := plugins.LoadServices(ctx, urls, plugins.ServiceOptions{
		Timeout:   30 * time.Second,
		CacheFile: filepath.Join(config.Storage.Dir, "plugin-services.json"),
	})
	if err != nil {
		return err
	}
	status := services.Status()
	if boolValue(invocation.values["json"], false) {
		return json.NewEncoder(runtime.out).Encode(status)
	}
	if boolValue(invocation.values["long"], false) {
		for _, item := range status {
			state := "DOWN"
			if item.Ready {
				state = "READY"
			}
			if _, err := fmt.Fprintf(
				runtime.out, "%s v%s %s %s\n", item.Name, item.Version, state, item.URL,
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
		}
		return nil
	}
	for _, item := range status {
		name := item.Name
		if name == "" {
			name = item.URL
		}
		if _, err := fmt.Fprintln(runtime.out, name); err != nil {
			return err
		}
	}
	return nil
}

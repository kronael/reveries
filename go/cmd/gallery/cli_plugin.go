package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	galleryserver "github.com/reveries-gallery/reveries/go/internal/server"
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
	registry := runtime.plugins
	if registry == nil {
		return fmt.Errorf("plugin registry is not initialized")
	}
	services, err := loadConfiguredPluginServices(ctx, config, registry)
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
	return plugins.LoadServicesInto(ctx, registry, urls, plugins.ServiceOptions{
		Timeout:   30 * time.Second,
		CacheFile: filepath.Join(config.Storage.Dir, "plugin-services.json"),
	})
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

func (gallery *Gallery) handlePlugins(writer http.ResponseWriter, _ *http.Request) {
	if gallery.plugins == nil {
		writeJSON(writer, http.StatusOK, []plugins.ServiceStatus{})
		return
	}
	writeJSON(writer, http.StatusOK, gallery.plugins.Catalog())
}

func finalizeGalleryRoutes(gallery *Gallery, outer *http.ServeMux) http.Handler {
	handler := galleryserver.WithUser(outer)
	prefix := galleryserver.RouterPrefix(gallery.config.Server.Prefix)
	if prefix == "/" {
		return handler
	}
	mount := strings.TrimSuffix(prefix, "/")
	prefixed := http.NewServeMux()
	prefixed.Handle(mount+"/", http.StripPrefix(mount, handler))
	prefixed.HandleFunc("GET "+mount, func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, mount+"/", http.StatusPermanentRedirect)
	})
	return prefixed
}

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/extractor"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func runExtractCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	indices := stringValues(invocation.values["index"])
	storageDir := stringValue(invocation.values["storage"], "")
	serviceURLs := []string{}
	if address := stringValue(invocation.values["apiServer"], ""); address != "" {
		serviceURLs = append(serviceURLs, address)
	}
	if len(indices) == 0 || storageDir == "" {
		configFile, err := commandConfigFile(invocation, runtime, true)
		if err != nil {
			return err
		}
		config, err := readGalleryConfig(configFile, runtime.env)
		if err != nil {
			return err
		}
		storageDir = firstNonempty(storageDir, config.Storage.Dir)
		for _, source := range config.Sources {
			if !source.Offline && source.Index != "" {
				indices = append(indices, source.Index)
			}
		}
		for _, plugin := range config.Plugins {
			if plugin.File != "" {
				return fmt.Errorf("backend JavaScript plugin %q is unsupported; migrate it to a compiled Go plugin or HTTP plugin service", plugin.File)
			}
			if plugin.URL != "" {
				serviceURLs = append(serviceURLs, plugin.URL)
			}
		}
	}
	if len(indices) == 0 || storageDir == "" {
		return fmt.Errorf("extract requires at least one --index and --storage")
	}
	timeout := time.Duration(numberValue(invocation.values["apiServerTimeout"], 30)) * time.Second
	services, err := plugins.LoadServices(ctx, serviceURLs, plugins.ServiceOptions{
		Timeout: timeout, CacheFile: filepath.Join(storageDir, "plugin-services.json"),
	})
	if err != nil {
		return err
	}
	for _, status := range services.Status() {
		if status.Error != "" {
			return fmt.Errorf("plugin service %s is unavailable: %s", firstNonempty(status.Name, status.URL), status.Error)
		}
	}
	result, err := extractor.RunPipeline(ctx, extractor.PipelineOptions{
		IndexFiles: indices, Journal: stringValue(invocation.values["journal"], ""),
		StorageDir: storageDir, Skip: int(numberValue(invocation.values["skip"], 0)),
		Limit: int(numberValue(invocation.values["limit"], 0)), Services: services,
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "extracted %d entries\n", result.Processed)
	return err
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func numberValue(value any, fallback float64) float64 {
	if number, ok := value.(float64); ok {
		return number
	}
	return fallback
}

package main

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	gallerypipeline "github.com/reveries-gallery/reveries/go/internal/pipeline"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func runImportCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	configFile, err := commandConfigFile(invocation, runtime, true)
	if err != nil {
		return err
	}
	config, err := readGalleryConfig(configFile, runtime.env)
	if err != nil {
		return err
	}
	sources := []gallerypipeline.Source{}
	for _, source := range config.Sources {
		if source.Offline {
			continue
		}
		maximum := source.MaxFileSize
		if boolValue(invocation.values["smallFiles"], false) {
			maximum = "20M"
		}
		sources = append(sources, gallerypipeline.Source{
			Directory: source.Dir, IndexFile: source.Index, Excludes: source.Excludes,
			ExcludeFromFile: source.ExcludeFromFile, ExcludeIfPresent: source.ExcludeIfPresent,
			MaxFileSize: maximum, Matcher: source.Matcher,
		})
	}
	urls := []string{}
	for _, plugin := range config.Plugins {
		if plugin.File != "" {
			return fmt.Errorf("backend JavaScript plugin %q is unsupported; migrate it to a compiled Go plugin or HTTP plugin service", plugin.File)
		}
		if plugin.URL != "" {
			urls = append(urls, plugin.URL)
		}
	}
	services, err := plugins.LoadServices(ctx, urls, plugins.ServiceOptions{
		Timeout: 30 * time.Second, CacheFile: filepath.Join(config.Storage.Dir, "plugin-services.json"),
	})
	if err != nil {
		return err
	}
	for _, status := range services.Status() {
		if status.Error != "" {
			return fmt.Errorf("plugin service %s is unavailable: %s", firstNonempty(status.Name, status.URL), status.Error)
		}
	}
	options := gallerypipeline.ImportOptions{
		Sources: sources, StorageDir: config.Storage.Dir,
		DatabaseFile: config.Database.File, Services: services,
	}
	report := func(result gallerypipeline.ImportResult, runErr error) error {
		if runErr == nil {
			_, err := fmt.Fprintf(runtime.out, "imported %d files, extracted %d, database %d entries\n", result.Indexed, result.Extracted, result.Entries)
			return err
		}
		return nil
	}
	if boolValue(invocation.values["watch"], false) {
		interval := time.Duration(numberValue(invocation.values["watchPollInterval"], 1) * float64(time.Second))
		return gallerypipeline.Watch(ctx, options, interval, boolValue(invocation.values["importOnStart"], true), report)
	}
	result, err := gallerypipeline.Import(ctx, options)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	return report(result, nil)
}

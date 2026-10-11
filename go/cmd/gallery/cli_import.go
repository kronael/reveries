package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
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
	extractorOptions, err := readExtractorOptions(configFile, runtime.env)
	if err != nil {
		return err
	}
	sources := []gallerypipeline.Source{}
	for _, source := range config.Sources {
		maximum := source.MaxFileSize
		if boolValue(invocation.values["smallFiles"], false) {
			maximum = "20M"
		}
		sources = append(sources, gallerypipeline.Source{
			Directory: source.Dir, IndexFile: source.Index, Excludes: source.Excludes,
			ExcludeFromFile: source.ExcludeFromFile, ExcludeIfPresent: source.ExcludeIfPresent,
			MaxFileSize: maximum, Matcher: source.Matcher, Offline: source.Offline,
		})
	}
	urls := []string{}
	if config.APIServer.URL != nil && *config.APIServer.URL != "" {
		urls = append(urls, *config.APIServer.URL)
	}
	for _, plugin := range config.Plugins {
		if plugin.File != "" {
			return fmt.Errorf("backend JavaScript plugin %q is unsupported; migrate it to a compiled Go plugin or HTTP plugin service", plugin.File)
		}
		if plugin.URL != "" {
			urls = append(urls, plugin.URL)
		}
	}
	services, err := plugins.LoadServices(ctx, uniqueStrings(urls), plugins.ServiceOptions{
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
		DatabaseFile: config.Database.File, Services: services, Extractor: extractorOptions,
		DatabaseExcludes: config.Database.Excludes, DatabaseExcludeFromFile: config.Database.ExcludeFromFile,
	}
	if config.Database.SupportedTypes != nil {
		for _, mediaType := range strings.Split(*config.Database.SupportedTypes, ",") {
			if mediaType = strings.TrimSpace(mediaType); mediaType != "" {
				options.DatabaseSupportedTypes = append(options.DatabaseSupportedTypes, mediaType)
			}
		}
	}
	report := func(result gallerypipeline.ImportResult, runErr error) error {
		if runErr == nil {
			_, err := fmt.Fprintf(runtime.out, "imported %d files, extracted %d, database %d entries\n", result.Indexed, result.Extracted, result.Entries)
			return err
		}
		_, err := fmt.Fprintf(runtime.err, "import failed: %v\n", runErr)
		return err
	}
	if boolValue(invocation.values["watch"], false) {
		interval := time.Duration(numberValue(invocation.values["watchPollInterval"], 1) * float64(time.Second))
		if interval <= 0 {
			interval = time.Second
		}
		delay := time.Duration(numberValue(invocation.values["watchDelay"], 10) * float64(time.Second))
		maximum := time.Duration(numberValue(invocation.values["watchMaxDelay"], 600) * float64(time.Second))
		return gallerypipeline.Watch(ctx, options, gallerypipeline.WatchOptions{
			PollInterval: interval, Delay: min(delay, maximum), MaxDelay: maximum,
			ImportOnStart: boolValue(invocation.values["importOnStart"], true),
		}, report)
	}
	if boolValue(invocation.values["initial"], false) {
		profiles := []struct{ limits, maximum string }{
			{"10,20,1.2,200", "20M"}, {"2,5,1.1,30", "200M"}, {"1,2,1.05,10", ""},
		}
		for _, profile := range profiles {
			for {
				profileOptions := options
				profileOptions.Sources = append([]gallerypipeline.Source(nil), options.Sources...)
				for position := range profileOptions.Sources {
					if profileOptions.Sources[position].Offline {
						continue
					}
					profileOptions.Sources[position].AddLimits = profile.limits
					if profile.maximum != "" {
						profileOptions.Sources[position].MaxFileSize = profile.maximum
					}
				}
				result, err := gallerypipeline.Import(ctx, profileOptions)
				if err != nil {
					return &cliExitError{Code: 1, Err: err}
				}
				if err := report(result, nil); err != nil {
					return err
				}
				if !result.LimitExceeded {
					break
				}
			}
		}
		return nil
	}
	result, err := gallerypipeline.Import(ctx, options)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	return report(result, nil)
}

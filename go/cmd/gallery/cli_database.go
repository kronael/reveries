package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	gallerydatabase "github.com/reveries-gallery/reveries/go/internal/database"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func runDatabaseCreateCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	indices := stringValues(invocation.values["index"])
	storageDir := stringValue(invocation.values["storage"], "")
	databaseFile := stringValue(invocation.values["database"], "")
	excludes := []string{}
	excludeFromFile := ""
	supportedTypes := []string{}
	serviceURLs := []string{}
	requiredServiceURLs := map[string]bool{}
	var journalIndexFiles []string
	if len(indices) == 0 || storageDir == "" || databaseFile == "" {
		configFile, err := commandConfigFile(invocation, runtime, true)
		if err != nil {
			return err
		}
		config, err := readGalleryConfig(configFile, runtime.env)
		if err != nil {
			return err
		}
		storageDir = firstNonempty(storageDir, config.Storage.Dir)
		databaseFile = firstNonempty(databaseFile, config.Database.File)
		excludes = append(excludes, config.Database.Excludes...)
		excludeFromFile = config.Database.ExcludeFromFile
		if config.Database.SupportedTypes != nil {
			for _, mediaType := range strings.Split(*config.Database.SupportedTypes, ",") {
				if mediaType = strings.TrimSpace(mediaType); mediaType != "" {
					supportedTypes = append(supportedTypes, mediaType)
				}
			}
		}
		if config.APIServer.URL != nil && *config.APIServer.URL != "" {
			serviceURLs = append(serviceURLs, *config.APIServer.URL)
		}
		for _, plugin := range config.Plugins {
			if plugin.File != "" {
				return fmt.Errorf("backend JavaScript plugin %q is unsupported; migrate it to a compiled Go plugin or HTTP plugin service", plugin.File)
			}
			if plugin.URL != "" {
				serviceURLs = append(serviceURLs, plugin.URL)
				requiredServiceURLs[strings.TrimRight(plugin.URL, "/")] = true
			}
		}
		if len(indices) == 0 {
			journalIndexFiles = []string{}
			for _, source := range config.Sources {
				if source.Index != "" {
					indices = append(indices, source.Index)
					if !source.Offline {
						journalIndexFiles = append(journalIndexFiles, source.Index)
					}
				}
			}
		}
	}
	var services *plugins.Services
	if len(serviceURLs) != 0 {
		loaded, err := plugins.LoadServices(ctx, uniqueStrings(serviceURLs), plugins.ServiceOptions{
			Timeout: 30 * time.Second, CacheFile: filepath.Join(storageDir, "plugin-services.json"),
		})
		if err != nil {
			return err
		}
		for _, status := range loaded.Status() {
			if status.Error != "" && status.Name == "" && requiredServiceURLs[status.URL] {
				return fmt.Errorf("plugin service %s is unavailable: %s", status.URL, status.Error)
			}
		}
		services = loaded
	}
	result, err := gallerydatabase.Build(ctx, gallerydatabase.BuildOptions{
		IndexFiles: indices, Journal: stringValue(invocation.values["journal"], ""),
		JournalIndexFiles: journalIndexFiles,
		StorageDir:        storageDir, DatabaseFile: databaseFile, Excludes: excludes,
		ExcludeFromFile: excludeFromFile, SupportedTypes: supportedTypes, Services: services,
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	if !result.Changed {
		_, err = fmt.Fprintf(runtime.out, "database unchanged with %d entries\n", result.Entries)
		return err
	}
	_, err = fmt.Fprintf(runtime.out, "created database %s with %d entries\n", databaseFile, result.Entries)
	return err
}

func runDatabaseRemoveCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	databaseFile := stringValue(invocation.values["database"], "")
	eventsFile := stringValue(invocation.values["events"], "")
	if databaseFile == "" || eventsFile == "" {
		configFile, err := commandConfigFile(invocation, runtime, databaseFile == "")
		if err != nil {
			return err
		}
		if configFile != "" {
			config, err := readGalleryConfig(configFile, runtime.env)
			if err != nil {
				return err
			}
			databaseFile = firstNonempty(databaseFile, config.Database.File)
			eventsFile = firstNonempty(eventsFile, config.Events.File)
		}
	}
	queryText := stringValue(invocation.values["query"], "")
	if queryText == "" {
		return fmt.Errorf("database remove requires --query")
	}
	result, err := gallerydatabase.Filter(ctx, gallerydatabase.FilterOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile, Query: queryText,
		Keep:   boolValue(invocation.values["keep"], false),
		DryRun: boolValue(invocation.values["dryRun"], false),
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "database entries %d -> %d\n", result.Before, result.After)
	return err
}

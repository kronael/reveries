package main

import (
	"context"
	"fmt"
	"strings"

	gallerycli "github.com/reveries-gallery/reveries/go/internal/cli"
	gallerydatabase "github.com/reveries-gallery/reveries/go/internal/database"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func runDatabaseCreateCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	storageDir := stringValue(invocation.values["storage"], "")
	databaseFile := stringValue(invocation.values["database"], "")
	explicitIndices := stringValues(invocation.values["index"])
	prepared, err := commandConfig(
		invocation, runtime,
		len(explicitIndices) == 0 || storageDir == "" || databaseFile == "",
	)
	if err != nil {
		return err
	}
	config := &galleryConfig{}
	if prepared.ConfigFile != "" {
		config, err = decodeGalleryConfig(prepared.Config)
		if err != nil {
			return err
		}
	}
	configuredIndices := make([]string, 0, len(config.Sources))
	configuredJournalIndices := make([]string, 0, len(config.Sources))
	for _, source := range config.Sources {
		if source.Index == "" {
			continue
		}
		configuredIndices = append(configuredIndices, source.Index)
		if !source.Offline {
			configuredJournalIndices = append(
				configuredJournalIndices, source.Index,
			)
		}
	}
	configuredFileIndex, _ := prepared.Config["fileIndex"].(map[string]any)
	_, hasConfiguredIndices := configuredFileIndex["files"]
	if err := gallerycli.PrepareCommand(
		"database", prepared, invocation.values,
		gallerycli.CommandPreparation{},
	); err != nil {
		return err
	}
	fileIndex, _ := prepared.Config["fileIndex"].(map[string]any)
	databaseValues, _ := prepared.Config["database"].(map[string]any)
	storageValues, _ := prepared.Config["storage"].(map[string]any)
	indices := stringValues(fileIndex["files"])
	journal := stringValue(fileIndex["journal"], "")
	var journalIndexFiles []string
	if len(explicitIndices) == 0 && !hasConfiguredIndices && journal != "" {
		indices = configuredIndices
		journalIndexFiles = configuredJournalIndices
	}
	storageDir = stringValue(storageValues["dir"], "")
	databaseFile = stringValue(databaseValues["file"], "")
	config.Storage.Dir = storageDir
	config.Database.File = databaseFile
	excludes := stringValues(databaseValues["excludes"])
	excludeFromFile := stringValue(databaseValues["excludeFromFile"], "")
	supportedTypes := []string{}
	serviceURLs := []string{}
	requiredServiceURLs := map[string]bool{}
	if config.Database.SupportedTypes != nil {
		for mediaType := range strings.SplitSeq(*config.Database.SupportedTypes, ",") {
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
	var services *plugins.Services
	if len(serviceURLs) != 0 {
		loaded, err := plugins.LoadServices(
			ctx, uniqueStrings(serviceURLs), configuredServiceOptions(config),
		)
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
		IndexFiles: indices, Journal: journal,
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

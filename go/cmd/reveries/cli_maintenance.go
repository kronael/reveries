package main

import (
	"context"
	"fmt"
	"path/filepath"

	gallerycli "github.com/reveries-gallery/reveries/go/internal/cli"
	galleryexport "github.com/reveries-gallery/reveries/go/internal/export"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

func runExportStaticCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	databaseFile := stringValue(invocation.values["database"], "")
	eventsFile := stringValue(invocation.values["events"], "")
	storageDir := stringValue(invocation.values["storage"], "")
	if databaseFile == "" || eventsFile == "" || storageDir == "" {
		configFile, err := commandConfigFile(invocation, runtime, true)
		if err != nil {
			return err
		}
		config, err := readGalleryConfig(configFile, runtime.env)
		if err != nil {
			return err
		}
		databaseFile = firstNonempty(databaseFile, config.Database.File)
		eventsFile = firstNonempty(eventsFile, config.Events.File)
		storageDir = firstNonempty(storageDir, config.Storage.Dir)
	}
	outputDir := stringValue(invocation.values["output"], "")
	if outputDir == "" {
		outputDir = filepath.Join(runtime.workingDir, "reveries-export")
	}
	webappDir, err := resolveWebappDir(runtime.env["REVERIES_WEBAPP_DIR"])
	if err != nil {
		return err
	}
	result, err := galleryexport.ExportStatic(ctx, galleryexport.StaticOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile,
		StorageDir: storageDir, WebappDir: webappDir,
		OutputDir: outputDir, ArchiveFile: stringValue(invocation.values["file"], ""),
		BasePath: stringValue(invocation.values["basePath"], "/"),
		Query:    stringValue(invocation.values["query"], ""),
		Edit:     boolValue(invocation.values["edit"], false), KeepDir: boolValue(invocation.values["keep"], false),
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "exported %d entries to %s%s\n", result.Entries, result.Directory, result.Archive)
	return err
}

func runStoragePurgeCLI(invocation cliInvocation, runtime cliRuntime) error {
	storageDir := stringValue(invocation.values["storage"], "")
	databaseFile := stringValue(invocation.values["database"], "")
	prepared, err := commandConfig(
		invocation, runtime, storageDir == "" || databaseFile == "",
	)
	if err != nil {
		return err
	}
	if prepared.ConfigFile != "" {
		if _, err := decodeGalleryConfig(prepared.Config); err != nil {
			return err
		}
	}
	if err := gallerycli.PrepareCommand(
		"storage", prepared, invocation.values,
		gallerycli.CommandPreparation{},
	); err != nil {
		return err
	}
	storageConfig, _ := prepared.Config["storage"].(map[string]any)
	databaseConfig, _ := prepared.Config["database"].(map[string]any)
	fileIndex, _ := prepared.Config["fileIndex"].(map[string]any)
	stats, err := storage.PurgeOrphanFiles(storage.PurgeOptions{
		StorageDir:     stringValue(storageConfig["dir"], ""),
		DatabaseFile:   stringValue(databaseConfig["file"], ""),
		FileIndexFiles: stringValues(fileIndex["files"]),
		DryRun:         boolValue(storageConfig["dryRun"], false),
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "purged %d of %d storage files\n", stats.RemovedFiles, stats.Files)
	return err
}

func runExportMetaCLI(invocation cliInvocation, runtime cliRuntime) error {
	databaseFile := stringValue(invocation.values["database"], "")
	eventsFile := stringValue(invocation.values["events"], "")
	indices := stringValues(invocation.values["index"])
	if databaseFile == "" || eventsFile == "" || len(indices) == 0 {
		configFile, err := commandConfigFile(invocation, runtime, true)
		if err != nil {
			return err
		}
		config, err := readGalleryConfig(configFile, runtime.env)
		if err != nil {
			return err
		}
		databaseFile = firstNonempty(databaseFile, config.Database.File)
		eventsFile = firstNonempty(eventsFile, config.Events.File)
		if len(indices) == 0 {
			for _, source := range config.Sources {
				if !source.Offline {
					indices = append(indices, source.Index)
				}
			}
		}
	}
	result, err := galleryexport.ExportMeta(galleryexport.MetaOptions{
		DatabaseFile: databaseFile, EventsFile: eventsFile, IndexFiles: indices,
		ChangesAfter: stringValue(invocation.values["changesAfter"], ""),
		DryRun:       boolValue(invocation.values["dryRun"], false),
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "exported %d of %d metadata sidecars\n", result.Written, result.Selected)
	return err
}

package main

import (
	"context"
	"fmt"
	"path/filepath"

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
		outputDir = filepath.Join(runtime.workingDir, "home-gallery-export")
	}
	webappDir := runtime.env["GALLERY_WEBAPP_DIR"]
	if webappDir == "" {
		webappDir = "/app/public"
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
	indices := stringValues(invocation.values["index"])
	if storageDir == "" || databaseFile == "" {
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
		if len(indices) == 0 {
			for _, source := range config.Sources {
				indices = append(indices, source.Index)
			}
		}
	}
	stats, err := storage.PurgeOrphanFiles(storage.PurgeOptions{
		StorageDir: storageDir, DatabaseFile: databaseFile,
		FileIndexFiles: indices, DryRun: boolValue(invocation.values["dryRun"], false),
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

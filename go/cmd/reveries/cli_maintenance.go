package main

import (
	"cmp"
	"fmt"

	galleryexport "github.com/kronael/reveries/go/internal/export"
	"github.com/kronael/reveries/go/internal/storage"
)

func runStoragePurgeCLI(invocation cliInvocation, runtime cliRuntime) error {
	storageDir := stringValue(invocation.values["storage"], "")
	databaseFile := stringValue(invocation.values["database"], "")
	var indices []string
	if storageDir == "" || databaseFile == "" || stringValue(invocation.values["config"], "") != "" {
		configFile, err := commandConfigFile(invocation, runtime, storageDir == "" || databaseFile == "")
		if err != nil {
			return err
		}
		if configFile != "" {
			config, err := readGalleryConfig(configFile, runtime.env)
			if err != nil {
				return err
			}
			storageDir = cmp.Or(storageDir, config.Storage.Dir)
			databaseFile = cmp.Or(databaseFile, config.Database.File)
			indices = config.indexFiles()
		}
	}
	if storageDir == "" {
		return fmt.Errorf("missing required configuration path storage.dir")
	}
	if databaseFile == "" {
		return fmt.Errorf("missing required configuration path database.file")
	}
	stats, err := storage.PurgeOrphanFiles(storage.PurgeOptions{
		StorageDir:     storageDir,
		DatabaseFile:   databaseFile,
		FileIndexFiles: indices,
		DryRun:         boolValue(invocation.values["dryRun"], false),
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
		databaseFile = cmp.Or(databaseFile, config.Database.File)
		eventsFile = cmp.Or(eventsFile, config.Events.File)
		if len(indices) == 0 {
			indices = config.indexFiles()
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

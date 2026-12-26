package main

import (
	"fmt"

	galleryexport "github.com/kronael/reveries/go/internal/export"
	"github.com/kronael/reveries/go/internal/storage"
)

func runStoragePurgeCLI(args []string, runtime cliRuntime) error {
	flags := newFlagSet("reveries storage purge", runtime.out)
	var configFile string
	var dryRun bool
	flags.StringVar(&configFile, "config", "", "Configuration file")
	flags.BoolVar(&dryRun, "dry-run", false, "Do not remove any files")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	prepared, err := loadCommandConfig(configFile, runtime)
	if err != nil {
		return err
	}
	config, err := decodeGalleryConfig(prepared.Config)
	if err != nil {
		return err
	}
	if config.Storage.Dir == "" {
		return fmt.Errorf("missing required configuration path storage.dir")
	}
	if config.Database.File == "" {
		return fmt.Errorf("missing required configuration path database.file")
	}
	stats, err := storage.PurgeOrphanFiles(storage.PurgeOptions{
		StorageDir:     config.Storage.Dir,
		DatabaseFile:   config.Database.File,
		FileIndexFiles: config.indexFiles(),
		DryRun:         dryRun,
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "purged %d of %d storage files\n", stats.RemovedFiles, stats.Files)
	return err
}

func runExportMetaCLI(args []string, runtime cliRuntime) error {
	flags := newFlagSet("reveries export meta", runtime.out)
	var configFile, changesAfter string
	var dryRun bool
	flags.StringVar(&configFile, "config", "", "Configuration file")
	flags.StringVar(&changesAfter, "changes-after", "", "Only events after this time (RFC 3339)")
	flags.BoolVar(&dryRun, "dry-run", false, "Do not write any files")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	prepared, err := loadCommandConfig(configFile, runtime)
	if err != nil {
		return err
	}
	config, err := decodeGalleryConfig(prepared.Config)
	if err != nil {
		return err
	}
	result, err := galleryexport.ExportMeta(galleryexport.MetaOptions{
		DatabaseFile: config.Database.File, EventsFile: config.Events.File,
		IndexFiles: config.indexFiles(), ChangesAfter: changesAfter, DryRun: dryRun,
	})
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "exported %d of %d metadata sidecars\n", result.Written, result.Selected)
	return err
}

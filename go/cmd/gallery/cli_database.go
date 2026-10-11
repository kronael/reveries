package main

import (
	"context"
	"fmt"

	gallerydatabase "github.com/reveries-gallery/reveries/go/internal/database"
)

func runDatabaseCreateCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	indices := stringValues(invocation.values["index"])
	storageDir := stringValue(invocation.values["storage"], "")
	databaseFile := stringValue(invocation.values["database"], "")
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
		if len(indices) == 0 {
			for _, source := range config.Sources {
				if !source.Offline && source.Index != "" {
					indices = append(indices, source.Index)
				}
			}
		}
	}
	result, err := gallerydatabase.Build(ctx, gallerydatabase.BuildOptions{
		IndexFiles: indices, Journal: stringValue(invocation.values["journal"], ""),
		StorageDir: storageDir, DatabaseFile: databaseFile,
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

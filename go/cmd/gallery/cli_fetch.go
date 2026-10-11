package main

import (
	"context"
	"fmt"

	galleryfetch "github.com/reveries-gallery/reveries/go/internal/fetch"
)

func runFetchCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	serverURL := stringValue(invocation.values["serverUrl"], "")
	databaseFile := stringValue(invocation.values["database"], "")
	eventsFile := stringValue(invocation.values["events"], "")
	storageDir := stringValue(invocation.values["storage"], "")
	if databaseFile == "" || storageDir == "" {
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
	if serverURL == "" {
		return fmt.Errorf("fetch requires --server-url")
	}
	options := galleryfetch.Options{
		ServerURL: serverURL, Query: stringValue(invocation.values["query"], ""),
		DatabaseFile: databaseFile, EventsFile: eventsFile, StorageDir: storageDir,
		Insecure:      boolValue(invocation.values["insecure"], false),
		DeleteLocal:   boolValue(invocation.values["delete"], false),
		ForceDownload: boolValue(invocation.values["forceDownload"], false),
		DownloadAll:   boolValue(invocation.values["downloadAll"], false),
	}
	report := func(result galleryfetch.Result, runErr error) error {
		if runErr != nil {
			return nil
		}
		_, err := fmt.Fprintf(runtime.out, "fetched %d remote entries, merged %d, downloaded %d files\n", result.RemoteEntries, result.Entries, result.Downloaded)
		return err
	}
	if boolValue(invocation.values["watch"], false) {
		return galleryfetch.Watch(ctx, options, report)
	}
	result, err := galleryfetch.Once(ctx, options)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	return report(result, nil)
}

package main

import (
	"context"
	"fmt"

	gallerycli "github.com/reveries-gallery/reveries/go/internal/cli"
	galleryfetch "github.com/reveries-gallery/reveries/go/internal/fetch"
)

func runFetchCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	serverURL := stringValue(invocation.values["serverUrl"], "")
	databaseFile := stringValue(invocation.values["database"], "")
	eventsFile := stringValue(invocation.values["events"], "")
	storageDir := stringValue(invocation.values["storage"], "")
	prepared, err := commandConfig(
		invocation, runtime,
		serverURL == "" || databaseFile == "" || eventsFile == "" || storageDir == "",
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
		"fetch", prepared, invocation.values, gallerycli.CommandPreparation{},
	); err != nil {
		return err
	}
	remote, _ := prepared.Config["remote"].(map[string]any)
	database, _ := prepared.Config["database"].(map[string]any)
	events, _ := prepared.Config["events"].(map[string]any)
	storage, _ := prepared.Config["storage"].(map[string]any)
	options := galleryfetch.Options{
		ServerURL:     stringValue(remote["url"], ""),
		Query:         stringValue(remote["query"], ""),
		DatabaseFile:  stringValue(database["file"], ""),
		EventsFile:    stringValue(events["file"], ""),
		StorageDir:    stringValue(storage["dir"], ""),
		Insecure:      boolValue(remote["insecure"], false),
		DeleteLocal:   boolValue(remote["deleteLocal"], false),
		ForceDownload: boolValue(remote["forceDownload"], false),
		DownloadAll:   boolValue(remote["downloadAll"], false),
	}
	report := func(result galleryfetch.Result, runErr error) error {
		if runErr != nil {
			return nil
		}
		_, err := fmt.Fprintf(runtime.out, "fetched %d remote entries, merged %d, downloaded %d files\n", result.RemoteEntries, result.Entries, result.Downloaded)
		return err
	}
	if boolValue(remote["watch"], false) {
		return galleryfetch.Watch(ctx, options, report)
	}
	result, err := galleryfetch.Once(ctx, options)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	return report(result, nil)
}

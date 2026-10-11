package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
)

type cliExitError struct {
	Code int
	Err  error
}

func (err *cliExitError) Error() string {
	return err.Err.Error()
}

func (err *cliExitError) Unwrap() error {
	return err.Err
}

func runIndexCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	indexFile := stringValue(invocation.values["index"], "index.idx")
	path := strings.Join(invocation.path, " ")
	switch path {
	case "index create", "index update":
		directory := stringValue(invocation.values["directory"], ".")
		result, err := galleryindex.Update(ctx, directory, indexFile, galleryindex.Options{
			Checksum:         boolValue(invocation.values["checksum"], true),
			DryRun:           boolValue(invocation.values["dryRun"], false),
			Journal:          stringValue(invocation.values["journal"], ""),
			Matcher:          stringValue(invocation.values["matcher"], "size-ctime-inode"),
			Excludes:         stringValues(invocation.values["exclude"]),
			ExcludeFromFile:  stringValue(invocation.values["excludeFromFile"], ""),
			ExcludeIfPresent: stringValue(invocation.values["excludeIfPresent"], ""),
			MaxFileSize:      stringValue(invocation.values["maxFilesize"], ""),
			KeepKnown:        boolValue(invocation.values["keepKnown"], true),
			AddLimits:        stringValue(invocation.values["addLimits"], ""),
		})
		if err != nil {
			return &cliExitError{Code: 2, Err: err}
		}
		if result.LimitExceeded {
			return &cliExitError{Code: 1, Err: errors.New("file limit exceeded on file index update")}
		}
		_, err = fmt.Fprintf(runtime.out, "updated file index %s with %d entries\n", indexFile, len(result.Index.Data))
		return err
	case "index stats":
		stats, err := galleryindex.ReadStats(indexFile)
		if err != nil {
			return err
		}
		if boolValue(invocation.values["json"], false) {
			return json.NewEncoder(runtime.out).Encode(stats)
		}
		_, err = fmt.Fprint(runtime.out, galleryindex.FormatStats(stats))
		return err
	case "index journal apply":
		_, err := galleryindex.ApplyJournal(
			indexFile,
			stringValue(invocation.values["journal"], ""),
			boolValue(invocation.values["keep"], false),
			boolValue(invocation.values["dryRun"], false),
		)
		return err
	case "index journal remove":
		return galleryindex.RemoveJournal(
			indexFile,
			stringValue(invocation.values["journal"], ""),
			boolValue(invocation.values["dryRun"], false),
		)
	case "index journal":
		if boolValue(invocation.values["remove"], false) {
			return galleryindex.RemoveJournal(
				indexFile,
				stringValue(invocation.values["journal"], ""),
				boolValue(invocation.values["dryRun"], false),
			)
		}
		return fmt.Errorf("select index journal apply or remove")
	default:
		return fmt.Errorf("unsupported index command %q", path)
	}
}

func stringValue(value any, fallback string) string {
	if text, ok := value.(string); ok && text != "" {
		return text
	}
	return fallback
}

func boolValue(value any, fallback bool) bool {
	if boolean, ok := value.(bool); ok {
		return boolean
	}
	return fallback
}

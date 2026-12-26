package main

import (
	"context"
	"testing"
)

func TestRetiredStaticExportCommandsAreUnavailable(t *testing.T) {
	for _, args := range [][]string{{"export", "static"}, {"export"}} {
		if err := runCLI(context.Background(), args, testCLIRuntime(t)); err == nil {
			t.Fatalf("%v succeeded", args)
		}
	}
}

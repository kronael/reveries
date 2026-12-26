package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestContractS13ToS17CommandInventory(t *testing.T) {
	tests := []struct {
		name string
		args []string
		path string
		want map[string]any
	}{
		{name: "storage purge", args: []string{"storage", "purge", "--dry-run"}, path: "storage purge", want: map[string]any{"dryRun": true}},
		{name: "export metadata", args: []string{"export", "meta", "--dry-run", "--changes-after", "2026-01-02T03:04:05Z"}, path: "export meta", want: map[string]any{"dryRun": true, "changesAfter": "2026-01-02T03:04:05Z"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			invocation, err := parseCLI(test.args)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(invocation.path, " "); got != test.path {
				t.Fatalf("path=%q want=%q", got, test.path)
			}
			for key, want := range test.want {
				if got := invocation.values[key]; !reflect.DeepEqual(got, want) {
					t.Errorf("%s=%#v want=%#v", key, got, want)
				}
			}
		})
	}
}

func TestRetiredStaticExportCommandsAreUnavailable(t *testing.T) {
	for _, args := range [][]string{{"export", "static"}, {"export"}} {
		if err := runCLI(context.Background(), args, testCLIRuntime(t)); err == nil {
			t.Fatalf("%v succeeded", args)
		}
	}
}

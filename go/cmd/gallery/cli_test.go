package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIHelpListsEveryCommand(t *testing.T) {
	runtime := testCLIRuntime(t)
	var output bytes.Buffer
	runtime.out = &output

	if err := runCLI(context.Background(), []string{"--help"}, runtime); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{
		"index", "extract", "database", "server", "storage", "export",
		"fetch", "cast", "interactive", "run", "plugin",
	} {
		if !strings.Contains(output.String(), command) {
			t.Errorf("help omits %s", command)
		}
	}
}

func TestCLIParsesAliasesAndOptions(t *testing.T) {
	invocation, err := parseCLI([]string{
		"serve", "-c", "gallery.yml", "--port", "4567", "--no-open-browser",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(invocation.path, " "); got != "server" {
		t.Fatalf("path = %q", got)
	}
	if invocation.values["config"] != "gallery.yml" {
		t.Errorf("config = %v", invocation.values["config"])
	}
	if invocation.values["port"] != float64(4567) {
		t.Errorf("port = %v", invocation.values["port"])
	}
	if invocation.values["openBrowser"] != false {
		t.Errorf("openBrowser = %v", invocation.values["openBrowser"])
	}
}

func TestCLIParsesGlobalOptionBeforeCommand(t *testing.T) {
	invocation, err := parseCLI([]string{
		"--log-level", "debug", "server", "--config", "gallery.yml",
	})
	if err != nil {
		t.Fatal(err)
	}
	if invocation.values["logLevel"] != "debug" {
		t.Fatalf("log level = %v", invocation.values["logLevel"])
	}
}

func TestCLIRunInitWritesSourcesAndRefusesOverwrite(t *testing.T) {
	runtime := testCLIRuntime(t)
	template := "baseDir: '~'\nsources:\n  - dir: '~/Pictures'\nstorage:\n  dir: cache\n"
	if err := os.WriteFile(
		filepath.Join(runtime.galleryDir, "gallery.config-example.yml"),
		[]byte(template),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(t.TempDir(), "gallery.yml")
	args := []string{
		"run", "init", "--config", configFile,
		"--source", "/photos/one", "--source", "/photos/user's",
	}
	if err := runCLI(context.Background(), args, runtime); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "sources:\n  - dir: '/photos/one'\n  - dir: '/photos/user''s'"
	if !strings.Contains(string(data), want) {
		t.Fatalf("configuration =\n%s", data)
	}
	if err := runCLI(context.Background(), args, runtime); err == nil ||
		!strings.Contains(err.Error(), "--force") {
		t.Fatalf("overwrite error = %v", err)
	}
}

func TestCLIRunInitForceAtomicallyReplacesConfig(t *testing.T) {
	runtime := testCLIRuntime(t)
	template := "sources:\n  - dir: old\ndatabase:\n  file: database.db\n"
	if err := os.WriteFile(
		filepath.Join(runtime.galleryDir, "gallery.config-example.yml"),
		[]byte(template),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(t.TempDir(), "gallery.yml")
	if err := os.WriteFile(configFile, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runCLI(context.Background(), []string{
		"run", "init", "-c", configFile, "-s", "/new", "--force",
	}, runtime); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "old") || !strings.Contains(string(data), "/new") {
		t.Fatalf("configuration = %q", data)
	}
}

func TestCLIServerAliasesUseNamedAndDiscoveredConfig(t *testing.T) {
	runtime := testCLIRuntime(t)
	configFile := filepath.Join(runtime.workingDir, "gallery.config.yml")
	if err := os.WriteFile(configFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var served []string
	runtime.serve = func(file string) error {
		served = append(served, file)
		return nil
	}
	for _, args := range [][]string{
		{"server", "-c", configFile},
		{"serve", "-c", configFile},
		{"run", "server", "-c", configFile},
		{"server"},
	} {
		if err := runCLI(context.Background(), args, runtime); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if len(served) != 4 || served[3] != configFile {
		t.Fatalf("served = %v", served)
	}
}

func TestCLIRejectsUnknownAndMissingValues(t *testing.T) {
	for _, args := range [][]string{
		{"missing"},
		{"server", "--missing"},
		{"server", "--config"},
		{"run", "init", "--source"},
	} {
		if _, err := parseCLI(args); err == nil {
			t.Errorf("%v succeeded", args)
		}
	}
}

func testCLIRuntime(t *testing.T) cliRuntime {
	t.Helper()
	workingDir := t.TempDir()
	galleryDir := t.TempDir()
	return cliRuntime{
		in:         strings.NewReader(""),
		out:        &bytes.Buffer{},
		err:        &bytes.Buffer{},
		env:        map[string]string{},
		workingDir: workingDir,
		homeDir:    t.TempDir(),
		galleryDir: galleryDir,
		version:    "test",
		serve: func(string) error {
			t.Fatal("unexpected server start")
			return nil
		},
	}
}
